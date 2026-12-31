package crowd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"

	"github.com/khushmeeet/nightlight/server/internal/judge"
)

// person is one simulated player. Their own goroutine runs them; what the
// table tells them is guarded by the evening's mutex.
type person struct {
	c    *crowd
	name string // unique in the crowd, and their handle if they have one
	kind *kind
	addr string // where they connect from
	base string // where they reach the server

	member   bool
	id       int64
	password string
	token    string // of their session
	deleted  bool
	// These two keep a rush and a deletion apart, guarded by the crowd's
	// mutex: one who has begun to delete their account isn't asked to sign
	// in, and one signing in in a rush doesn't delete it meanwhile.
	deleting bool
	rushing  bool
	friends  map[int64]bool
	app      *stream // what the app hears while it is open, for a member

	seating
	wake    chan struct{}  // told whenever the table says something
	reading sync.WaitGroup // the readers of their connections
}

// seating is a person's place at a table, forgotten before the next one.
type seating struct {
	ev     *evening
	pass   string // a guest's token for the table
	seated bool
	seat   int
	sureAt time.Time // when they were last sure of their seat
	link   *link
	lost   []*link // given up without a word, but still open
	links  int
	refs   int
	tries  int // to connect, without success

	answered bool // they said yes to an invite, but don't know if it arrived

	state, lobby *judge.Message
	last         judge.Request // the last move that was acked
	lostAt       time.Time     // when a connection that worked last ended
	away         time.Duration // the longest they have been away
	resigned     bool
	gone         bool // they won't be back
	wasOut       bool
	asked        bool          // for a rematch
	next         string        // their token for the rematch, if they need one
	heardNext    bool          // of the rematch
	doing        judge.Request // the move they are making
	doneAt       time.Time     // when they sent it
}

// newcomer makes up a person.
func (c *crowd) newcomer(member bool) *person {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.people++
	n := c.people
	p := &person{
		c: c, name: fmt.Sprintf("p%04d", n), kind: pick(c.kinds), member: member, friends: map[int64]bool{},
		addr: fmt.Sprintf("10.%d.%d.%d", n>>16&255, n>>8&255, n&255),
		base: "http://" + c.srv.addr, wake: make(chan struct{}, 1),
	}
	p.password = "the password of " + p.name
	if chance(20) {
		p.base = "http://" + c.wifi.addr()
	}
	if member {
		c.members++
	}
	return p
}

// answer is what came back for a request.
type answer struct {
	status int // 0 if nothing did
	code   string
}

func (a answer) ok() bool { return a.status >= 200 && a.status < 300 }

func (a answer) String() string { return strings.TrimSpace(fmt.Sprintf("%d %s", a.status, a.code)) }

// call makes a request to the API, as the app would. what is its name in
// the report. An answer that only a server in trouble gives is a problem,
// unless it is in trouble.
func (p *person) call(what, method, path string, body, out any) answer {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	auth := ""
	switch {
	case p.token != "":
		auth = "Bearer " + p.token
	case p.pass != "":
		auth = "Guest " + p.pass
	}
	a, got := p.send(what, method, path, auth, data)
	if a.ok() && out != nil {
		if err := json.Unmarshal(got, out); err != nil {
			p.c.problem(nil, "%s: an answer of %.200q: %v", what, got, err)
		}
	}
	return a
}

func (p *person) send(what, method, path, auth string, body []byte) (answer, []byte) {
	req, err := http.NewRequest(method, p.base+path, bytes.NewReader(body))
	if err != nil {
		panic(err)
	}
	req.Header.Set("X-Forwarded-For", p.addr)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	start := time.Now()
	var data []byte
	res, err := p.c.http.Do(req)
	if err == nil {
		data, err = io.ReadAll(res.Body)
		res.Body.Close()
	}
	excused := p.c.excused(start)
	if err != nil {
		if !excused && !p.wifiTrouble(start) {
			p.c.problem(nil, "%s (%s %s): %v, after %v", what, method, path, err, time.Since(start).Round(time.Millisecond))
		}
		return answer{}, nil
	}
	if !excused && p.steady() {
		p.c.took(what, time.Since(start))
	}
	a := answer{status: res.StatusCode}
	var e struct{ Error struct{ Code string } }
	if a.status >= 400 {
		if json.Unmarshal(data, &e) != nil || e.Error.Code == "" {
			p.c.problem(nil, "%s (%s %s): %d without a reason: %.200q", what, method, path, a.status, data)
		}
		a.code = e.Error.Code
	}
	busy := a.status == http.StatusServiceUnavailable && a.code == "busy" && strings.Contains(string(body), `"password"`)
	if busy {
		p.c.did("told to try again, as the server was busy: " + what)
	}
	if a.status >= 500 && !busy && !excused {
		p.c.problem(nil, "%s (%s %s %.200s): %v", what, method, path, body, a)
	}
	if a.status == http.StatusTooManyRequests {
		p.c.did("refused as too many: " + what)
	}
	return a, data
}

