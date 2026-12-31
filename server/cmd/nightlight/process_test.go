package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/khushmeeet/nightlight/server/internal/store/storetest"
)

// These tests run the server as a process, the way it is deployed, and
// stop it, kill it and start it again on the same database, while
// players are in the middle of a game.

// runServerEnv makes the test binary run the server instead of tests.
const runServerEnv = "NIGHTLIGHT_TEST_RUN_SERVER"

func TestMain(m *testing.M) {
	if os.Getenv(runServerEnv) == "1" {
		requestTimeout = time.Second
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// process is the server running as a child process.
type process struct {
	t    *testing.T
	cmd  *exec.Cmd
	base string
	logs *syncBuffer
	// exited is closed once the server has exited and err holds what
	// Wait returned. Only the goroutine that waits on cmd touches
	// cmd.ProcessState, so everything else learns of the exit here.
	exited chan struct{}
	err    error
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// freeAddr finds a port to listen on. The server keeps it across
// restarts, as a deployed one does, so clients reconnect to the same
// address.
func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// startServer runs the server on the database and waits until it is
// healthy.
func startServer(t *testing.T, dbURL, addr string) *process {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(),
		runServerEnv+"=1",
		"DATABASE_URL="+dbURL,
		"NIGHTLIGHT_ADDR="+addr,
		"NIGHTLIGHT_BASE_URL=http://"+addr,
		// A fixed secret, so guest passes outlive a restart.
		"NIGHTLIGHT_SECRET=process-test-secret-process-test-secret",
		"NIGHTLIGHT_STOCKFISH=no-stockfish-here",
		"NIGHTLIGHT_DEV=",
		"NIGHTLIGHT_WEB_DIR=",
	)
	p := &process{t: t, cmd: cmd, base: "http://" + addr, logs: &syncBuffer{}, exited: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = p.logs, p.logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		p.err = cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		select {
		case <-p.exited:
		default:
			cmd.Process.Kill()
			<-p.exited
		}
		if t.Failed() {
			t.Logf("server log:\n%s", p.logs)
		}
	})

	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case <-p.exited:
			t.Fatalf("the server exited at start: %v\n%s", p.err, p.logs)
		default:
		}
		if res, err := http.Get(p.base + "/api/health"); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return p
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server didn't become healthy:\n%s", p.logs)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// stop asks the server to stop, as a deploy does, and checks it stops
// cleanly.
func (p *process) stop() {
	p.t.Helper()
	p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.exited:
		if p.err != nil {
			p.t.Fatalf("the server stopped with %v:\n%s", p.err, p.logs)
		}
	case <-time.After(30 * time.Second):
		p.t.Fatalf("the server didn't stop:\n%s", p.logs)
	}
}

// kill ends the server at once, as a crash or a lost machine does.
func (p *process) kill() {
	p.t.Helper()
	p.cmd.Process.Kill()
	<-p.exited
}

// request makes an API request with auth, an Authorization header, and
// returns the status, decoding the body into out.
func (p *process) request(method, path, auth string, body, out any) int {
	p.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, p.base+path, r)
	if err != nil {
		p.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(b, out); err != nil {
			p.t.Fatalf("%s %s: %s: %v", method, path, b, err)
		}
	}
	return res.StatusCode
}

func (p *process) must(want int, method, path, auth string, body, out any) {
	p.t.Helper()
	if got := p.request(method, path, auth, body, out); got != want {
		p.t.Fatalf("%s %s: status %d, want %d", method, path, got, want)
	}
}

// signup makes a member and returns their Authorization header.
func (p *process) signup(handle string) string {
	p.t.Helper()
	var res struct{ Token string }
	p.must(http.StatusCreated, "POST", "/api/auth/signup", "", map[string]string{
		"email": handle + "@example.com", "password": "password-" + handle, "name": handle, "handle": handle,
	}, &res)
	return "Bearer " + res.Token
}

