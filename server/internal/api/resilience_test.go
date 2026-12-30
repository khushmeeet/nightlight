package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"
)

// These tests are about what goes wrong around a game: connections that
// drop, a database that goes away, a server that restarts, players who
// all reach for the last seat at once, and clients that misbehave. They
// run the whole API against a real database.

// match is a game of Four in a Row in progress over the API. Seat 0
// hosts and moves first.
type match struct {
	h      *harness
	slug   string
	tokens [2]string
	lives  [2]*live
	v      int64 // the version the next move is made at
	moves  int
}

// startMatch connects both seats of a two-seat table, readies seat 1 and
// has start begin the game.
func startMatch(h *harness, slug string, tokens [2]string, start func()) *match {
	h.t.Helper()
	m := &match{h: h, slug: slug, tokens: tokens}
	for i := range 2 {
		m.connect(i)
	}
	m.lives[1].send(map[string]any{"type": "ready", "ref": "ready"})
	m.lives[1].until("ack")
	start()
	for i := range 2 {
		st := m.lives[i].until("state")
		if st.Phase != "playing" {
			h.t.Fatalf("seat %d after start: %+v", i, st)
		}
		m.v = st.V
	}
	return m
}

// memberMatch starts a game that host created and guest joined. Either
// may be a member or a guest: a nil client is a guest, named name.
func memberMatch(h *harness, host *client, guestName string) (*match, string) {
	h.t.Helper()
	var created, joined tableResponse
	host.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &created)
	h.anon().must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{"name": guestName}, &joined)
	m := startMatch(h, created.Slug, [2]string{host.token, joined.Token}, func() {
		host.must(http.StatusNoContent, "POST", "/api/tables/"+created.Slug+"/start", nil, nil)
	})
	return m, joined.Token
}

// membersMatch starts a game between two members.
func membersMatch(h *harness, host, other *client) *match {
	h.t.Helper()
	var created tableResponse
	host.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &created)
	other.must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{}, nil)
	return startMatch(h, created.Slug, [2]string{host.token, other.token}, func() {
		host.must(http.StatusNoContent, "POST", "/api/tables/"+created.Slug+"/start", nil, nil)
	})
}

// guestsMatch starts a game between two guests.
func guestsMatch(h *harness) *match {
	h.t.Helper()
	var created, joined tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Theo"}, &created)
	h.anon().must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{"name": "Mia"}, &joined)
	return startMatch(h, created.Slug, [2]string{created.Token, joined.Token}, func() {
		res := h.anon().doWith("POST", "/api/tables/"+created.Slug+"/start", nil, map[string]string{"Authorization": "Guest " + created.Token})
		if res.status != http.StatusNoContent {
			h.t.Fatalf("start: %d %s", res.status, res.body)
		}
	})
}

// connect opens a new connection for seat i, as a client does when it
// reconnects, and returns its welcome. It reads the table's state, which
// follows the welcome, too.
func (m *match) connect(i int) liveMsg {
	m.h.t.Helper()
	l := m.h.dial(m.slug, m.tokens[i])
	m.lives[i] = l
	w := l.until("welcome")
	if st, err := l.next(); err != nil || (st.Type != "lobby" && st.Type != "state") || st.V != w.V {
		m.h.t.Fatalf("seat %d's welcome at version %d was followed by %+v, %v", i, w.V, st, err)
	}
	return w
}

// send sends seat i's move and returns its moveId.
func (m *match) send(i int, col string) string {
	m.h.t.Helper()
	id := fmt.Sprintf("move-%d", m.moves)
	m.lives[i].send(map[string]any{"type": "move", "v": m.v, "move": col, "moveId": id, "ref": id})
	return id
}

