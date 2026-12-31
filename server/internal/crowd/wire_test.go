package crowd

import (
	"io"
	"net"
	"testing"
	"time"
)

// echo listens and sends back whatever it hears.
func echo(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				io.Copy(c, c)
			}()
		}
	}()
	return l.Addr().String()
}

// TestWire checks that a wire passes everything on until it is told to go
// wrong, goes wrong as told, and is as good as new once mended.
func TestWire(t *testing.T) {
	w, err := newWire("tcp", echo(t))
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()

	dial := func() net.Conn {
		t.Helper()
		c, err := net.Dial("tcp", w.addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(10 * time.Second))
		return c
	}
	say := func(c net.Conn) (time.Duration, error) {
		start := time.Now()
		if _, err := io.WriteString(c, "hello"); err != nil {
			return 0, err
		}
		_, err := io.ReadFull(c, make([]byte, 5))
		return time.Since(start), err
	}

	c := dial()
	if took, err := say(c); err != nil || took > 100*time.Millisecond {
		t.Fatalf("a good wire: %v, %v", took, err)
	}
	w.slow(100 * time.Millisecond)
	if took, err := say(c); err != nil || took < 200*time.Millisecond {
		t.Errorf("a slow wire took %v there and back, %v", took, err)
	}
	w.cut()
	if _, err := say(c); err == nil {
		t.Error("a cut wire still carries what was said")
	}
	if _, err := say(dial()); err == nil {
		t.Error("a cut wire takes new connections")
	}
	w.mend()
	if took, err := say(dial()); err != nil || took > 100*time.Millisecond {
		t.Errorf("a mended wire: %v, %v", took, err)
	}
}

func TestSpell(t *testing.T) {
	var s spell
	start := time.Now()
	if s.since(start.Add(-time.Hour)) || s.going() {
		t.Error("it hasn't begun")
	}
	s.end() // of nothing
	if s.since(start) {
		t.Error("what never began has ended")
	}
	s.begin()
	if !s.going() || !s.since(time.Now()) {
		t.Error("it is going on")
	}
	s.end()
	if s.going() || !s.since(start) || s.since(time.Now()) {
		t.Error("it is over, but has been going on since the start")
	}
}
