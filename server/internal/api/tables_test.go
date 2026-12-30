package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// live is a test WebSocket connection to a table.
type live struct {
	t     *testing.T
	ws    *websocket.Conn
	lastV int64 // the newest version this connection has been sent
}

// versioned are the messages that carry the table's version.
var versioned = map[string]bool{"welcome": true, "lobby": true, "state": true, "ack": true, "reject": true, "game-over": true}

// dial connects to a table and says hello with token.
func (h *harness) dial(slug, token string) *live {
	h.t.Helper()
	l := h.connect(slug)
	l.send(map[string]any{"type": "hello", "token": token})
	return l
}

// connect connects to a table without saying hello.
func (h *harness) connect(slug string) *live {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(h.srv.URL, "http") + "/api/tables/" + slug + "/live"
	ws, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		h.t.Fatalf("dial: %v", err)
	}
	h.t.Cleanup(func() { ws.CloseNow() })
	return &live{t: h.t, ws: ws}
}

func (l *live) send(v any) {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, l.ws, v); err != nil {
		l.t.Fatalf("send: %v", err)
	}
}

type liveMsg struct {
	Type      string          `json:"type"`
	Ref       string          `json:"ref"`
	V         int64           `json:"v"`
	Connected bool            `json:"connected"`
	HeldUntil *time.Time      `json:"heldUntil"`
	Seat      int             `json:"seat"`
	Phase     string          `json:"phase"`
	Legal     []string        `json:"legal"`
	Reason    string          `json:"reason"`
	Message   string          `json:"message"`
	Result    json.RawMessage `json:"result"`
}

// next reads one message, or returns the error that ended the connection.
func (l *live) next() (liveMsg, error) {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var m liveMsg
	if err := wsjson.Read(ctx, l.ws, &m); err != nil {
		return m, err
	}
	if versioned[m.Type] {
		if m.V < l.lastV {
			l.t.Fatalf("%s message has version %d after %d", m.Type, m.V, l.lastV)
		}
		l.lastV = m.V
	}
	return m, nil
}

// until reads messages until one of type typ arrives.
func (l *live) until(typ string) liveMsg {
	l.t.Helper()
	for {
		m, err := l.next()
		if err != nil {
			l.t.Fatalf("waiting for %q: %v", typ, err)
		}
		if m.Type == typ {
			return m
		}
	}
}

