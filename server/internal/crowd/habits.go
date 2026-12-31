package crowd

import (
	"fmt"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/judge"
)

// kind is a kind of player: what they do when it is their turn, or when
// they are tired of waiting for it.
type kind struct {
	name string
	does []habit
}

type habit struct {
	weight int
	what   string
	do     func(p *person)
}

var kinds = []*kind{
	{"regular", []habit{{95, "move", move}, {2, "sync", resync}, {3, "look at Your games", list}}},
	{"dropper", []habit{{75, "move", move}, {10, "drop", dropOut}, {4, "lose the signal", loseSignal}, {5, "second tab", secondTab}, {3, "phone asleep", stopReading}, {3, "sync", resync}}},
	{"quitter", []habit{{88, "move", move}, {3, "resign", giveUp}, {3, "quit", quit}, {3, "delete account", deleteAccount}, {3, "drop", dropOut}}},
	{"staller", []habit{{70, "move", move}, {25, "stall", stall}, {5, "sync", resync}}},
	{"cheater", []habit{{55, "move", move}, {45, "cheat", cheat}}},
	{"vandal", []habit{{65, "move", move}, {15, "rubbish", rubbish}, {4, "flood", flood}, {4, "stop reading", stopReading}, {4, "second tab", secondTab}, {8, "bad request", func(p *person) { p.badRequest() }}}},
	{"socialiser", []habit{{70, "move", move}, {12, "draw", drawish}, {6, "look at Your games", list}, {6, "look around", lookAround}, {6, "sync", resync}}},
}

// move makes one of the moves p is offered, which must be played unless the
// table moved on before it arrived.
func move(p *person) {
	start := time.Now()
	r, a := p.ask(func() *judge.Request {
		if p.state == nil || len(p.state.Legal) == 0 {
			return nil
		}
		return &judge.Request{Type: "move", V: p.state.V, Move: pick(p.state.Legal), MoveID: fmt.Sprintf("%s-m%d", p.name, p.refs+1)}
	})
	switch {
	case a == nil:
	case a.Type == "ack":
		p.last = r
	case a.Reason == "save_failed" && p.c.excused(start):
		p.c.did("move refused as it couldn't be saved")
		p.pause(time.Second)
	case a.V == r.V:
		p.ev.problem("%s's move %q was offered at version %d, but refused there: %s", p.name, r.Move, r.V, a.Reason)
	default:
		p.c.did("move that came too late")
	}
}

func resync(p *person) {
	p.ask(func() *judge.Request { return &judge.Request{Type: "sync"} })
}

// list looks at Your games, which must have the table in it.
func list(p *person) {
	ev := p.ev
	if !p.member {
		return
	}
	ev.mu.Lock()
	v, link := ev.v, p.link
	ev.mu.Unlock()
	start := time.Now()
	var tables []struct {
		Slug     string
		V        int64
		YourSeat *int
	}
	if a := p.call("look at Your games", "GET", "/api/tables/mine", nil, &tables); !a.ok() || p.c.excused(start) {
		return
	}
	ev.mu.Lock()
	defer ev.mu.Unlock()
	if link == nil || p.link != link || ev.closed != "" {
		return
	}
	for _, t := range tables {
		if t.Slug == ev.slug {
			if t.V < v || t.YourSeat == nil || *t.YourSeat != p.seat {
				ev.wrong("%s's games show version %d, after %d was seen, and seat %v, not %d", p.name, t.V, v, t.YourSeat, p.seat)
			}
			return
		}
	}
	ev.wrong("%s's games don't show the table they are at", p.name)
}

// stayAway keeps p away for d, or until the evening needs them.
func (p *person) stayAway(d time.Duration) {
	for until := time.Now().Add(d); time.Now().Before(until); {
		p.ev.mu.Lock()
		hurry := p.ev.hurry
		p.ev.mu.Unlock()
		if hurry || !p.pause(200*time.Millisecond) {
			return
		}
	}
}

func dropOut(p *person) {
	p.drop()
	away := between(0, 20*time.Second)
	if chance(8) {
		away = between(50*time.Second, 80*time.Second) // perhaps for too long
	}
	p.stayAway(away)
}