func (p *process) playCount(auth string) int {
	p.t.Helper()
	var me struct{ PlayCounts map[string]int }
	p.must(http.StatusOK, "GET", "/api/me", auth, nil, &me)
	return me.PlayCounts["four-in-a-row"]
}

type msg struct {
	Type   string `json:"type"`
	Ref    string `json:"ref"`
	V      int64  `json:"v"`
	Phase  string `json:"phase"`
	Reason string `json:"reason"`
}

type conn struct {
	t  *testing.T
	ws *websocket.Conn
}

func (p *process) dial(slug, token string) *conn {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(p.base, "http")+"/api/tables/"+slug+"/live", nil)
	if err != nil {
		p.t.Fatalf("dial: %v", err)
	}
	p.t.Cleanup(func() { ws.CloseNow() })
	c := &conn{t: p.t, ws: ws}
	c.send(map[string]any{"type": "hello", "token": token})
	return c
}

func (c *conn) send(v any) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, c.ws, v); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

func (c *conn) next() (msg, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var m msg
	err := wsjson.Read(ctx, c.ws, &m)
	return m, err
}

func (c *conn) until(typ string) msg {
	c.t.Helper()
	for {
		m, err := c.next()
		if err != nil {
			c.t.Fatalf("waiting for %s: %v", typ, err)
		}
		if m.Type == typ {
			return m
		}
	}
}

// end reads until the connection ends and returns what it was sent.
func (c *conn) end() []msg {
	c.t.Helper()
	var got []msg
	for {
		m, err := c.next()
		if errors.Is(err, context.DeadlineExceeded) {
			c.t.Fatal("the connection didn't end")
		}
		if err != nil {
			return got
		}
		got = append(got, m)
	}
}

// game is a game of Four in a Row between two players: seat 0 stacks
// column 3 and seat 1 column 4, so seat 0 wins on its fourth move.
type game struct {
	p      *process
	slug   string
	tokens [2]string // hello tokens
	conns  [2]*conn
	v      int64
	moves  int
}

// newGame has host make a table that joiner joins, and starts it. The
// auth values are Authorization headers; an empty joiner joins as a
// guest. A guest host is made by passing host "".
func newGame(p *process, host, joiner string) *game {
	p.t.Helper()
	var created, joined struct{ Slug, Token string }
	create := map[string]any{"game": "four-in-a-row"}
	if host == "" {
		create["name"] = "Theo"
	}
	p.must(http.StatusCreated, "POST", "/api/tables", host, create, &created)
	body := map[string]any{}
	if joiner == "" {
		body["name"] = "Mia"
	}
	p.must(http.StatusOK, "POST", "/api/tables/"+created.Slug+"/join", joiner, body, &joined)
	g := &game{p: p, slug: created.Slug}
	for i, auth := range []string{host, joiner} {
		g.tokens[i] = strings.TrimPrefix(auth, "Bearer ")
	}
	if host == "" {
		g.tokens[0], host = created.Token, "Guest "+created.Token
	}
	if joiner == "" {
		g.tokens[1] = joined.Token
	}
	for i := range 2 {
		g.connect(i)
	}
	g.conns[1].send(map[string]any{"type": "ready", "ref": "ready"})
	g.conns[1].until("ack")
	p.must(http.StatusNoContent, "POST", "/api/tables/"+g.slug+"/start", host, nil, nil)
	for i := range 2 {
		g.v = g.conns[i].until("state").V
	}
	return g
}

// connect connects seat i, now on server p, and returns its welcome. It
// reads the state that follows the welcome, too.
func (g *game) connect(i int) msg {
	g.p.t.Helper()
	g.conns[i] = g.p.dial(g.slug, g.tokens[i])
	w, err := g.conns[i].next()
	if err != nil || w.Type != "welcome" {
		g.p.t.Fatalf("seat %d connecting: %+v %v", i, w, err)
	}
	if st, err := g.conns[i].next(); err != nil || st.V != w.V {
		g.p.t.Fatalf("seat %d's welcome at version %d was followed by %+v %v", i, w.V, st, err)
	}
	return w
}