func TestGuestAndMemberPlayLive(t *testing.T) {
	h := newHarness(t)
	ada, adaAcct := h.signup("ada")

	// A guest hosts; anyone with the link can see the table.
	var created tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{
		"game": "four-in-a-row", "name": "Theo",
	}, &created)
	if created.Token == "" || created.Seat != 0 || created.Link != "http://nightlight.test/t/"+created.Slug {
		t.Fatalf("create: %+v", created)
	}
	theo := &client{h: h}
	guestAuth := func(method, path string, body any, want int) {
		t.Helper()
		req := map[string]string{"Authorization": "Guest " + created.Token}
		res := theo.doWith(method, path, body, req)
		if res.status != want {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, res.status, want, res.body)
		}
	}

	var sum table.Summary
	h.anon().must(http.StatusOK, "GET", "/api/tables/"+created.Slug, nil, &sum)
	if sum.OpenSeats != 1 || sum.Seats[0].Name != "Theo" || sum.Seats[0].Kind != "guest" || sum.YourSeat != nil {
		t.Fatalf("summary: %+v", sum)
	}

	// The member joins as themselves.
	var joined tableResponse
	ada.must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{}, &joined)
	if joined.Seat != 1 || joined.Token != "" || joined.Table.Seats[1].UserID != adaAcct.ID {
		t.Fatalf("join: %+v", joined)
	}
	res := h.anon().must(http.StatusConflict, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{"name": "Late"}, nil)
	if code, _ := res.errorOf(t); code != "full" {
		t.Fatalf("join a full table: %s", code)
	}

	var mine []table.Summary
	ada.must(http.StatusOK, "GET", "/api/tables/mine", nil, &mine)
	if len(mine) != 1 || mine[0].Slug != created.Slug || *mine[0].YourSeat != 1 {
		t.Fatalf("mine: %+v", mine)
	}

	// Only the host may start, and not before Ada is ready.
	ada.must(http.StatusForbidden, "POST", "/api/tables/"+created.Slug+"/start", nil, nil)
	h.anon().must(http.StatusUnauthorized, "POST", "/api/tables/"+created.Slug+"/start", nil, nil)
	guestAuth("POST", "/api/tables/"+created.Slug+"/start", nil, http.StatusConflict)

	host := h.dial(created.Slug, created.Token)
	if w := host.until("welcome"); w.Seat != 0 || w.Phase != "lobby" {
		t.Fatalf("welcome: %+v", w)
	}
	member := h.dial(created.Slug, ada.token)
	member.until("welcome")
	member.send(map[string]any{"type": "ready", "ref": "r1"})
	member.until("ack")
	guestAuth("POST", "/api/tables/"+created.Slug+"/start", nil, http.StatusNoContent)

	st := host.until("state")
	if st.Phase != "playing" || len(st.Legal) != 7 {
		t.Fatalf("host state: %+v", st)
	}
	v := st.V
	for i := range 7 {
		p, col := host, "3"
		if i%2 == 1 {
			p, col = member, "4"
		}
		p.send(map[string]any{"type": "move", "v": v, "move": col, "moveId": "m" + itoa(int64(i))})
		p.until("ack")
		v++
	}
	over := member.until("game-over")
	var result struct{ Winners []int }
	json.Unmarshal(over.Result, &result)
	if !slices.Equal(result.Winners, []int{0}) {
		t.Fatalf("game over: %s", over.Result)
	}
}

func TestLiveRejectsBadHellos(t *testing.T) {
	h := newHarness(t)
	var created tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Theo"}, &created)
	var other tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Mia"}, &other)

	// A guest token only opens its own table.
	const ended = "Your session has ended. Sign in or join the table again."
	if m := h.dial(created.Slug, other.Token).until("error"); m.Message != ended {
		t.Fatalf("a token for another table: %+v", m)
	}
	if m := h.dial(created.Slug, "not-a-session").until("error"); m.Message != ended {
		t.Fatalf("an unknown session: %+v", m)
	}
	// A member without a seat finds nothing, whether or not the table
	// exists, so connections can't be used to find tables.
	bob, _ := h.signup("bob")
	if m := h.dial(created.Slug, bob.token).until("closed"); m.Reason != "not_found" {
		t.Fatalf("unseated member: %+v", m)
	}
	if m := h.dial("no-such-table-10", bob.token).until("closed"); m.Reason != "not_found" {
		t.Fatalf("member at a missing table: %+v", m)
	}
	// A token is checked before the table is looked up.
	if m := h.dial("no-such-table-10", created.Token).until("error"); m.Message != ended {
		t.Fatalf("a token for another table, at a missing one: %+v", m)
	}
	// A player whose table has gone is told so, and stops reconnecting.
	h.anon().doWith("DELETE", "/api/tables/"+other.Slug, nil, map[string]string{"Authorization": "Guest " + other.Token})
	if m := h.dial(other.Slug, other.Token).until("closed"); m.Reason != "not_found" {
		t.Fatalf("a cancelled table: %+v", m)
	}
}

