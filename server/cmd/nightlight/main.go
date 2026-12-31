// Command nightlight runs the Nightlight server: the JSON API, live game
// tables and, optionally, the built web app.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/api"
	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/config"
	"github.com/khushmeeet/nightlight/server/internal/game/catalogue"
	"github.com/khushmeeet/nightlight/server/internal/game/chess"
	"github.com/khushmeeet/nightlight/server/internal/mail"
	"github.com/khushmeeet/nightlight/server/internal/presence"
	"github.com/khushmeeet/nightlight/server/internal/stockfish"
	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// requestTimeout is how long a request may take to arrive, its body
// included. A variable so that tests needn't wait as long.
var requestTimeout = 10 * time.Second

// stockfishProcesses is how many chess bot searches can run at once.
const stockfishProcesses = 2

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "nightlight:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.Dev)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}

	var sender mail.Sender = mail.Log{Logger: log}
	if cfg.Mail.Host != "" {
		sender = mail.SMTP{
			Host:     cfg.Mail.Host,
			Port:     cfg.Mail.Port,
			Username: cfg.Mail.Username,
			Password: cfg.Mail.Password,
			From:     cfg.Mail.From,
		}
	}

	var chessBot chess.Advisor
	if path, err := exec.LookPath(cfg.Stockfish); err != nil {
		log.Warn("no Stockfish; the chess bot plays a short search of its own", "err", err)
	} else {
		pool := stockfish.New(path, stockfishProcesses, log)
		defer pool.Close() // after the tables have stopped
		chessBot = pool
	}
	games := catalogue.Games(chessBot)
	signer := auth.NewSigner(cfg.Secret)
	hub := presence.NewHub(st, log)
	tables := table.NewRegistry(games, signer, table.Options{Store: st, Presence: hub, Log: log})

	apiServer := api.New(cfg, api.Deps{
		Store:    st,
		Mail:     sender,
		Games:    games,
		Tables:   tables,
		Presence: hub,
		Signer:   signer,
		Log:      log,
	})
	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer.Handler())
	if cfg.WebDir != "" {
		mux.Handle("/", webApp(cfg.WebDir, cfg.BaseURL))
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           limitBodies(mux),
		ReadHeaderTimeout: requestTimeout,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	go sweepExpired(ctx, st, log)

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", cfg.Addr, "dev", cfg.Dev)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	stop() // a second Ctrl-C now kills the process outright

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// Close tables and event streams first: Shutdown does not wait for
	// hijacked connections, and would wait for streams forever.
	if err := tables.Shutdown(shutdownCtx); err != nil {
		log.Warn("tables did not all stop", "err", err)
	}
	hub.Close() // ends event streams, which would hold up Shutdown
	err = srv.Shutdown(shutdownCtx)
	apiServer.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// limitBodies gives up on a request whose body doesn't arrive in time. One
// that never did would hold its connection for ever, and hold up the server
// when it stops, with every table already closed.
//
// http.Server's ReadTimeout would do that too, but it also ends requests
// that go on for longer after they have arrived, such as event streams.
func limitBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			rc := http.NewResponseController(w)
			rc.SetReadDeadline(time.Now().Add(requestTimeout))
			r.Body = &timedBody{r.Body, rc}
		}
		next.ServeHTTP(w, r)
	})
}

// timedBody is a request's body that is being timed until its end.
type timedBody struct {
	io.ReadCloser
	rc *http.ResponseController
}

func (b *timedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.rc.SetReadDeadline(time.Time{}) // it's all here; the answer may take longer
	}
	return n, err
}

func newLogger(dev bool) *slog.Logger {
	if dev {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, nil))
}

// sweepExpired deletes expired sessions and reset links once an hour.
func sweepExpired(ctx context.Context, st *store.Store, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := st.DeleteExpired(ctx); err != nil && ctx.Err() == nil {
			log.Warn("sweep expired rows", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// webApp serves the built single-page app from dir. Paths that are not
// files get index.html, so the app's own router handles them, with the
// link preview for the path written into its head (see previewFor); base
// is the app's public address, for the preview's links.
//
// Files under _app/immutable have a hash in their names and never change,
// so browsers keep them for a year. Everything else, index.html above all,
// is checked again on every load, so a deploy reaches browsers at once. A
// missing _app file is a 404 rather than index.html: a tab still running
// the previous build gets a failed load, not HTML in place of a script.
func webApp(dir string, base *url.URL) http.Handler {
	root := os.DirFS(dir)
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "."
		}
		_, err := fs.Stat(root, name)
		switch {
		case name == ".":
			serveApp(w, r, root, base)
		case err == nil && strings.HasPrefix(name, "_app/immutable/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
		case err == nil:
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		case name == "_app" || strings.HasPrefix(name, "_app/"):
			http.NotFound(w, r)
		default:
			serveApp(w, r, root, base)
		}
	})
}

// serveApp serves index.html with the link preview for the request's path.
func serveApp(w http.ResponseWriter, r *http.Request, root fs.FS, base *url.URL) {
	page, err := fs.ReadFile(root, "index.html")
	if err != nil {
		http.Error(w, "the web app is missing", http.StatusInternalServerError)
		return
	}
	page = withPreview(page, previewFor(base, path.Clean(r.URL.Path)))
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(page))
}
