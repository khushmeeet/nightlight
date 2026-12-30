package api

import (
	"context"
	"crypto/rand"
	"errors"
	"hash/fnv"
	"net/http"
	"slices"
	"strconv"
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
	t, p, _, err := s.findTable(w, r)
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
	t, p, ok, err := s.findTable(w, r)
	if err != nil && !errors.Is(err, errGuestToken) {
		return err
	}
	var req struct {
		Name string `json:"name"`
		Seat *int   `json:"seat"`
	}
	if err := decode(w, r, &req); err != nil {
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

// removeFromTable lets the host take a seat back before the start.
func (s *Server) removeFromTable(w http.ResponseWriter, r *http.Request) error {
	t, p, err := s.tableAndCaller(w, r)
	if err != nil {
		return err
	}
	var req struct {
		Seat int    `json:"seat"`
		Name string `json:"name"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := t.Remove(r.Context(), p, req.Seat, req.Name); err != nil {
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
			return table.Player{}, table.ErrUnauthorized
		}
		return guestPlayer(g), nil
	}
	_, user, err := s.store.SessionByToken(ctx, auth.HashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return table.Player{}, table.ErrUnauthorized
	}
	if err != nil {
		return table.Player{}, err
	}
	// A member connects only where they hold a seat, so a connection can't
	// be used to find tables. A running table knows its seats, even one
	// the store has yet to hear of; the store knows those of the others.
	if p := memberPlayer(user); s.tables.Seated(ctx, slug, p) {
		return p, nil
	}
	slugs, err := s.store.UserTables(ctx, user.ID)
	if err != nil {
		return table.Player{}, err
	}
	if !slices.Contains(slugs, slug) {
		return table.Player{}, table.ErrNotFound
	}
	return memberPlayer(user), nil
}

// findTable looks up the table a request names, and who is asking. ok is
// false for someone with neither a session nor a guest token. A guest
// token for another table comes back as errGuestToken, with the table.
//
// Readable links can be guessed, so lookups of tables that don't exist
// are limited: per member for members, and per address for everyone
// else. A guest asking about the table their token is for is never
// limited, so players can always reach their own table.
func (s *Server) findTable(w http.ResponseWriter, r *http.Request) (*table.Table, table.Player, bool, error) {
	slug := r.PathValue("slug")
	p, ok, callerErr := s.caller(w, r, slug)
	if callerErr != nil && !errors.Is(callerErr, errGuestToken) {
		return nil, p, false, callerErr
	}
	var key string
	switch {
	case p.IsMember():
		key = memberKey(p.UserID)
	case !ok:
		key = "ip:" + s.clientIP(r)
	}
	t, err := s.lookupTable(r.Context(), slug, key)
	if err != nil {
		return nil, p, false, err
	}
	return t, p, ok, callerErr
}

// lookupTable looks up a table, counting a miss against key, and refuses
// once key has missed too often. An empty key isn't limited.
func (s *Server) lookupTable(ctx context.Context, slug, key string) (*table.Table, error) {
	if key != "" && s.limits.tableMisses.full(key, s.now()) {
		return nil, errTooMany
	}
	t, err := s.tables.Get(ctx, slug)
	if key != "" && errors.Is(err, table.ErrNotFound) {
		s.limits.tableMisses.allow(key, s.now())
	}
	return t, err
}

func memberKey(id int64) string { return "member:" + strconv.FormatInt(id, 10) }

// tableAndCaller finds the table a request names and who is asking; both
// must exist.
func (s *Server) tableAndCaller(w http.ResponseWriter, r *http.Request) (*table.Table, table.Player, error) {
	t, p, ok, err := s.findTable(w, r)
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