// steady reports whether p has a good connection, whose times say
// something about the server.
func (p *person) steady() bool { return p.base == "http://"+p.c.srv.addr }

// wifiTrouble reports whether p's connection, not the server, may have
// failed since at.
func (p *person) wifiTrouble(at time.Time) bool { return !p.steady() && p.c.wifiDown.since(at) }

type session struct {
	Token string
	User  struct{ ID int64 }
}

// signUp gives a member their account, trying until it works.
func (p *person) signUp() {
	body := map[string]string{"email": p.name + "@example.com", "password": p.password, "name": p.name, "handle": p.name}
	for range 20 {
		start := time.Now()
		var s session
		switch a := p.call("sign up", "POST", "/api/auth/signup", body, &s); {
		case a.ok():
			p.id, p.token = s.User.ID, s.Token
			p.c.mu.Lock()
			p.c.regulars = append(p.c.regulars, p)
			p.c.mu.Unlock()
			return
		case a.status == 400 && p.c.excused(start):
			// The account was made, but the answer was lost.
			p.name += "x"
			body["handle"] = p.name
		case a.status != 0 && a.status < 500:
			p.c.problem(nil, "%s couldn't sign up: %v", p.name, a)
			p.member = false
			return
		}
		time.Sleep(between(time.Second, 3*time.Second))
	}
	p.member = false
}

// signIn signs in again, by handle or by email.
func (p *person) signIn(what string) {
	login := p.name
	if chance(30) {
		login += "@example.com"
	}
	p.token = ""
	for !p.c.isLate() {
		start := time.Now()
		var s session
		a := p.call(what, "POST", "/api/auth/login", map[string]string{"login": login, "password": p.password}, &s)
		if a.ok() {
			if s.User.ID != p.id {
				p.c.problem(nil, "%s signed in as someone else: %d, not %d", p.name, s.User.ID, p.id)
			}
			p.token = s.Token
			return
		}
		if a.status != 0 && a.status < 500 && !p.c.excused(start) {
			p.c.problem(nil, "%s couldn't sign in: %v", p.name, a)
			return
		}
		p.c.pause(between(time.Second, 3*time.Second))
	}
}

// The app -----------------------------------------------------------------------

// stream is the event stream a member's app keeps open. It reconnects on
// its own.
type stream struct {
	stop context.CancelFunc

	mu    sync.Mutex
	since time.Time            // when it was last opened, or zero
	heard map[string]time.Time // when each kind of event last came
}