// play has seat i drop a piece in column col, and checks the mover is
// acked and the other seat is told, once. It returns what the other seat
// was sent: state, or game-over if the move ended the game.
func (m *match) play(i int, col string) liveMsg {
	m.h.t.Helper()
	m.send(i, col)
	if a := m.lives[i].until("ack"); a.V <= m.v {
		m.h.t.Fatalf("seat %d's move %s acked at version %d, at %d", i, col, a.V, m.v)
	}
	m.moves++
	for {
		msg, err := m.lives[1-i].next()
		if err != nil {
			m.h.t.Fatalf("seat %d waiting to hear of the move: %v", 1-i, err)
		}
		switch {
		case msg.Type == "state" && msg.Phase == "finished", msg.Type == "game-over":
			// The end of the game is a version of its own; the final state
			// comes before game-over.
			if msg.V != m.v+2 {
				m.h.t.Fatalf("%s: the game ended at version %d after %d: %+v", m.slug, msg.V, m.v, msg)
			}
			if msg.Type == "game-over" {
				m.v = msg.V
				return msg
			}
		case msg.Type == "state":
			if msg.V != m.v+1 {
				m.h.t.Fatalf("%s: seat %d's move %s (move %d) came out at version %d, want %d", m.slug, i, col, m.moves, msg.V, m.v+1)
			}
			m.v = msg.V
			return msg
		}
	}
}

// win plays the game out from a board with no pieces in columns 3 and 4
// beyond the given moves: seat 0 stacks column 3 while seat 1 stacks 4.
// It returns the game-over seat 1 was sent.
func (m *match) win(played int) liveMsg {
	m.h.t.Helper()
	for i := played; ; i++ {
		seat, col := i%2, "3"
		if seat == 1 {
			col = "4"
		}
		if msg := m.play(seat, col); msg.Type == "game-over" {
			return msg
		}
		if i > 10 {
			m.h.t.Fatal("the game didn't end")
		}
	}
}

// quiet checks that a connection is sent nothing but presence before it
// answers a ping: whatever the table did before then, this seat didn't
// hear of it.
func (l *live) quiet() {
	l.t.Helper()
	l.send(map[string]any{"type": "ping"})
	for {
		m, err := l.next()
		if err != nil {
			l.t.Fatalf("waiting for pong: %v", err)
		}
		switch m.Type {
		case "pong":
			return
		case "presence":
		default:
			l.t.Fatalf("sent %+v", m)
		}
	}
}

// end reads until the connection ends, and returns what it was sent and
// how it was closed.
func (l *live) end() ([]liveMsg, websocket.StatusCode) {
	l.t.Helper()
	var got []liveMsg
	for {
		m, err := l.next()
		if err != nil {
			return got, websocket.CloseStatus(err)
		}
		got = append(got, m)
	}
}

func playCount(t *testing.T, c *client, game string) int {
	t.Helper()
	var me meResponse
	c.must(http.StatusOK, "GET", "/api/me", nil, &me)
	return me.PlayCounts[game]
}

func TestLiveThroughDatabaseOutage(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	bea, _ := h.signup("bea")
	m := membersMatch(h, ada, bea)
	g := guestsMatch(h)
	m.play(0, "3")
	g.play(0, "3")

	h.db.Down()
	if res := h.anon().do("GET", "/api/health", nil); res.status != http.StatusInternalServerError {
		t.Fatalf("health with the database down: %d %s", res.status, res.body)
	}

	// Bea's move can't be stored, so it is refused, and Ada never hears
	// of it.
	m.send(1, "4")
	if r := m.lives[1].until("reject"); r.Reason != "save_failed" || r.V != m.v {
		t.Fatalf("a move that can't be saved: %+v", r)
	}
	m.lives[0].quiet()

	// Guests' games are kept in memory only, so they carry on.
	g.play(1, "4")
	g.play(0, "3")

	// Bea's connection drops. Coming back while the database is down, she
	// is asked to try again, not told her session has ended: a client
	// told that would stop reconnecting for good.
	m.lives[1].ws.CloseNow()
	msgs, code := h.dial(m.slug, bea.token).end()
	if code != websocket.StatusTryAgainLater || len(msgs) != 0 {
		t.Fatalf("reconnecting with the database down: sent %+v, closed with %v", msgs, code)
	}
	// Guests can still come back, as their passes are signed, not stored.
	g.lives[1].ws.CloseNow()
	if w := g.connect(1); w.V != g.v {
		t.Fatalf("guest back during the outage: %+v", w)
	}

	h.db.Up()
	h.anon().must(http.StatusOK, "GET", "/api/health", nil, nil)
	if w := m.connect(1); w.V != m.v {
		t.Fatalf("back after the outage at version %d, want %d", w.V, m.v)
	}
	// The move is sent again and goes through this time, once.
	m.play(1, "4")
	over := m.win(2)
	var result struct{ Winners []int }
	json.Unmarshal(over.Result, &result)
	if !slices.Equal(result.Winners, []int{0}) {
		t.Fatalf("result: %s", over.Result)
	}
	g.win(3)
	for _, c := range []*client{ada, bea} {
		if n := playCount(t, c, "four-in-a-row"); n != 1 {
			t.Fatalf("plays counted: %d", n)
		}
	}
}