func TestTableLobbyEndpoints(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")

	h.anon().must(http.StatusBadRequest, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, nil)
	h.anon().must(http.StatusBadRequest, "POST", "/api/tables", map[string]any{"game": "chess-960", "name": "Theo"}, nil)
	h.anon().must(http.StatusForbidden, "POST", "/api/tables", map[string]any{
		"game": "four-in-a-row", "name": "Theo", "setup": map[string]any{"pace": "slow"},
	}, nil)

	var created tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{
		"game": "four-in-a-row", "seat": 1, "setup": map[string]any{"clock": map[string]int{"initial": 300, "increment": 2}},
	}, &created)
	if created.Seat != 1 || created.Token != "" || created.Table.Setup.Clock.Initial != 300 {
		t.Fatalf("member create: %+v", created)
	}

	var guest tableResponse
	h.anon().must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{"name": "Theo"}, &guest)
	if guest.Seat != 0 || guest.Token == "" {
		t.Fatalf("guest join: %+v", guest)
	}
	theo := &client{h: h}
	auth := map[string]string{"Authorization": "Guest " + guest.Token}

	// The guest can't reconfigure or cancel; the host can.
	if r := theo.doWith("PATCH", "/api/tables/"+created.Slug, map[string]any{"setup": map[string]any{}}, auth); r.status != http.StatusForbidden {
		t.Fatalf("guest configure: %d", r.status)
	}
	var sum table.Summary
	ada.must(http.StatusOK, "PATCH", "/api/tables/"+created.Slug, map[string]any{"setup": map[string]any{"fillWithBots": true}}, &sum)
	if !sum.Setup.FillWithBots || sum.Setup.Clock != nil {
		t.Fatalf("configure: %+v", sum.Setup)
	}
	if r := theo.doWith("POST", "/api/tables/"+created.Slug+"/leave", nil, auth); r.status != http.StatusNoContent {
		t.Fatalf("guest leave: %d %s", r.status, r.body)
	}
	ada.must(http.StatusConflict, "POST", "/api/tables/"+created.Slug+"/leave", nil, nil)
	ada.must(http.StatusNoContent, "DELETE", "/api/tables/"+created.Slug, nil, nil)

	// The table closes on its own goroutine; give it a moment.
	deadline := time.Now().Add(2 * time.Second)
	for h.anon().do("GET", "/api/tables/"+created.Slug, nil).status != http.StatusNotFound {
		if time.Now().After(deadline) {
			t.Fatal("cancelled table still there")
		}
		time.Sleep(10 * time.Millisecond)
	}

	var games []game.Info
	h.anon().must(http.StatusOK, "GET", "/api/games", nil, &games)
	var ids []string
	for _, g := range games {
		ids = append(ids, g.ID)
	}
	want := []string{
		"chess", "checkers", "go", "backgammon", "four-in-a-row", "ludo", "solitaire", "hearts",
		"spades", "eights", "gin-rummy", "poker", "dominoes", "mahjong", "yacht",
		"landlord",
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("games: %v", ids)
	}
	if hearts := games[slices.Index(ids, "hearts")]; hearts.MinPlayers != 4 || len(hearts.Options) != 1 || hearts.Options[0].Default != "100" {
		t.Fatalf("hearts: %+v", hearts)
	}

	// Game options are checked when a table is set up.
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{
		"game": "hearts", "name": "Theo", "setup": map[string]any{"options": map[string]string{"points": "50"}},
	}, nil)
	res := h.anon().do("POST", "/api/tables", map[string]any{
		"game": "hearts", "name": "Theo", "setup": map[string]any{"options": map[string]string{"points": "75"}},
	})
	if code, _ := res.errorOf(t); res.status != http.StatusBadRequest || code != "invalid" || !strings.Contains(string(res.body), `\"75\" is not a choice for Play to`) {
		t.Fatalf("a bad option: %d %s", res.status, res.body)
	}
}

