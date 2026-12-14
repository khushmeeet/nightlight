package presence

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// directory has fixed friends and records last-seen touches.
type directory struct {
	friends map[int64][]int64

	mu      sync.Mutex
	touched []int64
}

func (d *directory) FriendIDs(_ context.Context, id int64) ([]int64, error) {
	return d.friends[id], nil
}

func (d *directory) TouchLastSeen(_ context.Context, id int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.touched = append(d.touched, id)
	return nil
}

// drain returns the events waiting on s.
func drain(s *Stream) []string {
	var out []string
	for {
		select {
		case ev := <-s.C:
			out = append(out, ev.Type)
		default:
			return out
		}
	}
}

func TestStatus(t *testing.T) {
	h := NewHub(nil, slog.New(slog.DiscardHandler))
	if h.Status(1, 2).Online {
		t.Fatal("nobody is online yet")
	}
	h.Connected(1, "rosy-wren-51", "chess")
	h.Connected(1, "amber-fox-12", "hearts")
	if st := h.Status(1, 2); !st.Online || st.Game != "hearts" || st.Slug != "" {
		t.Fatalf("status %+v", st)
	}
	h.Connected(2, "rosy-wren-51", "chess")
	if st := h.Status(1, 2); st.Game != "chess" || st.Slug != "rosy-wren-51" {
		t.Fatalf("the table shared with the viewer comes first: %+v", st)
	}
	h.Disconnected(1, "rosy-wren-51")
	h.Disconnected(1, "amber-fox-12")
	if h.Status(1, 2).Online {
		t.Fatal("should be offline")
	}
}

func TestEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := &directory{friends: map[int64][]int64{1: {2}, 2: {1}}}
		h := NewHub(dir, slog.New(slog.DiscardHandler))
		bob := h.Subscribe(2)

		h.Notify(2, InvitesChanged)
		h.Notify(3, InvitesChanged) // nobody listening: dropped
		for range streamBuffer + 5 {
			h.Notify(2, RequestsChanged) // a full stream drops, never blocks
		}
		if evs := drain(bob); len(evs) != streamBuffer || evs[0] != "invites" {
			t.Fatalf("events %v", evs)
		}

		// Ann's friend bob hears when Ann comes online, starts and stops
		// playing, and leaves; not when Ann opens a second table.
		ann := h.Subscribe(1)
		h.Connected(1, "rosy-wren-51", "chess")
		synctest.Wait()
		h.Connected(1, "amber-fox-12", "hearts")
		h.Disconnected(1, "rosy-wren-51")
		synctest.Wait()
		if evs := drain(bob); len(evs) != 2 {
			t.Fatalf("bob heard %v", evs)
		}
		h.Disconnected(1, "amber-fox-12")
		ann.Close()
		synctest.Wait()
		if evs := drain(bob); len(evs) != 2 {
			t.Fatalf("bob heard %v", evs)
		}
		if !slices.Equal(dir.touched, []int64{1}) {
			t.Fatalf("last seen touched for %v", dir.touched)
		}

		h.Close()
		if _, ok := <-bob.C; ok {
			t.Fatal("streams close with the hub")
		}
		if _, ok := <-h.Subscribe(2).C; ok {
			t.Fatal("a closed hub gives closed streams")
		}
	})
}

// slowDirectory never answers; it reports how long the hub waited.
type slowDirectory struct {
	waited chan time.Duration
}

func (d *slowDirectory) FriendIDs(ctx context.Context, _ int64) ([]int64, error) {
	start := time.Now()
	<-ctx.Done()
	d.waited <- time.Since(start)
	return nil, ctx.Err()
}

func (d *slowDirectory) TouchLastSeen(context.Context, int64) error { return nil }

func TestSlowDatabaseIsGivenUpOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &slowDirectory{waited: make(chan time.Duration, 1)}
		h := NewHub(d, slog.New(slog.DiscardHandler))
		h.Connected(1, "rosy-wren-51", "chess")
		if got := <-d.waited; got != dirTimeout || dirTimeout != 5*time.Second {
			t.Fatalf("waited %v for the database", got)
		}
		h.Close()
	})
}