func TestLiveAcrossRestart(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	bea, _ := h.signup("bea")
	members := membersMatch(h, ada, bea)
	mixed, _ := memberMatch(h, ada, "Mia")
	guests := guestsMatch(h)
	for _, m := range []*match{members, mixed, guests} {
		m.play(0, "3")
		m.play(1, "4")
	}
	// Ada is part way through her move at the members' table.
	members.send(0, "3")
	members.lives[0].until("ack")
	members.moves++
	members.v++

	h.restart()

	// Tables with members are saved. Their players are not told the table
	// has closed, so their apps reconnect.
	for _, m := range []*match{members, mixed} {
		for i, l := range m.lives {
			msgs, _ := l.end()
			for _, msg := range msgs {
				if msg.Type == "closed" {
					t.Fatalf("seat %d of a saved table was sent %+v", i, msg)
				}
			}
		}
	}
	// A table of guests only is lost, and its players are told why.
	for i, l := range guests.lives {
		msgs, _ := l.end()
		if len(msgs) == 0 || msgs[len(msgs)-1].Type != "closed" || msgs[len(msgs)-1].Reason != "restarting" {
			t.Fatalf("guest %d at shutdown was sent %+v", i, msgs)
		}
	}
	if msgs, _ := h.dial(guests.slug, guests.tokens[0]).end(); len(msgs) != 1 || msgs[0].Reason != "not_found" {
		t.Fatalf("guest back after the restart: %+v", msgs)
	}

	// The new server finds the saved tables, as it was.
	var mine []struct{ Slug string }
	ada.must(http.StatusOK, "GET", "/api/tables/mine", nil, &mine)
	if len(mine) != 2 {
		t.Fatalf("Ada's tables after the restart: %+v", mine)
	}
	for _, m := range []*match{members, mixed} {
		for i := range 2 {
			if w := m.connect(i); w.V != m.v || w.Phase != "playing" {
				t.Fatalf("seat %d back after the restart: %+v, want version %d", i, w, m.v)
			}
		}
	}
	members.play(1, "4")
	members.win(4)
	mixed.win(2)
	if n := playCount(t, ada, "four-in-a-row"); n != 2 {
		t.Fatalf("Ada's plays: %d", n)
	}

	// A restart after the games have ended counts nothing again.
	h.restart()
	h.restart()
	if a, b := playCount(t, ada, "four-in-a-row"), playCount(t, bea, "four-in-a-row"); a != 2 || b != 1 {
		t.Fatalf("plays after more restarts: Ada %d, Bea %d", a, b)
	}
}

// TestShutdownTellsGuestsBeforeExiting checks that the server has sent
// every guest the news that a restart lost their table by the time
// Shutdown returns: the process exits soon after, and whatever it hasn't
// sent by then is lost, leaving the guest's app reconnecting to nothing.
// A server that doesn't wait for that loses the race most of the time,
// and the test runs it a few times to be sure.
func TestShutdownTellsGuestsBeforeExiting(t *testing.T) {
	h := newHarness(t)
	for round := range 5 {
		m := guestsMatch(h)
		m.play(0, "3")
		if err := h.tables.Shutdown(context.Background()); err != nil {
			t.Fatal(err)
		}
		h.exit()
		for i, l := range m.lives {
			msgs, _ := l.end()
			if len(msgs) == 0 || msgs[len(msgs)-1].Type != "closed" || msgs[len(msgs)-1].Reason != "restarting" {
				t.Fatalf("round %d: guest %d was sent %+v before the server exited", round, i, msgs)
			}
		}
		h.restart()
	}
}