func (g *game) col(i int) string { return []string{"3", "4"}[i] }

// send sends the next move, by whoever is to move, and returns the seat.
func (g *game) send() int {
	i := g.moves % 2
	id := fmt.Sprintf("move-%d", g.moves)
	g.conns[i].send(map[string]any{"type": "move", "v": g.v, "move": g.col(i), "moveId": id, "ref": id})
	return i
}

// play makes the next move and checks it is acked and seen, and returns
// the version the other seat saw.
func (g *game) play() msg {
	g.p.t.Helper()
	i := g.send()
	g.conns[i].until("ack")
	g.moves++
	for {
		m, err := g.conns[1-i].next()
		if err != nil {
			g.p.t.Fatalf("seat %d waiting for move %d: %v", 1-i, g.moves, err)
		}
		if m.Type == "state" && m.Phase == "playing" && m.V != g.v+1 {
			g.p.t.Fatalf("move %d came out at version %d after %d", g.moves, m.V, g.v)
		}
		if m.Type == "state" && m.Phase == "playing" || m.Type == "game-over" {
			g.v = m.V
			return m
		}
	}
}

func TestServerRestartsAndCrashes(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the server as a process")
	}
	_, db := storetest.NewWithControl(t)
	addr := freeAddr(t)
	p := startServer(t, db.URL(), addr)

	ada, bea := p.signup("ada"), p.signup("bea")
	members := newGame(p, ada, bea)
	guests := newGame(p, "", "")
	members.play()
	members.play()
	guests.play()

	// A deploy. Members' sockets close without the table closing, so
	// their apps reconnect; a table of guests only is lost, and they are
	// told so.
	p.stop()
	for i, c := range members.conns {
		for _, m := range c.end() {
			if m.Type == "closed" {
				t.Fatalf("seat %d of a members' table was sent %+v at shutdown", i, m)
			}
		}
	}
	for i, c := range guests.conns {
		got := c.end()
		if len(got) == 0 || got[len(got)-1].Type != "closed" || got[len(got)-1].Reason != "restarting" {
			t.Fatalf("guest %d at shutdown: %+v", i, got)
		}
	}

	p = startServer(t, db.URL(), addr)
	members.p, guests.p = p, p
	for i := range 2 {
		if w := members.connect(i); w.V != members.v || w.Phase != "playing" {
			t.Fatalf("seat %d after a restart: %+v, want version %d", i, w, members.v)
		}
	}
	if got := p.dial(guests.slug, guests.tokens[0]).end(); len(got) != 1 || got[0].Reason != "not_found" {
		t.Fatalf("a guest after a restart: %+v", got)
	}
	members.play()

	// A crash, between moves: the game comes back as it was.
	p.kill()
	p = startServer(t, db.URL(), addr)
	members.p = p
	for i := range 2 {
		if w := members.connect(i); w.V != members.v {
			t.Fatalf("seat %d after a crash: %+v, want version %d", i, w, members.v)
		}
	}

	// A crash as a move arrives, before the server has read it, and then
	// one after it was saved but before the ack went out. Either way the
	// app, sending the move again after reconnecting, has it played once.
	crashDuringMove := func(saved bool) {
		t.Helper()
		before := members.v
		i := members.send()
		if saved {
			// The other seat hears of a move once it is saved.
			if st := members.conns[1-i].until("state"); st.V != before+1 {
				t.Fatalf("the move came out at version %d", st.V)
			}
		}
		p.kill()
		p = startServer(t, db.URL(), addr)
		members.p = p
		w := members.connect(i)
		if saved && w.V != before+1 || !saved && w.V != before && w.V != before+1 {
			t.Fatalf("after a crash during a move: version %d, from %d", w.V, before)
		}
		members.connect(1 - i)
		members.send()
		if a := members.conns[i].until("ack"); a.V != before+1 {
			t.Fatalf("the resent move: %+v, want version %d", a, before+1)
		}
		if w.V == before {
			if st := members.conns[1-i].until("state"); st.V != before+1 {
				t.Fatalf("the other seat sees the resent move at version %d", st.V)
			}
		}
		// Whatever the other seat is sent next comes after a ping: it
		// hears of no move twice.
		members.conns[1-i].send(map[string]any{"type": "ping"})
		for {
			m, err := members.conns[1-i].next()
			if err != nil {
				t.Fatalf("waiting for pong: %v", err)
			}
			if m.Type == "pong" {
				break
			}
			if m.Type != "presence" {
				t.Fatalf("the other seat was sent %+v", m)
			}
		}
		members.v = before + 1
		members.moves++
	}
	crashDuringMove(false)
	crashDuringMove(true)

	for {
		if m := members.play(); m.Type == "game-over" {
			break
		}
		if members.moves > 7 {
			t.Fatal("the game didn't end")
		}
	}
	if a, b := p.playCount(ada), p.playCount(bea); a != 1 || b != 1 {
		t.Fatalf("plays counted: Ada %d, Bea %d", a, b)
	}

	// Stopped and crashed after the game ended, nothing is counted again.
	p.stop()
	p = startServer(t, db.URL(), addr)
	p.kill()
	p = startServer(t, db.URL(), addr)
	if a, b := p.playCount(ada), p.playCount(bea); a != 1 || b != 1 {
		t.Fatalf("plays counted after more restarts: Ada %d, Bea %d", a, b)
	}
}