// loseSignal has the connection go silent without either side being told,
// and p connect again once they have a signal.
func loseSignal(p *person) {
	p.ev.mu.Lock()
	l := p.link
	if l != nil {
		p.ev.note("%s loses the signal", l.name)
		l.left = true
		if l.deaf == nil {
			l.deaf = make(chan struct{})
		}
		p.lost = append(p.lost, l)
		p.link, p.lostAt = nil, time.Now()
	}
	p.ev.mu.Unlock()
	p.stayAway(between(time.Second, 15*time.Second))
}

// secondTab opens the table again while it is still open. The first tab
// must be told and closed.
func secondTab(p *person) {
	p.ev.mu.Lock()
	old := p.link
	p.ev.mu.Unlock()
	if old == nil || !p.connect() {
		return
	}
	select {
	case <-old.gone:
	case <-time.After(15 * time.Second):
		p.ev.problem("%s opened a second tab, but the first is still open", p.name)
	}
}

// stopReading has p's app stop reading, as a phone that goes to sleep does,
// which must hold nobody else up. Their seat may be given up for it.
func stopReading(p *person) {
	ev := p.ev
	ev.mu.Lock()
	l := p.link
	if l == nil || l.deaf != nil {
		ev.mu.Unlock()
		return
	}
	ev.note("%s stops reading", l.name)
	stop := make(chan struct{})
	l.deaf = stop
	p.away = time.Hour
	ev.mu.Unlock()
	p.stayAway(between(5*time.Second, 40*time.Second))
	ev.mu.Lock()
	if l.deaf == stop {
		l.listen()
	}
	ev.mu.Unlock()
}

func stall(p *person) { p.stayAway(between(3*time.Second, 45*time.Second)) }

func giveUp(p *person) {
	p.ev.mu.Lock()
	can := p.state != nil && p.state.Phase == "playing" && !p.state.Seats[p.seat].Out && !p.state.Seats[p.seat].Resigned
	if can {
		p.resigned = true
	}
	p.ev.mu.Unlock()
	if can {
		p.granted(judge.Request{Type: "resign"}, "wrong_phase")
	}
}

// quit leaves for good, without a word.
func quit(p *person) {
	p.ev.mu.Lock()
	p.gone = true
	p.ev.note("%s leaves for good", p.name)
	p.ev.mu.Unlock()
	p.drop()
}

func deleteAccount(p *person) {
	if !p.member || !chance(40) {
		return
	}
	c, ev := p.c, p.ev
	c.mu.Lock()
	rushing := p.rushing
	p.deleting = !rushing
	c.mu.Unlock()
	if rushing {
		return // their sign-in must find the account
	}
	ev.mu.Lock()
	p.gone = true
	ev.note("%s deletes their account", p.name)
	ev.mu.Unlock()
	p.app.stop() // there is nothing more to hear
	for range 5 {
		start := time.Now()
		a := p.call("delete an account", "DELETE", "/api/me", map[string]string{"password": p.password}, nil)
		if a.ok() || a.status == http.StatusUnauthorized && c.excused(start) {
			break // the second time, the answer to the first was lost
		}
		if a.status != 0 && a.status < 500 {
			ev.problem("%s couldn't delete their account: %v", p.name, a)
			return
		}
		time.Sleep(2 * time.Second)
	}
	ev.mu.Lock()
	c.mu.Lock()
	p.deleted = true
	c.mu.Unlock()
	ev.mu.Unlock()
	start := time.Now()
	if a, _ := p.send("a stale session", "GET", "/api/me", "Bearer "+p.token, nil); a.ok() && !c.excused(start.Add(-10*time.Second)) {
		ev.problem("%s deleted their account, but is still signed in", p.name)
	}
}

