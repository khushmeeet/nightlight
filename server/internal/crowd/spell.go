package crowd

import (
	"sync"
	"time"
)

// spell remembers when something was going on, such as the server being
// down, so that what went wrong meanwhile can be put down to it.
type spell struct {
	mu   sync.Mutex
	on   bool
	last time.Time // when it last ended
}

func (s *spell) begin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.on = true
}

func (s *spell) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on {
		s.on, s.last = false, time.Now()
	}
}

// going reports whether it is going on.
func (s *spell) going() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.on
}

// over is when it last ended: now, if it is going on.
func (s *spell) over() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on {
		return time.Now()
	}
	return s.last
}

// since reports whether it has been going on at any time since at.
func (s *spell) since(at time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.on || s.last.After(at)
}
