package crowd

import (
	"io"
	"net"
	"sync"
	"time"
)

// wire is a stretch of network that can go wrong: connections made to it
// are passed on to another address, as slowly as it is told to, or not at
// all while it is cut. One lies between the server and its database, and
// one between the server and players with a bad connection.
type wire struct {
	network, to string // where connections are passed on to
	l           net.Listener

	mu    sync.Mutex
	delay time.Duration
	down  bool
	conns map[net.Conn]bool
}

// newWire returns a wire to the address to.
func newWire(network, to string) (*wire, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	w := &wire{network: network, to: to, l: l, conns: map[net.Conn]bool{}}
	go w.serve()
	return w, nil
}

func (w *wire) addr() string { return w.l.Addr().String() }

func (w *wire) serve() {
	for {
		near, err := w.l.Accept()
		if err != nil {
			return
		}
		go w.connect(near)
	}
}

func (w *wire) connect(near net.Conn) {
	defer near.Close()
	if !w.add(near) {
		return
	}
	defer w.remove(near)
	far, err := net.DialTimeout(w.network, w.to, 5*time.Second)
	if err != nil {
		return
	}
	defer far.Close()
	if !w.add(far) {
		return
	}
	defer w.remove(far)

	// One end closing closes the other, once what it sent has arrived.
	done := make(chan struct{}, 2)
	go func() { w.carry(far, near); done <- struct{}{} }()
	go func() { w.carry(near, far); done <- struct{}{} }()
	<-done
}

// add notes an open connection, unless the wire is cut.
func (w *wire) add(c net.Conn) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.down {
		return false
	}
	w.conns[c] = true
	return true
}

func (w *wire) remove(c net.Conn) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.conns, c)
}

// carry copies what from sends to to, each piece as late as the wire is
// slow, however many are on their way.
func (w *wire) carry(to io.Writer, from io.Reader) {
	type piece struct {
		data []byte
		due  time.Time
	}
	pieces := make(chan piece, 256)
	go func() {
		defer close(pieces)
		for {
			buf := make([]byte, 16<<10)
			n, err := from.Read(buf)
			if n > 0 {
				w.mu.Lock()
				due := time.Now().Add(w.delay)
				w.mu.Unlock()
				pieces <- piece{buf[:n], due}
			}
			if err != nil {
				return
			}
		}
	}()
	broken := false
	for p := range pieces {
		if broken {
			continue // let the reader finish
		}
		time.Sleep(time.Until(p.due))
		_, err := to.Write(p.data)
		broken = err != nil
	}
}

// slow makes everything take this much longer in each direction.
func (w *wire) slow(delay time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.delay = delay
}

// cut ends every connection and refuses new ones until mend.
func (w *wire) cut() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.down = true
	for c := range w.conns {
		c.Close()
	}
}

// mend ends any trouble.
func (w *wire) mend() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.down, w.delay = false, 0
}

func (w *wire) close() {
	w.l.Close()
	w.cut()
}
