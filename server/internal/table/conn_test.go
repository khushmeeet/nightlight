package table

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// TestTableGoesAsSomeoneConnects has a table go after a connection has
// found it and before it is let in. The app stops reconnecting for good
// when it is refused, so that must only happen to a table that is gone,
// and it must hear so in the words it knows.
func TestTableGoesAsSomeoneConnects(t *testing.T) {
	for _, c := range []struct {
		name string
		pace Pace
		ends func(*Table, *memStore)
		msg  string // the last message sent, and its reason
		why  string
		code websocket.StatusCode
	}{
		{"closed", PaceLive, func(tb *Table, _ *memStore) { tb.close("cancelled") }, "closed", "not_found", websocket.StatusNormalClosure},
		{"asleep", PaceSlow, func(tb *Table, _ *memStore) { tb.sleep() }, "welcome", "", 0},
		{"asleep, and the database away", PaceSlow, func(tb *Table, st *memStore) {
			tb.sleep()
			st.mu.Lock()
			st.blind = true
			st.mu.Unlock()
		}, "", "", websocket.StatusInternalError},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := newMemStore()
			r := newStoredRegistry(t, st)
			tb, err := r.Create(t.Context(), cat, "four-in-a-row", Setup{Pace: c.pace}, -1)
			if err != nil {
				t.Fatal(err)
			}
			busy, begin := make(chan struct{}), make(chan struct{})
			tb.post(func() {
				close(busy)
				<-begin
				c.ends(tb, st)
			})
			<-busy
			ws, ctx := dial(t, r, tb.Slug(), func(context.Context, string) (Player, error) { return cat, nil })
			if err := ws.Write(ctx, websocket.MessageText, []byte(`{"type":"hello"}`)); err != nil {
				t.Fatal(err)
			}
			for len(tb.inbox) == 0 {
				time.Sleep(time.Millisecond) // until it waits at the table
			}
			close(begin)

			var last msg
			for {
				_, data, err := ws.Read(ctx)
				if err != nil {
					if code := websocket.CloseStatus(err); code != c.code {
						t.Errorf("ended with %v (%v), want %v", code, err, c.code)
					}
					break
				}
				last = msg{}
				if err := json.Unmarshal(data, &last); err != nil {
					t.Fatal(err)
				}
				if last.Type == "welcome" {
					break
				}
			}
			if last.Type != c.msg || last.Reason != c.why {
				t.Errorf("told %q %q, want %q %q", last.Type, last.Reason, c.msg, c.why)
			}
		})
	}
}

// TestConnectingAsTheServerStops checks that nobody is looked up then: the
// database may be closed already, and they will be back.
func TestConnectingAsTheServerStops(t *testing.T) {
	r := newStoredRegistry(t, newMemStore())
	r.Shutdown(t.Context())
	ws, ctx := dial(t, r, "calm-newt-1", func(context.Context, string) (Player, error) {
		t.Error("the player was looked up")
		return cat, nil
	})
	if err := ws.Write(ctx, websocket.MessageText, []byte(`{"type":"hello"}`)); err != nil {
		t.Fatal(err)
	}
	if _, data, err := ws.Read(ctx); websocket.CloseStatus(err) != websocket.StatusServiceRestart {
		t.Errorf("got %s, %v", data, err)
	}
}

// dial connects to the table with the given slug over a real connection.
func dial(t *testing.T, r *Registry, slug string, authenticate Authenticator) (*websocket.Conn, context.Context) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ws, err := websocket.Accept(w, req, nil)
		if err != nil {
			t.Error(err)
			return
		}
		r.Serve(req.Context(), ws, slug, authenticate)
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	ws, _, err := websocket.Dial(ctx, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.CloseNow() })
	return ws, ctx
}