// openApp has a member's app listen for events.
func (p *person) openApp() {
	ctx, stop := context.WithCancel(context.Background())
	s := &stream{stop: stop, heard: map[string]time.Time{}}
	p.app = s
	token := p.token
	if token == "" {
		return // it was time to go home before they had signed in again
	}
	go func() {
		client := &http.Client{Transport: p.c.http.Transport} // without a time limit
		for ctx.Err() == nil {
			start := time.Now()
			req, _ := http.NewRequestWithContext(ctx, "GET", p.base+"/api/events", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Forwarded-For", p.addr)
			if res, err := client.Do(req); err == nil {
				if res.StatusCode == http.StatusOK {
					s.listen(res.Body)
				} else if !p.c.excused(start) && ctx.Err() == nil {
					p.c.problem(nil, "%s's app can't listen for events: %d", p.name, res.StatusCode)
				}
				res.Body.Close()
			}
			s.mu.Lock()
			s.since = time.Time{}
			s.mu.Unlock()
			select {
			case <-ctx.Done():
			case <-time.After(between(time.Second, 3*time.Second)):
			}
		}
	}()
}

func (p *person) closeApp() {
	if p.app != nil {
		p.app.stop()
		p.app = nil
	}
}

func (s *stream) listen(body io.Reader) {
	lines := bufio.NewScanner(body)
	for lines.Scan() {
		line := lines.Text()
		s.mu.Lock()
		if line == ": connected" {
			s.since = time.Now()
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			var ev struct{ Type string }
			json.Unmarshal([]byte(data), &ev)
			s.heard[ev.Type] = time.Now()
		}
		s.mu.Unlock()
	}
}

// expect waits for an event of a kind that must come after at, and reports
// how long after it did. ok is false if it never came; one that listens
// only since later is excused.
func (s *stream) expect(kind string, at time.Time) (after time.Duration, ok bool) {
	for range 100 {
		s.mu.Lock()
		heard, since := s.heard[kind], s.since
		s.mu.Unlock()
		if !heard.Before(at) {
			return heard.Sub(at), true
		}
		if since.IsZero() || since.After(at) {
			return 0, true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0, false
}

// At a table --------------------------------------------------------------------

// link is one connection to a table. Its fields are guarded by the
// evening's mutex, but for the first three.
type link struct {
	name string
	ws   *websocket.Conn
	gone chan struct{} // closed once nothing more will be read

	welcome bool
	since   time.Time // when it was welcomed, or last began to read again
	v       int64
	behind  time.Time     // since when it has lacked the newest version, or zero
	deaf    chan struct{} // holds the reader up while it isn't nil
	left    bool          // p has given it up themselves
	waiting map[string]chan judge.Message
	goodbye string // what the table said as it closed
	why     websocket.StatusCode
}

// listen has the app read again, if it had stopped.
func (l *link) listen() {
	if l.deaf != nil {
		close(l.deaf)
		l.deaf, l.since = nil, time.Now()
	}
}

// answerTime is how long the server may take over anything.
const answerTime = 20 * time.Second

// smallEars makes a connection hold little that hasn't been read, so that
// the server notices an app that has stopped reading.
var smallEars = (&net.Dialer{Timeout: 10 * time.Second, Control: func(_, _ string, c syscall.RawConn) error {
	return c.Control(func(fd uintptr) { syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4<<10) })
}}).DialContext

// dial opens a WebSocket to the table at slug.
func (p *person) dial(slug string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), answerTime)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(p.base, "http")+"/api/tables/"+slug+"/live", &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: &http.Transport{DialContext: smallEars, DisableKeepAlives: true}},
		HTTPHeader: http.Header{"X-Forwarded-For": {p.addr}},
	})
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(1 << 20)
	return ws, nil
}

// connect connects p to the table, in place of any connection they have.
// It reports whether they were let in, and works out why not.
func (p *person) connect() bool {
	c, ev := p.c, p.ev
	c.gate.RLock()
	defer c.gate.RUnlock()
	start := time.Now()
	ws, err := p.dial(ev.slug)
	if err != nil {
		if !c.excused(start) && !p.wifiTrouble(start) {
			ev.problem("%s can't connect: %v, after %v", p.name, err, time.Since(start).Round(time.Millisecond))
		}
		p.tries++
		return false
	}
	token := p.pass
	if p.member {
		token = p.token
	}

	ev.mu.Lock()
	p.links++
	p.refs++
	l := &link{name: fmt.Sprintf("%s/%d", p.name, p.links), ws: ws, gone: make(chan struct{}), waiting: map[string]chan judge.Message{}}
	if p.link != nil {
		p.link.listen()
	}
	p.link = l
	r := judge.Request{Type: "hello", Token: token, Ref: fmt.Sprintf("%s-%d", p.name, p.refs)}
	came := make(chan judge.Message, 1)
	l.waiting[r.Ref] = came
	ev.note("%s connects", l.name)
	ev.judge.Sent(l.name, r)
	c.links.Add(1)
	p.reading.Go(func() { p.read(ev, l) })
	ev.mu.Unlock()
	write(l.ws, r)

	select {
	case <-came:
		if !c.excused(start) && p.steady() {
			c.took("connect to a table", time.Since(start))
		}
		p.tries = 0
		return true
	case <-l.gone:
	case <-time.After(answerTime):
		if !c.excused(start) {
			ev.problem("%s said hello %v ago, and the server hasn't answered", p.name, answerTime)
		}
		l.ws.CloseNow()
		<-l.gone
	}
	p.tries++
	p.refusedEntry(l, start)
	return false
}

// refusedEntry works out whether p may be turned away at the door.
func (p *person) refusedEntry(l *link, start time.Time) {
	c, ev := p.c, p.ev
	ev.mu.Lock()
	defer ev.mu.Unlock()
	ev.note("%s is turned away: %q (%d)", l.name, l.goodbye, l.why)
	// Whether they still have the seat they had is certain only if nothing
	// has happened since they were last there.
	sure := p.seated && !c.unsaved(p.sureAt)
	switch {
	case l.why == websocket.StatusPolicyViolation && p.seated && !p.deleted:
		ev.wrong("%s was refused for good (%d), and the app would give up", p.name, l.why)
	case l.goodbye == "not_found":
		if sure && ev.closed == "" && !ev.over {
			ev.wrong("%s was told the table is gone, but nothing should have ended it", p.name)
		}
		// Perhaps only the seat is gone. They will find out by asking for
		// it again.
		p.seated = false
	case l.goodbye != "":
		ev.closed = l.goodbye
	case !c.excused(start) && !p.wifiTrouble(start):
		ev.wrong("%s was disconnected (%d) before they were let in", p.name, l.why)
	}
}

