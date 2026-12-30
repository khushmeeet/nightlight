package table

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/coder/websocket"
)

// Connection limits.
const (
	helloTimeout = 10 * time.Second
	// readTimeout drops a connection that has been silent this long;
	// clients ping about every 25 seconds.
	readTimeout  = 60 * time.Second
	writeTimeout = 10 * time.Second
	// outQueue is how many messages may wait for a slow client before it
	// is dropped. It can never slow the table down.
	outQueue        = 64
	maxMessageBytes = 4 << 10
	// maxPerSecond caps the messages a client may send; well past it, the
	// connection is closed.
	maxPerSecond = 10
)

// Authenticator turns the token in a hello message into the player it
// belongs to. It says ErrUnauthorized for a token that belongs to no one,
// and ErrNotFound for a player with no place at the table. Any other
// error is taken to be passing, such as the database being unreachable,
// and the client is told to try again.
type Authenticator func(ctx context.Context, token string) (Player, error)

// ErrUnauthorized is what an Authenticator says of a token that is
// unknown, expired or for another table.
var ErrUnauthorized = errors.New("table: unauthorized")

// client is one WebSocket connection to a table. Once attached, its
// fields other than ws and out belong to the table goroutine.
type client struct {
	player Player
	seat   int
	ws     *websocket.Conn
	out    chan []byte
	closed bool
	reason string
}

// send queues msg for the writer. A client whose queue is full is too
// slow and is dropped; it will reconnect and get the full state.
func (c *client) send(msg any) {
	if c.closed {
		return
	}
	b, err := json.Marshal(msg)
	if err != nil {
		panic("table: unencodable message: " + err.Error())
	}
	select {
	case c.out <- b:
	default:
		c.close("too slow")
	}
}

// closeGone tells a connection its table doesn't exist and ends it.
func closeGone(ctx context.Context, ws *websocket.Conn) {
	writeNow(ctx, ws, closedMsg{Type: "closed", Reason: "not_found"})
	ws.Close(websocket.StatusNormalClosure, "no such table")
}

// close stops the writer once it has flushed what is queued.
func (c *client) close(reason string) {
	if !c.closed {
		c.closed, c.reason = true, reason
		close(c.out)
	}
}

// Serve runs one WebSocket connection to the table with the given slug
// until it ends. The first message must be hello with a token, which
// authenticate checks.
func (r *Registry) Serve(ctx context.Context, ws *websocket.Conn, slug string, authenticate Authenticator) {
	defer ws.CloseNow()
	ws.SetReadLimit(maxMessageBytes)

	hello, ok := readHello(ctx, ws)
	if !ok {
		writeNow(ctx, ws, newError("", "The first message must be hello."))
		ws.Close(websocket.StatusPolicyViolation, "hello expected")
		return
	}
	if r.isClosing() {
		// There may be no database left to look anything up in.
		ws.Close(websocket.StatusServiceRestart, "restarting") // the client tries again
		return
	}
	// The player is checked before the table is looked up, so a
	// connection can't find tables or wake sleeping ones. An authenticator
	// that knows the player has no place here says ErrNotFound. A table
	// that has gone is reported as closed, so a client with a stale link
	// stops reconnecting.
	player, err := authenticate(ctx, hello.Token)
	if errors.Is(err, ErrNotFound) {
		closeGone(ctx, ws)
		return
	}
	if errors.Is(err, ErrUnauthorized) {
		writeNow(ctx, ws, newError(hello.Ref, "Your session has ended. Sign in or join the table again."))
		ws.Close(websocket.StatusPolicyViolation, "unauthorized")
		return
	}
	if err != nil {
		// Not the player's fault, so they must not be told their session
		// has ended: a client told that stops reconnecting for good.
		r.log.Error("check player", "table", slug, "err", err)
		ws.Close(websocket.StatusTryAgainLater, "try again")
		return
	}
	c := &client{player: player, seat: -1, ws: ws, out: make(chan []byte, outQueue)}
	t, err := r.admit(ctx, slug, c, hello.Ref)
	switch {
	case err == nil:
	case errors.Is(err, ErrClosing):
		ws.Close(websocket.StatusServiceRestart, "restarting")
		return
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrNotSeated):
		// Without a seat: a guest who was removed while away, whose pass
		// is still good.
		closeGone(ctx, ws)
		return
	default:
		// Whatever this is, it may pass, so the client must not be told
		// that it is refused.
		r.log.Error("connect to table", "table", slug, "err", err)
		ws.Close(websocket.StatusInternalError, "try again")
		return
	}

	readerDone := make(chan struct{})
	r.startWriter(c, readerDone)
	c.readLoop(ctx, t)
	close(readerDone)
	t.post(func() { t.detach(c) })
}

// admit finds the table with the given slug and connects c to it.
func (r *Registry) admit(ctx context.Context, slug string, c *client, ref string) (t *Table, err error) {
	// A table that went to sleep just as it was found is woken at the
	// second try.
	for range 2 {
		if t, err = r.Get(ctx, slug); err != nil {
			return nil, err
		}
		if err = t.call(ctx, func() error { return t.attach(c, ref) }); !errors.Is(err, ErrNotFound) {
			break
		}
	}
	return t, err
}

// readHello waits for the hello that must open every connection.
func readHello(ctx context.Context, ws *websocket.Conn) (inMsg, bool) {
	ctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()
	var m inMsg
	_, data, err := ws.Read(ctx)
	if err != nil || json.Unmarshal(data, &m) != nil || m.Type != msgHello {
		return m, false
	}
	return m, true
}

// readLoop turns incoming messages into table events until the connection
// fails, falls silent or misbehaves.
func (c *client) readLoop(ctx context.Context, t *Table) {
	var (
		window time.Time
		count  int
	)
	for {
		rctx, cancel := context.WithTimeout(ctx, readTimeout)
		_, data, err := c.ws.Read(rctx)
		cancel()
		if err != nil {
			return
		}

		if now := time.Now(); now.Sub(window) >= time.Second {
			window, count = now, 0
		}
		if count++; count > maxPerSecond {
			if count > 5*maxPerSecond {
				return
			}
			t.post(func() { c.send(newError("", "Too many messages; slow down.")) })
			continue
		}

		var m inMsg
		if err := json.Unmarshal(data, &m); err != nil {
			t.post(func() { c.send(newError("", "That message is not valid JSON.")) })
			continue
		}
		if !t.post(func() { t.handle(c, m) }) {
			return
		}
	}
}

// writeLoop sends queued messages until the table closes the queue or the
// reader stops. A closed queue ends the connection cleanly.
// sent is called once nothing more will be sent, before the close
// handshake, which waits on the other side.
func (c *client) writeLoop(readerDone <-chan struct{}, sent func()) {
	defer sent()
	for {
		select {
		case b, ok := <-c.out:
			if !ok {
				// The table closed the queue, which happened after it set
				// the reason.
				sent()
				c.ws.Close(websocket.StatusNormalClosure, c.reason)
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err := c.ws.Write(ctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				c.ws.CloseNow()
				return
			}
		case <-readerDone:
			return
		}
	}
}

// writeNow writes a message straight to a connection that has no writer
// goroutine yet.
func writeNow(ctx context.Context, ws *websocket.Conn, msg any) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	ws.Write(ctx, websocket.MessageText, b)
}
