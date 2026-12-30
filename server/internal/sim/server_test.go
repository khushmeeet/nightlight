package sim

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// server is one run of the server: the real table registry behind the real
// WebSocket code, on a network that is only in memory. It can be stopped as
// a deploy does it, or killed at any moment.
type server struct {
	reg  *table.Registry
	http *http.Server
	net  *network

	mu     sync.Mutex
	dead   bool
	errors []string // what the server logged as errors while it lived
}

// newServer starts a server on the world's database.
func (w *world) newServer() *server {
	s := &server{net: &network{incoming: make(chan net.Conn), closed: make(chan struct{})}}
	s.reg = table.NewRegistry(w.games, auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), table.Options{
		Store: dbConn{w.db, s},
		Log:   slog.New(logWatcher{s}),
		Audit: w.audit,
		Seed:  w.tableSeed,
	})
	s.http = &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(rw, r, nil)
		if err != nil {
			return
		}
		slug := strings.TrimPrefix(r.URL.Path, "/")
		s.reg.Serve(context.Background(), ws, slug, func(ctx context.Context, token string) (table.Player, error) {
			return w.authenticate(ctx, s, slug, token)
		})
	})}
	go s.http.Serve(s.net)
	return s
}

// authenticate does what the API does for a live connection: a guest's
// token names one table, and a member must hold a seat there, which the
// table knows if it is running and the database if not.
func (w *world) authenticate(ctx context.Context, s *server, slug, token string) (table.Player, error) {
	if at, id, ok := strings.Cut(token, "."); ok {
		if at != slug {
			return table.Player{}, table.ErrUnauthorized
		}
		return table.Player{GuestID: id, Name: id}, nil
	}
	id, err := strconv.ParseInt(token, 10, 64)
	if err != nil {
		return table.Player{}, table.ErrUnauthorized
	}
	if s.reg.Seated(ctx, slug, member(id)) {
		return member(id), nil
	}
	slugs, err := dbConn{w.db, s}.UserTables(ctx, id)
	if err != nil {
		return table.Player{}, err
	}
	if !slices.Contains(slugs, slug) {
		return table.Player{}, table.ErrNotFound
	}
	return member(id), nil
}

func member(id int64) table.Player {
	return table.Player{UserID: id, Name: fmt.Sprintf("m%d", id), Handle: fmt.Sprintf("m%d", id)}
}

func (s *server) isDead() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dead
}

// die kills the server where it stands, as SIGKILL would: nothing it does
// from now on reaches the database or the network.
func (s *server) die() {
	s.mu.Lock()
	s.dead = true
	s.mu.Unlock()
	s.net.cut()
}

// bury ends the goroutines a dead server leaves behind, which a real one
// would take with it.
func (s *server) bury() error {
	s.die()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := s.reg.Shutdown(ctx)
	s.http.Close()
	return err
}

// stop shuts the server down as a deploy does.
func (s *server) stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	err := s.reg.Shutdown(ctx)
	if took := time.Since(start); err == nil && took > 15*time.Second {
		err = fmt.Errorf("it took %v", took)
	}
	s.die()
	s.http.Close()
	return err
}

// takeErrors returns what was logged as an error since it was last asked.
func (s *server) takeErrors() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.errors
	s.errors = nil
	return out
}

// logWatcher keeps the errors a server logs.
type logWatcher struct{ s *server }

func (logWatcher) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelError }
func (h logWatcher) WithAttrs([]slog.Attr) slog.Handler         { return h }
func (h logWatcher) WithGroup(string) slog.Handler              { return h }
func (h logWatcher) Handle(_ context.Context, r slog.Record) error {
	line := r.Message
	r.Attrs(func(a slog.Attr) bool {
		line += fmt.Sprintf(" %s=%.1500v", a.Key, a.Value)
		return true
	})
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	if !h.s.dead {
		h.s.errors = append(h.s.errors, line)
	}
	return nil
}

// network is a listener whose connections are pipes in memory, so that
// time in a simulation can stand still while messages are on their way.
type network struct {
	incoming chan net.Conn
	closed   chan struct{}
	once     sync.Once

	mu    sync.Mutex
	conns []net.Conn
	down  bool
}

func (n *network) Accept() (net.Conn, error) {
	select {
	case c := <-n.incoming:
		return c, nil
	case <-n.closed:
		return nil, net.ErrClosed
	}
}

func (n *network) Close() error {
	n.once.Do(func() { close(n.closed) })
	return nil
}

func (n *network) Addr() net.Addr { return &net.TCPAddr{} }

var errRefused = errors.New("connection refused")

func (n *network) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	client, srv := net.Pipe()
	n.mu.Lock()
	if n.down {
		n.mu.Unlock()
		return nil, errRefused
	}
	n.conns = append(n.conns, srv)
	n.mu.Unlock()
	select {
	case n.incoming <- serverEnd{srv, n}:
		return client, nil
	case <-n.closed:
		return nil, errRefused
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// serverEnd is the server's end of a connection. It sends nothing once the
// network is cut: closing the connections takes a moment, and a server that
// is dead must not tell some players that it has lost the others.
type serverEnd struct {
	net.Conn
	n *network
}

func (c serverEnd) Write(b []byte) (int, error) {
	select {
	case <-c.n.closed:
		return 0, net.ErrClosed
	default:
		return c.Conn.Write(b)
	}
}

// cut drops every connection at once and refuses new ones.
func (n *network) cut() {
	n.mu.Lock()
	n.down = true
	conns := n.conns
	n.conns = nil
	n.mu.Unlock()
	n.Close()
	for _, c := range conns {
		c.Close()
	}
}