// read passes on what arrives on a connection until it ends.
func (p *person) read(ev *evening, l *link) {
	c := p.c
	defer c.links.Add(-1)
	defer close(l.gone)
	defer l.ws.CloseNow()
	for {
		_, data, err := l.ws.Read(context.Background())
		ev.mu.Lock()
		if err != nil {
			l.why = websocket.CloseStatus(err)
			ev.judge.Ended(l.name)
			if p.ev == ev && p.link == l {
				p.link = nil
				if l.welcome && p.lostAt.IsZero() {
					p.lostAt = time.Now()
				}
				p.nudge()
			}
			ev.mu.Unlock()
			return
		}
		ev.hear(p, l, ev.judge.Received(l.name, data))
		deaf := l.deaf
		ev.mu.Unlock()
		c.did("message heard")
		if deaf != nil {
			select {
			case <-deaf:
			case <-c.alarmed():
			}
		}
	}
}

// nudge wakes p up, to look at the table again.
func (p *person) nudge() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func write(ws *websocket.Conn, r judge.Request) {
	data, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	writeRaw(ws, data)
}

// writeRaw sends raw bytes. A failure needs no handling: the reader sees
// the connection end.
func writeRaw(ws *websocket.Conn, data []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), answerTime)
	defer cancel()
	ws.Write(ctx, websocket.MessageText, data)
}

// ask sends the request that make thinks up, looking at the table as p
// sees it, and returns the answer. It returns nil if make has none, or the
// connection went before there was an answer.
func (p *person) ask(make_ func() *judge.Request) (judge.Request, *judge.Message) {
	c, ev := p.c, p.ev
	ev.mu.Lock()
	l := p.link
	if l == nil || !l.welcome {
		ev.mu.Unlock()
		return judge.Request{}, nil
	}
	r := make_()
	if r == nil {
		ev.mu.Unlock()
		return judge.Request{}, nil
	}
	p.refs++
	r.Ref = fmt.Sprintf("%s-%d", p.name, p.refs)
	came := make(chan judge.Message, 1)
	l.waiting[r.Ref] = came
	ev.judge.Sent(l.name, *r)
	start := time.Now()
	if r.Type == "move" {
		p.doing, p.doneAt = *r, start
	}
	ev.note("%s: %s %.60q (v%d)", p.name, r.Type, r.Move, r.V)
	ev.mu.Unlock()
	write(l.ws, *r)

	select {
	case m := <-came:
		if !c.excused(start) && p.steady() {
			c.took(r.Type+" answered", time.Since(start))
		}
		if m.Type == "reject" {
			ev.mu.Lock()
			ev.note("  %s refused: %s", p.name, m.Reason)
			ev.mu.Unlock()
		}
		return *r, &m
	case <-l.gone:
	case <-time.After(answerTime):
		if !c.excused(start) && !p.wifiTrouble(start) {
			ev.problem("%s's %s %q wasn't answered in %v", p.name, r.Type, r.Move, answerTime)
		}
		l.ws.CloseNow()
	}
	return *r, nil
}

// granted asks for something that must be granted, unless the table has
// moved on or the database is in trouble.
func (p *person) granted(r judge.Request, or ...string) bool {
	start := time.Now()
	var v int64
	_, a := p.ask(func() *judge.Request { v = p.link.v; return &r })
	if a == nil {
		return false
	}
	if a.Type != "ack" && a.V == v && !slices.Contains(or, a.Reason) && !((a.Reason == "save_failed" || a.Reason == "closing") && p.c.excused(start)) {
		p.ev.problem("%s's %s was refused: %s", p.name, r.Type, a.Reason)
	}
	return a.Type == "ack"
}

// drop loses p's connection, without a word.
func (p *person) drop() {
	p.ev.mu.Lock()
	l := p.link
	if l != nil {
		p.ev.note("%s drops", l.name)
		l.left = true
		l.listen()
	}
	p.ev.mu.Unlock()
	if l != nil {
		if chance(50) {
			l.ws.CloseNow()
		} else {
			l.ws.Close(websocket.StatusGoingAway, "")
		}
		<-l.gone
	}
}

// think is how long p takes over something.
func (p *person) think() time.Duration {
	d := time.Duration(mathrand.ExpFloat64() * float64(p.c.Think))
	return min(max(d, 120*time.Millisecond), 10*p.c.Think)
}
