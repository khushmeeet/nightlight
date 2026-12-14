package api

import (
	"context"
	"crypto/rand"
	"errors"
	"hash/fnv"
	"net/http"
	"strings"

	"github.com/coder/websocket"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

var errGuestToken = newError(http.StatusUnauthorized, "bad_guest_token", "Your guest pass has expired. Join the table again.")

func (s *Server) listGames(w http.ResponseWriter, r *http.Request) error {
	return writeJSON(w, http.StatusOK, s.games.Infos())
}

// tableResponse answers creating or joining a table. Token is set for
// guests: it is their only identity, and the client keeps it for the
// table's requests and its live connection.
type tableResponse struct {
	Slug  string        `json:"slug"`
	Link  string        `json:"link"`
	Seat  int           `json:"seat"`
	Token string        `json:"token,omitempty"`
	Table table.Summary `json:"table"`
}

func (s *Server) createTable(w http.ResponseWriter, r *http.Request) error {
	if !s.limits.tables.allow(s.clientIP(r), s.now()) {
		return errTooMany
	}
	var req struct {
		Game  string      `json:"game"`
		Setup table.Setup `json:"setup"`
		Seat  *int        `json:"seat"`
		Name  string      `json:"name"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	me, err := s.viewer(w, r)
	if err != nil {
		return err
	}
	var host table.Player
	if me != nil {
		host = memberPlayer(me.user)
	} else if host, err = newGuest(req.Name); err != nil {
		return err
	}

	seat := -1
	if req.Seat != nil {
		seat = *req.Seat
	}
	t, err := s.tables.Create(r.Context(), host, req.Game, req.Setup, seat)
	if err != nil {
		return err
	}
	return s.writeTable(w, r, http.StatusCreated, t, host)
}

func (s *Server) writeTable(w http.ResponseWriter, r *http.Request, status int, t *table.Table, p table.Player) error {
	sum, err := t.Summary(r.Context(), p)
	if err != nil {
		return err
	}
	res := tableResponse{Slug: t.Slug(), Link: s.tableLink(t.Slug()), Table: sum}
	if sum.YourSeat != nil {
		res.Seat = *sum.YourSeat
	}
	if !p.IsMember() {
		res.Token = s.guestToken(p, t.Slug())
	}
	return writeJSON(w, status, res)
}

func (s *Server) getTable(w http.ResponseWriter, r *http.Request) error {
	t, err := s.findTable(r)
	if err != nil {
		return err
	}
	p, _, err := s.caller(w, r, t.Slug())
	if err != nil && !errors.Is(err, errGuestToken) {
		return err
	}
	sum, err := t.Summary(r.Context(), p)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, sum)
}

func (s *Server) configureTable(w http.ResponseWriter, r *http.Request) error {
	t, p, err := s.tableAndCaller(w, r)
	if err != nil {
		return err
	}
	var req struct {
		Setup table.Setup `json:"setup"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := t.Configure(r.Context(), p, req.Setup); err != nil {
		return err
	}
	sum, err := t.Summary(r.Context(), p)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, sum)
}

// joinTable seats the caller. Members join as themselves; anyone else
// joins as a guest under the name they give, and gets a guest token.
func (s *Server) joinTable(w http.ResponseWriter, r *http.Request) error {
	t, err := s.findTable(r)
	if err != nil {
		return err
	}
	var req struct {
		Name string `json:"name"`
		Seat *int   `json:"seat"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	p, ok, err := s.caller(w, r, t.Slug())
	if err != nil && !errors.Is(err, errGuestToken) {
		return err
	}
	if !ok {
		if p, err = newGuest(req.Name); err != nil {
			return err
		}
	}
	seat := -1
	if req.Seat != nil {
		seat = *req.Seat
	}
	if _, err := t.Join(r.Context(), p, seat); err != nil {
		return err
	}
	if p.IsMember() {
		// Coming by the link answers an invite to the table too.
		if err := s.store.AcceptTableInvite(r.Context(), t.Slug(), p.UserID); err != nil {
			s.log.Warn("accept invite on join", "table", t.Slug(), "err", err)
		}
	}
	return s.writeTable(w, r, http.StatusOK, t, p)
}

func (s *Server) leaveTable(w http.ResponseWriter, r *http.Request) error {
	t, p, err := s.tableAndCaller(w, r)
	if err != nil {
		return err
	}
	if err := t.Leave(r.Context(), p); err != nil {
		return err
	}
	return noContent(w)
}

func (s *Server) startTable(w http.ResponseWriter, r *http.Request) error {
	t, p, err := s.tableAndCaller(w, r)
	if err != nil {
		return err
	}
	if err := t.Start(r.Context(), p); err != nil {
		return err
	}
	return noContent(w)
}

func (s *Server) cancelTable(w http.ResponseWriter, r *http.Request) error {
	t, p, err := s.tableAndCaller(w, r)
	if err != nil {
		return err
	}
	if err := t.Cancel(r.Context(), p); err != nil {
		return err
	}
	return noContent(w)
}

// myTables lists the member's running tables, for Your games.
func (s *Server) myTables(w http.ResponseWriter, r *http.Request, me *viewer) error {
	tables, err := s.tables.PlayerTables(r.Context(), memberPlayer(me.user))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, tables)
}

// live upgrades to the table's WebSocket. Authentication happens in the
// first message, hello, so tokens never appear in URLs or logs; the web
// app may leave the token out and rely on its session cookie.
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if _, err := s.findTable(r); errors.Is(err, errTooMany) {
		s.writeError(w, r, err)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.wsOrigins})
	if err != nil {
		return // Accept has written the HTTP error
	}
	var cookie string
	if c, err := r.Cookie(sessionCookie); err == nil {
		cookie = c.Value
	}
	// The request's context is not meant for hijacked connections; the
	// registry closes live connections itself on shutdown.
	s.tables.Serve(context.Background(), ws, slug, func(ctx context.Context, token string) (table.Player, error) {
		if token == "" {
			token = cookie
		}
		return s.livePlayer(ctx, slug, token)
	})
}

func (s *Server) livePlayer(ctx context.Context, slug, token string) (table.Player, error) {
	if strings.Contains(token, ".") {
		g, err := s.signer.ParseGuest(token, s.now())
		if err != nil || g.Table != slug {
			return table.Player{}, errGuestToken
		}
		return guestPlayer(g), nil
	}
	_, user, err := s.store.SessionByToken(ctx, auth.HashToken(token))
	if err != nil {
		return table.Player{}, err
	}
	return memberPlayer(user), nil
}

// findTable looks up the table a request names. Failed lookups are
// limited per address, and the limit is checked first, so table links
// can't be found by guessing.
func (s *Server) findTable(r *http.Request) (*table.Table, error) {
	ip := s.clientIP(r)
	if s.limits.tableMisses.full(ip, s.now()) {
		return nil, errTooMany
	}
	t, err := s.tables.Get(r.Context(), r.PathValue("slug"))
	if errors.Is(err, table.ErrNotFound) {
		s.limits.tableMisses.allow(ip, s.now())
	}
	return t, err
}

// tableAndCaller finds the table a request names and who is asking; both
// must exist.
func (s *Server) tableAndCaller(w http.ResponseWriter, r *http.Request) (*table.Table, table.Player, error) {
	t, err := s.findTable(r)
	if err != nil {
		return nil, table.Player{}, err
	}
	p, ok, err := s.caller(w, r, t.Slug())
	if err != nil {
		return nil, p, err
	}
	if !ok {
		return nil, p, errUnauthorized
	}
	return t, p, nil
}

// caller identifies who makes a table request: a guest by the guest token
// for this table (Authorization: Guest <token>), else a member by session.
// ok is false when the request carries neither.
func (s *Server) caller(w http.ResponseWriter, r *http.Request, slug string) (p table.Player, ok bool, err error) {
	if token, found := strings.CutPrefix(r.Header.Get("Authorization"), "Guest "); found {
		g, err := s.signer.ParseGuest(strings.TrimSpace(token), s.now())
		if err != nil || g.Table != slug {
			return p, false, errGuestToken
		}
		return guestPlayer(g), true, nil
	}
	me, err := s.viewer(w, r)
	if err != nil || me == nil {
		return p, false, err
	}
	return memberPlayer(me.user), true, nil
}

func (s *Server) guestToken(p table.Player, slug string) string {
	return s.signer.GuestToken(auth.Guest{
		ID:      p.GuestID,
		Name:    p.Name,
		Table:   slug,
		Expires: s.now().Add(table.GuestTokenTTL),
	})
}

func (s *Server) tableLink(slug string) string {
	return s.cfg.BaseURL.JoinPath("t", slug).String()
}

func memberPlayer(u store.User) table.Player {
	return table.Player{UserID: u.ID, Handle: u.Handle, Name: u.DisplayName, Colour: u.AvatarColour}
}

func guestPlayer(g auth.Guest) table.Player {
	return table.Player{GuestID: g.ID, Name: g.Name, Colour: guestColour(g.ID)}
}

// newGuest makes up a guest identity for someone who gave a name.
func newGuest(name string) (table.Player, error) {
	name = normalizeName(name)
	if err := validateName(name); err != nil {
		return table.Player{}, err
	}
	id := rand.Text()
	return table.Player{GuestID: id, Name: name, Colour: guestColour(id)}, nil
}

// guestColour gives a guest a steady avatar colour from their id.
func guestColour(id string) string {
	h := fnv.New32a()
	h.Write([]byte(id))
	return avatarColours[h.Sum32()%uint32(len(avatarColours))]
}