// TestRemovedGuestHasNoSeat has a host take back the seat of a guest who has
// gone quiet. When the guest's app reconnects, with a pass that is still
// good, it is told there is no seat for it, and joining again works.
func TestRemovedGuestHasNoSeat(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	var created, guest tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &created)
	path := "/api/tables/" + created.Slug
	h.anon().must(http.StatusOK, "POST", path+"/join", map[string]any{"name": "Theo"}, &guest)
	as := map[string]string{"Authorization": "Guest " + guest.Token}
	theo := map[string]any{"seat": guest.Seat, "name": "Theo"}

	if res := h.anon().doWith("POST", path+"/remove", map[string]any{"seat": 0, "name": "ada"}, as); res.status != http.StatusForbidden {
		t.Fatalf("a guest removes the host: %d %s", res.status, res.body)
	}
	h.anon().must(http.StatusUnauthorized, "POST", path+"/remove", theo, nil)
	ada.must(http.StatusConflict, "POST", path+"/remove", map[string]any{"seat": guest.Seat, "name": "Mia"}, nil)

	live := h.dial(created.Slug, guest.Token)
	live.until("lobby")
	ada.must(http.StatusNoContent, "POST", path+"/remove", theo, nil)
	if m := live.until("closed"); m.Reason != "removed" {
		t.Fatalf("the guest is told %+v", m)
	}
	if m, err := h.dial(created.Slug, guest.Token).next(); err != nil || m.Type != "closed" || m.Reason != "not_found" {
		t.Fatalf("reconnecting without a seat: %+v, %v", m, err)
	}
	if res := h.anon().doWith("POST", path+"/join", map[string]any{"name": "Theo"}, as); res.status != http.StatusOK {
		t.Fatalf("joining again: %d %s", res.status, res.body)
	}
}

func TestGuestTokensOnlyOpenTheirTable(t *testing.T) {
	h := newHarness(t)
	var theo, mia tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Theo"}, &theo)
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Mia"}, &mia)
	as := func(token string) map[string]string { return map[string]string{"Authorization": "Guest " + token} }

	// Mia's pass is for Mia's own table, even though Mia is a guest at the
	// same kind of game.
	for _, path := range []string{"/start", "/leave"} {
		res := h.anon().doWith("POST", "/api/tables/"+theo.Slug+path, nil, as(mia.Token))
		if code, _ := res.errorOf(t); res.status != http.StatusUnauthorized || code != "bad_guest_token" {
			t.Fatalf("%s with another table's pass: %d %s", path, res.status, res.body)
		}
	}

	// Looking at a table with the wrong pass shows it as to anyone.
	res := h.anon().doWith("GET", "/api/tables/"+theo.Slug, nil, as(mia.Token))
	var sum table.Summary
	if res.status != http.StatusOK || json.Unmarshal(res.body, &sum) != nil || sum.YourSeat != nil {
		t.Fatalf("summary with another table's pass: %d %s", res.status, res.body)
	}
	// Joining with it joins as a new guest, under the name given.
	res = h.anon().doWith("POST", "/api/tables/"+theo.Slug+"/join", map[string]any{"name": "Mia"}, as(mia.Token))
	var joined tableResponse
	if res.status != http.StatusOK || json.Unmarshal(res.body, &joined) != nil || joined.Seat != 1 || joined.Token == "" || joined.Token == mia.Token {
		t.Fatalf("join with another table's pass: %d %s", res.status, res.body)
	}
	h.anon().doWith("POST", "/api/tables/"+theo.Slug+"/leave", nil, as(joined.Token))
	if res := h.anon().doWith("GET", "/api/tables/"+theo.Slug, nil, as(joined.Token)); res.status != http.StatusOK {
		t.Fatalf("summary: %d", res.status)
	}
}

