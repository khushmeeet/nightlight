package sim

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/khushmeeet/nightlight/server/internal/judge"
)

// link is one connection a player has open to a table.
type link struct {
	name string // for the log and the judge, never used again
	slug string
	ws   *websocket.Conn

	mu    sync.Mutex
	inbox [][]byte
	ended bool
	why   websocket.StatusCode
	// lastAt is when the connection was last any good: when it ended, or
	// when the player's app stopped reading.
	lastAt time.Time
	// deaf holds the reader up while it isn't nil: the player's app has
	// stopped reading.
	deaf chan struct{}
}

// dial opens a WebSocket to the table with the given slug.
func (s *server) dial(name, slug string) (*link, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{DialContext: s.net.dial, DisableKeepAlives: true}}
	ws, _, err := websocket.Dial(ctx, "ws://nightlight/"+slug, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(1 << 20)
	l := &link{name: name, slug: slug, ws: ws}
	go l.read()
	return l, nil
}

func (l *link) read() {
	for {
		_, data, err := l.ws.Read(context.Background())
		l.mu.Lock()
		if err != nil {
			l.ended, l.why = true, websocket.CloseStatus(err)
			if l.lastAt.IsZero() {
				l.lastAt = time.Now()
			}
			l.mu.Unlock()
			l.ws.CloseNow()
			return
		}
		l.inbox = append(l.inbox, data)
		deaf := l.deaf
		l.mu.Unlock()
		if deaf != nil {
			<-deaf
		}
	}
}

// take empties the inbox.
func (l *link) take() (msgs [][]byte, ended bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	msgs, l.inbox = l.inbox, nil
	return msgs, l.ended
}

// plug stops the player's app reading; unplug lets it read again.
func (l *link) plug() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.deaf == nil {
		l.deaf, l.lastAt = make(chan struct{}), time.Now()
	}
}

func (l *link) unplug() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.deaf != nil {
		close(l.deaf)
		l.deaf = nil
	}
}

// write sends raw bytes. A failure needs no handling: the reader sees the
// connection end.
func (l *link) write(data []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l.ws.Write(ctx, websocket.MessageText, data)
}

func (l *link) send(r judge.Request) {
	data, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	l.write(data)
}

// drop cuts the connection without a word, as losing signal does.
func (l *link) drop() {
	l.unplug()
	l.ws.CloseNow()
}