// cheat tries a move or a request that must be refused.
func cheat(p *person) {
	ev := p.ev
	var must []string // the reasons it may be refused for
	var played bool   // it may also be played, or have been
	r, a := p.ask(func() *judge.Request {
		st := p.state
		if st == nil || st.Phase != "playing" {
			return nil
		}
		mv := "x"
		if len(ev.seen) > 0 {
			mv = pick(ev.seen)
		}
		id := fmt.Sprintf("%s-c%d", p.name, p.refs+1)
		switch mathrand.IntN(8) {
		case 0, 1:
			// Another time's move, or someone else's.
			must = []string{"illegal", "not_your_turn"}
		case 2:
			must = []string{"illegal", "not_your_turn"}
			mv = pick([]string{"", " ", mv + " ", "0" + mv, "+" + mv, mv + "\n", "-1", "null", "raise:-5", "bid:99", "undo", "💥", strings.Repeat("9", 3000)})
		case 3:
			return &judge.Request{Type: "move", V: st.V + 1000 + mathrand.Int64N(1000), Move: mv, MoveID: id}
		case 4:
			// An old view: refused as stale, or played if it still holds.
			if len(st.Legal) == 0 {
				return nil
			}
			played = true
			return &judge.Request{Type: "move", V: st.V - 1 - mathrand.Int64N(5), Move: pick(st.Legal), MoveID: id}
		case 5:
			// The last move again, as an app that never heard the ack would.
			if p.last.MoveID == "" {
				return nil
			}
			played = true
			again := p.last
			return &again
		case 6:
			return &judge.Request{Type: pick([]string{"start", "ready", "unready"})}
		case 7:
			if ev.drawFrom >= 0 {
				return nil
			}
			return &judge.Request{Type: "answer-draw", Accept: true}
		}
		if slices.Contains(st.Legal, mv) || strings.HasPrefix(mv, "offer:") {
			return nil
		}
		return &judge.Request{Type: "move", V: st.V, Move: mv, MoveID: id}
	})
	if a == nil || played {
		return
	}
	ev.mu.Lock()
	defer ev.mu.Unlock()
	switch {
	case a.Type == "ack" && r.Type == "answer-draw":
		// Someone offered one just then.
	case a.Type == "ack" && a.V <= r.V+1:
		ev.wrong("%s's %s %q at version %d was allowed", p.name, r.Type, r.Move, r.V)
	case a.Type == "reject" && len(must) > 0 && a.V == r.V && !slices.Contains(must, a.Reason):
		ev.wrong("%s's move %q was refused as %s, not %q", p.name, r.Move, a.Reason, must)
	}
}

// rubbish sends what no app would.
func rubbish(p *person) {
	ev := p.ev
	junk := pick([]string{
		"", "{", "[]", "null", "42", `"hello"`, "{}", `{"type":7}`, `{"type":"nonsense"}`, `{"type":"move"}`, `{"type":"move","v":"x"}`,
		`{"type":"move","v":-1,"move":null}`, `{"type":"hello","token":"again"}`, `{"type":"answer-draw","accept":"yes"}`,
		`{"type":"move","v":99999999999999999999}`, "\x00\x01\x02", `{"type":"ping","type":"sync"}`, strings.Repeat("[", 4000), strings.Repeat("x", 5000),
	})
	ev.mu.Lock()
	l := p.link
	ev.note("%s sends %.40q", p.name, junk)
	ev.mu.Unlock()
	if l == nil {
		return
	}
	start := time.Now()
	writeRaw(l.ws, []byte(junk))
	p.pause(time.Second) // so as not to send too much
	select {
	case <-l.gone:
		if len(junk) <= 4096 && !p.c.excused(start) && !p.wifiTrouble(start) {
			ev.mu.Lock()
			if l.goodbye == "" && ev.closed == "" {
				ev.wrong("%s was cut off for sending %.40q (%d)", p.name, junk, l.why)
			}
			ev.mu.Unlock()
		}
	default:
	}
}

// flood sends far too much at once, and may be cut off for it.
func flood(p *person) {
	p.ev.mu.Lock()
	l := p.link
	n := 20 + mathrand.IntN(300)
	p.ev.note("%s sends %d messages at once", p.name, n)
	p.ev.mu.Unlock()
	if l == nil {
		return
	}
	for range n {
		write(l.ws, judge.Request{Type: pick([]string{"ping", "ping", "sync"})})
	}
	p.pause(1100 * time.Millisecond)
}

func drawish(p *person) {
	ev := p.ev
	var offered, allowed bool
	r, a := p.ask(func() *judge.Request {
		if p.state == nil || p.state.Phase != "playing" {
			return nil
		}
		if ev.drawFrom >= 0 && ev.drawFrom != p.seat {
			offered = true
			return &judge.Request{Type: "answer-draw", Accept: chance(25)}
		}
		allowed = ev.info.Draws && ev.drawFrom < 0
		return &judge.Request{Type: "offer-draw"}
	})
	if a != nil && a.Type == "ack" && !offered && !allowed && !ev.info.Draws {
		ev.problem("%s's %s was allowed in a game without draws", p.name, r.Type)
	}
}

