package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// eventPing keeps idle event streams open through proxies.
const eventPing = 25 * time.Second

// events streams a member's events (server-sent events) while the app is
// open, and keeps them shown as online. Each event is a JSON object such
// as {"type":"invites"} that prompts the app to refetch; a stream that
// reconnects should refetch everything, as events may have been missed.
func (s *Server) events(w http.ResponseWriter, r *http.Request, me *viewer) error {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx: don't buffer the stream
	w.WriteHeader(http.StatusOK)

	stream := s.presence.Subscribe(me.user.ID)
	defer stream.Close()

	// The first comment tells the client the stream is up.
	fmt.Fprint(w, "retry: 3000\n: connected\n\n")
	if rc.Flush() != nil {
		return nil
	}
	ping := time.NewTicker(eventPing)
	defer ping.Stop()
	for {
		select {
		case ev, ok := <-stream.C:
			if !ok {
				return nil // shutting down
			}
			data, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", data)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		case <-r.Context().Done():
			return nil
		}
		if rc.Flush() != nil {
			return nil
		}
	}
}