func TestLiveRateLimit(t *testing.T) {
	h := newHarness(t)
	var created tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Theo"}, &created)
	l := h.dial(created.Slug, created.Token)
	l.until("welcome")

	// burst sends n pings at once and counts the pongs and refusals.
	burst := func(n int) (pongs, refused int) {
		t.Helper()
		for range n {
			l.send(map[string]any{"type": "ping"})
		}
		for pongs+refused < n {
			m, err := l.next()
			if err != nil {
				t.Fatalf("after %d pongs and %d refusals: %v", pongs, refused, err)
			}
			switch {
			case m.Type == "pong":
				pongs++
			case m.Type == "error" && m.Message == "Too many messages; slow down.":
				refused++
			}
		}
		return pongs, refused
	}

	if p, r := burst(11); p != 10 || r != 1 {
		t.Fatalf("10 messages a second are allowed: %d pongs, %d refused", p, r)
	}
	time.Sleep(1100 * time.Millisecond)
	// A new second: ten more are fine, and the connection survives being
	// told off forty times.
	if p, r := burst(50); p != 10 || r != 40 {
		t.Fatalf("in a new second: %d pongs, %d refused", p, r)
	}
	// One more, and it is closed.
	l.send(map[string]any{"type": "ping"})
	if m, err := l.next(); err == nil {
		t.Fatalf("a flood should end the connection, got %+v", m)
	}
}

func TestTableLookupsAreLimited(t *testing.T) {
	h := newHarness(t)
	var created tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Theo"}, &created)
	theo := map[string]string{"Authorization": "Guest " + created.Token}
	ada, _ := h.signup("ada")
	bea, _ := h.signup("bea")

	// Finding tables is free; guessing at links is not. Someone without a
	// session is counted by address.
	for range 40 {
		h.anon().must(http.StatusOK, "GET", "/api/tables/"+created.Slug, nil, nil)
	}
	for i := range 30 {
		h.anon().must(http.StatusNotFound, "GET", "/api/tables/no-such-table-"+itoa(int64(i)), nil, nil)
	}
	h.anon().must(http.StatusTooManyRequests, "GET", "/api/tables/"+created.Slug, nil, nil)
	h.anon().must(http.StatusTooManyRequests, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{"name": "Mia"}, nil)

	// Others on the same address carry on: Theo, at the table, and
	// members, who are counted on their own.
	if r := h.anon().doWith("GET", "/api/tables/"+created.Slug, nil, theo); r.status != http.StatusOK {
		t.Fatalf("Theo looking at his own table: %d %s", r.status, r.body)
	}
	h.dial(created.Slug, created.Token).until("welcome")
	ada.must(http.StatusOK, "GET", "/api/tables/"+created.Slug, nil, nil)

	// A member's misses count against them, the invite pages' too.
	for i := range 30 {
		bea.must(http.StatusNotFound, "GET", "/api/tables/gone-table-"+itoa(int64(i))+"/invites", nil, nil)
	}
	bea.must(http.StatusTooManyRequests, "GET", "/api/tables/"+created.Slug, nil, nil)
	bea.must(http.StatusTooManyRequests, "GET", "/api/tables/"+created.Slug+"/invites", nil, nil)
	ada.must(http.StatusOK, "GET", "/api/tables/"+created.Slug, nil, nil)

	// Ten minutes later they may look again.
	h.ahead.Store(int64(10 * time.Minute))
	h.anon().must(http.StatusOK, "GET", "/api/tables/"+created.Slug, nil, nil)
	bea.must(http.StatusOK, "GET", "/api/tables/"+created.Slug, nil, nil)
}

func TestLiveDuringShutdown(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	var created tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &created)
	l := h.dial(created.Slug, ada.token)
	l.until("welcome")

	// The server stops: Ada is sent away to come back after the restart.
	if err := h.api.tables.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	for {
		m, err := l.next()
		if err != nil {
			break
		}
		if m.Type == "closed" {
			t.Fatalf("a restart must not say the table has closed: %+v", m)
		}
	}
	// Reconnecting before the server has stopped says to try again rather
	// than that the table is gone, and so does the API.
	again := h.dial(created.Slug, ada.token)
	if _, err := again.next(); websocket.CloseStatus(err) != websocket.StatusServiceRestart {
		t.Fatalf("reconnect during shutdown ended with %v", err)
	}
	if code, _ := ada.do("GET", "/api/tables/"+created.Slug, nil).errorOf(t); code != "closing" {
		t.Fatalf("table lookup during shutdown: %s", code)
	}
}