// lookAround does what people do in the rest of the app.
func lookAround(p *person) {
	if !p.member {
		p.call("look at the games", "GET", "/api/games", nil, nil)
		return
	}
	switch mathrand.IntN(5) {
	case 0:
		p.call("search for people", "GET", fmt.Sprintf("/api/users/search?q=p%d", mathrand.IntN(100)), nil, nil)
	case 1:
		p.call("look at friends", "GET", "/api/friends", nil, nil)
	case 2:
		var me struct{ ID int64 }
		if a := p.call("look at my account", "GET", "/api/me", nil, &me); a.ok() && me.ID != p.id {
			p.c.problem(nil, "%s sees the account of %d, not %d", p.name, me.ID, p.id)
		}
	case 3:
		p.call("look at groups", "GET", "/api/groups", nil, nil)
	case 4:
		p.call("look at sessions", "GET", "/api/auth/sessions", nil, nil)
	}
}

// Pests ---------------------------------------------------------------------------

// request is one that must be refused, but politely.
type request struct {
	method, path, body string
	auth               string
	want               []int
}

// badRequest makes a request that no app would.
func (p *person) badRequest() {
	slug := "nobody-here-1"
	auth := ""
	if p.token != "" {
		auth = "Bearer " + p.token
	}
	if p.ev != nil {
		slug = p.ev.slug
	}
	some := []request{
		{"POST", "/api/tables", "{", auth, []int{400}},
		{"POST", "/api/tables", "", auth, []int{400}},
		{"POST", "/api/tables", `{"game":"tag","name":"x"}`, auth, []int{400}},
		{"POST", "/api/tables", `{"game":"chess","name":"x","setup":{"players":99}}`, auth, []int{400}},
		{"POST", "/api/tables", `{"game":"chess","name":"x","setup":{"clock":{"initial":-1}}}`, auth, []int{400}},
		{"POST", "/api/tables", `{"game":"chess","name":"x","seat":7}`, auth, []int{400}},
		{"POST", "/api/tables", `{"game":"chess","name":"` + strings.Repeat("x", 100<<10) + `"}`, auth, []int{413}},
		{"POST", "/api/tables/" + slug + "/start", "", "Guest forged.token", []int{401, 404}},
		{"POST", "/api/tables/" + slug + "/start", "", "", []int{401, 404}},
		{"DELETE", "/api/tables/" + slug, "", "Bearer made-up", []int{401, 404}},
		{"GET", "/api/tables/%00", "", auth, []int{400}},
		{"GET", "/api/tables/%ff%fe", "", auth, []int{400}},
		{"POST", "/api/tables/a%00b/join", `{"name":"x"}`, "", []int{400}},
		{"GET", "/api/tables/" + strings.Repeat("a", 3000), "", auth, []int{404}},
		{"GET", "/api/add/%00", "", "", []int{404, 400}},
		{"GET", "/api/friends", "", "", []int{401}},
		{"GET", "/api/me", "", "Bearer made-up", []int{401}},
		{"POST", "/api/auth/login", `{"login":"a\u0000b","password":"x"}`, "", []int{401, 400}},
		{"POST", "/api/auth/login", `{"login":"a\u0000@b.c","password":"x"}`, "", []int{401, 400}},
		{"POST", "/api/auth/login", `[1,2,3]`, "", []int{400}},
		{"POST", "/api/auth/signup", `{"email":"a\u0000@b.c","password":"long enough","name":"x","handle":"somebody"}`, "", []int{400}},
		{"POST", "/api/auth/signup", `{"email":"a@b.c","password":"short","name":"x","handle":"somebody"}`, "", []int{400}},
		{"POST", "/api/auth/forgot-password", `{"email":"a\u0000@b.c"}`, "", []int{200, 204, 202, 400}},
		{"POST", "/api/auth/reset-password", `{"token":"\u0000","password":"long enough"}`, "", []int{400, 404, 410}},
		{"PUT", "/api/me", "", auth, []int{405, 404}},
		{"GET", "/api/nowhere", "", auth, []int{404}},
	}
	if p.token != "" {
		some = append(some,
			request{"GET", "/api/users/%00", "", auth, []int{404, 400}},
			request{"GET", "/api/users/search?q=%00", "", auth, []int{200, 400}},
			request{"GET", "/api/users/search?q=%25%25", "", auth, []int{200, 400}},
			request{"PATCH", "/api/me", `{"name":"a\u0000b"}`, auth, []int{400}},
			request{"PATCH", "/api/me", `{"handle":"P 1"}`, auth, []int{400}},
			request{"POST", "/api/friend-requests", `{"handle":"\u0000"}`, auth, []int{404, 400}},
			request{"POST", "/api/friend-requests", `{"handle":"` + p.name + `"}`, auth, []int{400}},
			request{"POST", "/api/groups", `{"name":"\u0000","colour":"#000000"}`, auth, []int{400}},
			request{"POST", "/api/groups", `{"name":"x","colour":"#000000","memberIds":[999999999]}`, auth, []int{400, 404}},
			request{"DELETE", "/api/friends/99999999999999999999", "", auth, []int{400, 404}},
			request{"DELETE", "/api/friends/-1", "", auth, []int{400, 404}},
			request{"POST", "/api/invites/0/accept", "", auth, []int{404, 400}},
			request{"DELETE", "/api/auth/sessions/0", "", auth, []int{404, 400}},
			request{"POST", "/api/tables/nobody-here-1/invites", `{"userIds":[1]}`, auth, []int{404}},
		)
	}
	r := pick(some)
	start := time.Now()
	a, _ := p.send("a bad request", r.method, r.path, r.auth, []byte(r.body))
	if a.status == 0 || a.status >= 500 || a.status == http.StatusTooManyRequests || p.c.excused(start) {
		return // noted already, if it is wrong
	}
	if !slices.Contains(r.want, a.status) {
		p.c.problem(nil, "%s %.80s %.120q got %v, not %v", r.method, r.path, r.body, a, r.want)
	}
}