func TestMoveResentOnANewConnection(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	bea, _ := h.signup("bea")
	m := membersMatch(h, ada, bea)

	// Ada's move is played, but her connection drops before the ack
	// reaches her.
	v := m.v
	id := m.send(0, "3")
	if st := m.lives[1].until("state"); st.V != v+1 {
		t.Fatalf("Bea sees version %d", st.V)
	}
	m.lives[0].ws.CloseNow()
	p := m.lives[1].until("presence")
	if p.Seat != 0 || p.Connected || p.HeldUntil == nil || time.Until(*p.HeldUntil) < 50*time.Second || time.Until(*p.HeldUntil) > time.Minute {
		t.Fatalf("Bea is told of Ada's dropped connection: %+v", p)
	}

	// Her app comes back and sends the move again. It was played already,
	// so it is acked and not played twice.
	if w := m.connect(0); w.V != v+1 {
		t.Fatalf("Ada back at version %d", w.V)
	}
	m.lives[0].send(map[string]any{"type": "move", "v": v, "move": "3", "moveId": id, "ref": "again"})
	if a := m.lives[0].until("ack"); a.Ref != "again" || a.V != v+1 {
		t.Fatalf("resent move: %+v", a)
	}
	if p := m.lives[1].until("presence"); p.Seat != 0 || !p.Connected {
		t.Fatalf("Bea is told Ada is back: %+v", p)
	}
	m.lives[1].quiet()
	// The same move with a new id is a different move, made too late.
	m.lives[0].send(map[string]any{"type": "move", "v": v, "move": "3", "moveId": "new", "ref": "late"})
	if r := m.lives[0].until("reject"); r.Ref != "late" || r.Reason != "stale" {
		t.Fatalf("a move from before the last one: %+v", r)
	}
	if st := m.lives[0].until("state"); st.V != v+1 {
		t.Fatalf("a stale move is answered with the latest state, not %+v", st)
	}
	m.v, m.moves = v+1, 1
	m.play(1, "4")
}

func TestFriendsSeeATableConnectionComeAndGo(t *testing.T) {
	h := newHarness(t)
	ada, adaAcct := h.signup("ada")
	bea, _ := h.signup("bea")
	befriend(ada, bea, "bea")
	events := bea.events() // Bea has the app open; Ada doesn't.
	var created tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &created)

	adaAsSeen := func() friend {
		t.Helper()
		var friends []friend
		bea.must(http.StatusOK, "GET", "/api/friends", nil, &friends)
		for _, f := range friends {
			if f.ID == adaAcct.ID {
				return f
			}
		}
		t.Fatalf("Ada isn't among Bea's friends: %+v", friends)
		return friend{}
	}
	if f := adaAsSeen(); f.Online || f.Playing != nil {
		t.Fatalf("Ada before she sits down: %+v", f)
	}

	l := h.dial(created.Slug, ada.token)
	l.until("welcome")
	waitEvent(t, events, "friends")
	if f := adaAsSeen(); !f.Online || f.Playing == nil || f.Playing.Game != "four-in-a-row" || f.Playing.Table != "" {
		t.Fatalf("Ada at her table: %+v", f)
	}

	// Her connection drops: Bea's app is told to look again, and sees Ada
	// offline, last seen just now.
	dropped := time.Now()
	l.ws.CloseNow()
	waitEvent(t, events, "friends")
	if f := adaAsSeen(); f.Online || f.Playing != nil || f.LastSeenAt.Before(dropped.Add(-time.Second)) {
		t.Fatalf("Ada after her connection dropped: %+v", f)
	}

	// She comes back.
	h.dial(created.Slug, ada.token).until("welcome")
	waitEvent(t, events, "friends")
	if f := adaAsSeen(); !f.Online || f.Playing == nil {
		t.Fatalf("Ada back at her table: %+v", f)
	}

	// Bea joins her: Ada is now playing with Bea, at this table.
	bea.must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{}, nil)
	h.dial(created.Slug, bea.token).until("welcome")
	if f := adaAsSeen(); f.Playing == nil || f.Playing.Table != created.Slug {
		t.Fatalf("Ada at Bea's table: %+v", f)
	}
}