// Someone may start a request and never finish it: a phone that lost its
// signal, or someone who means harm. The server must not wait for them for
// ever, and above all not while it stops, when everyone else waits too.
func TestRequestsThatNeverArrive(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the server as a process")
	}
	_, db := storetest.NewWithControl(t)
	addr := freeAddr(t)
	p := startServer(t, db.URL(), addr)
	begin := func(request string) net.Conn {
		t.Helper()
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if _, err := io.WriteString(c, request); err != nil {
			t.Fatal(err)
		}
		return c
	}
	const headers = " HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 500\r\n\r\n"
	requests := map[string]string{
		"a sign-up that breaks off":          "POST /api/auth/signup" + headers + `{"email":`,
		"a body the server doesn't look at":  "POST /api/tables/calm-newt-1/start" + headers,
		"a body nobody asked for":            "GET /" + headers,
		"a request that is all chunks":       "POST /api/tables HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\n\r\n1\r\n{\r\n",
		"a header that breaks off (as ever)": "GET /api/games HTTP/1.1\r\nHost:",
	}
	var all sync.WaitGroup
	for what, request := range requests {
		c := begin(request)
		all.Go(func() {
			c.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.Copy(io.Discard, c); errors.Is(err, os.ErrDeadlineExceeded) {
				t.Errorf("%s: still connected", what)
			}
		})
	}
	all.Wait()

	// One that arrives slowly, but does arrive, is answered.
	slow := begin("POST /api/tables HTTP/1.1\r\nHost: x\r\nContent-Length: 41\r\n\r\n" + `{"game":"four-in-a-row",`)
	time.Sleep(300 * time.Millisecond)
	io.WriteString(slow, `"name":"Mia"  }`+"  ")
	if res, err := http.ReadResponse(bufio.NewReader(slow), nil); err != nil || res.StatusCode != http.StatusCreated {
		t.Errorf("a slow request got %+v, %v", res, err)
	}

	for _, request := range requests {
		begin(request)
	}
	time.Sleep(100 * time.Millisecond) // the server has begun to read them
	start := time.Now()
	p.stop()
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the server took %v to stop", took)
	}
}