// pester makes bad requests all evening, as a guest and as a member.
func (c *crowd) pester() {
	member := c.newcomer(true)
	member.signUp()
	guest := c.newcomer(false)
	for c.pause(between(0, 200*time.Millisecond)) {
		pick([]*person{member, guest}).badRequest()
	}
}

// patience is how long the server may put up with someone who doesn't say
// what they want.
const patience = 45 * time.Second

// dawdle opens connections that never get to the point. The server must
// end each of them, or enough would use it up.
func (c *crowd) dawdle() {
	if c.For < patience+5*time.Second {
		return
	}
	kinds := map[string]string{
		"half a header":            "GET /api/games HTTP/1.1\r\nHost: x\r\nX-A: ",
		"a request without a body": "POST /api/auth/signup HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 500\r\n\r\n{\"email\":",
		"a table without a hello":  "GET /api/tables/x/live HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n",
	}
	var all sync.WaitGroup
	for what, says := range kinds {
		all.Go(func() {
			start := time.Now()
			conn, err := net.Dial("tcp", c.srv.addr)
			if err != nil {
				return
			}
			defer conn.Close()
			conn.Write([]byte(says))
			conn.SetReadDeadline(start.Add(patience))
			buf := make([]byte, 4096)
			for err == nil {
				_, err = conn.Read(buf)
			}
			if e, ok := err.(net.Error); ok && e.Timeout() && !c.down.since(start) {
				c.problem(nil, "someone who sent %s is still connected after %v", what, patience)
			}
		})
	}
	all.Wait()
}

// rush has many members sign in at the same moment, as after an email to
// everyone. Those who play should hardly notice.
func (c *crowd) rush() {
	c.mu.Lock()
	var who []*person
	for _, p := range c.regulars {
		if !p.deleted && !p.deleting && len(who) < c.Rush {
			p.rushing = true
			who = append(who, p)
		}
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		for _, p := range who {
			p.rushing = false
		}
		c.mu.Unlock()
	}()
	c.Say("%d members sign in at once", len(who))
	start := time.Now()
	var all sync.WaitGroup
	for _, p := range who {
		// On another device, so as not to disturb how they play.
		phone := &person{c: c, name: p.name, id: p.id, password: p.password, base: "http://" + c.srv.addr, addr: p.addr}
		all.Go(func() { phone.signIn("sign in, in a rush") })
	}
	all.Wait()
	c.Say("they were all signed in after %v", time.Since(start).Round(time.Millisecond))
}