func TestOnlyOneJoinGetsTheLastSeat(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	var created tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &created)
	var tokens []string
	for i := range 4 {
		c, _ := h.signup(fmt.Sprintf("joiner%d", i))
		tokens = append(tokens, c.token, "") // a member, and a guest
	}

	// Everyone asks for the last seat at once.
	codes := make([]int, len(tokens))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, token := range tokens {
		wg.Go(func() {
			body := map[string]any{"name": fmt.Sprintf("Guest %d", i)}
			if token != "" {
				body = map[string]any{}
			}
			b, _ := json.Marshal(body)
			req, _ := http.NewRequest("POST", h.srv.URL+"/api/tables/"+created.Slug+"/join", bytes.NewReader(b))
			req.Header.Set("Content-Type", "application/json")
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			<-start
			if res, err := http.DefaultClient.Do(req); err == nil {
				codes[i] = res.StatusCode
				res.Body.Close()
			}
		})
	}
	close(start)
	wg.Wait()

	won := 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			won++
		case http.StatusConflict:
		default:
			t.Fatalf("join statuses: %v", codes)
		}
	}
	if won != 1 {
		t.Fatalf("%d joins got the last seat: %v", won, codes)
	}
	var sum struct {
		OpenSeats int
		Seats     []struct{ Name string }
	}
	h.anon().must(http.StatusOK, "GET", "/api/tables/"+created.Slug, nil, &sum)
	if sum.OpenSeats != 0 || len(sum.Seats) != 2 {
		t.Fatalf("table after the rush: %+v", sum)
	}
}

func TestLiveRefusesMisbehaviour(t *testing.T) {
	h := newHarness(t)
	var created tableResponse
	h.anon().must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row", "name": "Theo"}, &created)
	const helloFirst = "The first message must be hello."

	// The first message must be a hello.
	for _, first := range []string{`{"type":"ping"}`, `{not json`, `"hello"`, `{"type":"move","move":"3"}`} {
		l := h.connect(created.Slug)
		if err := l.ws.Write(context.Background(), websocket.MessageText, []byte(first)); err != nil {
			t.Fatal(err)
		}
		msgs, code := l.end()
		if len(msgs) != 1 || msgs[0].Message != helloFirst || code != websocket.StatusPolicyViolation {
			t.Fatalf("first message %s: sent %+v, closed with %v", first, msgs, code)
		}
	}

	l := h.dial(created.Slug, created.Token)
	l.until("welcome")
	write := func(s string) {
		t.Helper()
		if err := l.ws.Write(context.Background(), websocket.MessageText, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	// What can't be read is answered, and the connection stays.
	write(`{not json`)
	if m := l.until("error"); m.Message != "That message is not valid JSON." {
		t.Fatalf("bad JSON: %+v", m)
	}
	l.quiet()
	l.send(map[string]any{"type": "teleport", "ref": "t"})
	if m := l.until("reject"); m.Reason != "bad_message" || m.Ref != "t" {
		t.Fatalf("unknown message: %+v", m)
	}
	// A move before the game has started is refused.
	l.send(map[string]any{"type": "move", "move": "3", "v": 1, "ref": "m"})
	if m := l.until("reject"); m.Reason != "wrong_phase" || m.Ref != "m" {
		t.Fatalf("a move in the lobby: %+v", m)
	}
	// Only the host may start, and not alone.
	l.send(map[string]any{"type": "start", "ref": "s"})
	if m := l.until("reject"); m.Ref != "s" {
		t.Fatalf("start alone: %+v", m)
	}
	// A message far bigger than any the app sends ends the connection.
	write(`{"type":"ping","pad":"` + strings.Repeat("x", 8<<10) + `"}`)
	if _, code := l.end(); code != websocket.StatusMessageTooBig {
		t.Fatalf("an oversized message closed the connection with %v", code)
	}
	// The player can still come back.
	h.dial(created.Slug, created.Token).until("welcome")
}

// TestMemberWhoseSeatIsntStoredYet connects a member who has joined a table
// while the database was too slow to store it. They have a seat, so they
// must not be told the table is gone: a client told that gives up.
func TestMemberWhoseSeatIsntStoredYet(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	bea, me := h.signup("bea")
	var created tableResponse
	ada.must(http.StatusCreated, "POST", "/api/tables", map[string]any{"game": "four-in-a-row"}, &created)
	bea.must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", map[string]any{}, nil)

	conn, err := pgx.Connect(t.Context(), h.db.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if tag, err := conn.Exec(t.Context(), "DELETE FROM seats WHERE user_id = $1", me.ID); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("forget the seat: %v, %v", tag, err)
	}
	h.dial(created.Slug, bea.token).until("welcome")
}
