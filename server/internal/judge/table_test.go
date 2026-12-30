package judge

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

// court is a table of two under judgement, for tests to send messages to.
type court struct {
	t        *testing.T
	judge    *Table
	problems []string
}

func newCourt(t *testing.T) *court {
	c := &court{t: t}
	c.judge = NewTable(func(p string) { c.problems = append(c.problems, p) })
	return c
}

type obj = map[string]any

// with returns o with some fields changed.
func with(o obj, changes obj) obj {
	o = maps.Clone(o)
	maps.Copy(o, changes)
	return o
}

func (c *court) hears(conn string, msgs ...obj) {
	c.t.Helper()
	for _, m := range msgs {
		data, err := json.Marshal(m)
		if err != nil {
			c.t.Fatal(err)
		}
		c.judge.Received(conn, data)
	}
}

// expect checks that exactly one problem was found, and says so.
func (c *court) expect(want string) {
	c.t.Helper()
	if want == "" {
		if len(c.problems) > 0 {
			c.t.Fatalf("problems where there are none: %q", c.problems)
		}
		return
	}
	for _, p := range c.problems {
		if strings.Contains(p, want) {
			return
		}
	}
	c.t.Errorf("want a problem with %q, got %q", want, c.problems)
}

func seatsOf(changes ...obj) []obj {
	seats := []obj{{"seat": 0, "kind": "member", "name": "Cat", "host": true}, {"seat": 1, "kind": "member", "name": "Dan"}}
	for i, ch := range changes {
		maps.Copy(seats[i], ch)
	}
	return seats
}

func welcome(seat int, v int64, ref string) obj {
	return obj{"type": "welcome", "ref": ref, "v": v, "seat": seat, "phase": "playing"}
}

// playing is the state seat sees at version v, with seat 0 to move.
func playing(seat int, v int64) obj {
	m := obj{"type": "state", "v": v, "phase": "playing", "seat": seat, "seats": seatsOf(), "view": obj{"n": v}, "toMove": []int{0}, "legal": []string{}}
	if seat == 0 {
		m["legal"] = []string{"a", "b"}
	}
	return m
}

// moved is the state after seat 0 played a, making version v.
func moved(seat int, v int64) obj {
	m := with(playing(1-seat, v), obj{"seat": seat, "toMove": []int{1}, "lastMove": obj{"seat": 0, "move": "a", "v": v}})
	return m
}

func finished(seat int, v int64, winners []int) obj {
	return with(playing(seat, v), obj{"phase": "finished", "toMove": []int{}, "legal": []string{}, "result": obj{"winners": winners, "reason": "resigned"}})
}

func over(v int64, winners []int) obj {
	return obj{"type": "game-over", "v": v, "result": obj{"winners": winners, "reason": "resigned"}}
}

// sit connects both players at version 4.
func (c *court) sit() {
	for seat, name := range []string{"cat", "dan"} {
		c.judge.Sent(name, Request{Type: "hello", Ref: name})
		c.hears(name, welcome(seat, 4, name), playing(seat, 4))
	}
}

func (c *court) move(ref, move string) {
	c.judge.Sent("cat", Request{Type: "move", Ref: ref, V: 4, Move: move, MoveID: "id-" + ref})
}

func ack(ref string, v int64) obj { return obj{"type": "ack", "ref": ref, "v": v} }

// TestTableFindsEachFault has a table break each of its promises, and
// checks that the judge notices. The first few keep them all.
func TestTableFindsEachFault(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		run        func(c *court)
	}{
		{"a game played properly", "", func(c *court) {
			c.move("m1", "a")
			c.hears("cat", moved(0, 5), ack("m1", 5))
			c.hears("dan", moved(1, 5))
			last := obj{"lastMove": obj{"seat": 0, "move": "a", "v": 5}}
			c.hears("cat", obj{"type": "presence"}, obj{"type": "pong"}, with(finished(0, 6, []int{0}), last), over(6, []int{0}))
			c.hears("dan", with(finished(1, 6, []int{0}), last), over(6, []int{0}))
			c.judge.Settled()
		}},
		{"a refusal", "", func(c *court) {
			c.move("m1", "zzz")
			c.hears("cat", obj{"type": "reject", "ref": "m1", "v": 4, "reason": "illegal"})
			c.judge.Settled()
		}},
		{"a move sent again after a reconnect", "", func(c *court) {
			c.move("m1", "a")
			c.hears("dan", moved(1, 5))
			c.hears("cat", moved(0, 5), ack("m1", 5))
			c.judge.Ended("cat")
			c.judge.Sent("cat2", Request{Type: "hello", Ref: "h"})
			c.hears("cat2", welcome(0, 5, "h"), moved(0, 5))
			c.judge.Sent("cat2", Request{Type: "move", Ref: "m2", V: 4, Move: "a", MoveID: "id-m1"})
			c.hears("cat2", ack("m2", 5))
			c.judge.Settled()
		}},
		{"a crash that loses nothing", "", func(c *court) {
			c.move("m1", "a")
			c.hears("cat", moved(0, 5), ack("m1", 5))
			c.judge.Restarted(5, false)
			c.judge.Sent("cat2", Request{Type: "hello", Ref: "h"})
			c.hears("cat2", welcome(0, 5, "h"), moved(0, 5))
		}},

		{"a refused move that a crash brings back, in an outage", "", func(c *court) {
			c.move("m1", "a") // stored as version 5, but the answer is lost
			c.hears("cat", obj{"type": "reject", "ref": "m1", "v": 4, "reason": "save_failed"})
			c.judge.Sent("cat", Request{Type: "resign", Ref: "r"})
			c.hears("cat", finished(0, 5, []int{1}), over(5, []int{1}), ack("r", 5))
			c.judge.Restarted(5, true)
			c.judge.Sent("cat2", Request{Type: "hello", Ref: "h"})
			c.hears("cat2", welcome(0, 5, "h"), moved(0, 5))
		}},

		{"unreadable", "unreadable", func(c *court) { c.judge.Received("cat", []byte("{")) }},
		{"unknown", "unknown message", func(c *court) { c.hears("cat", obj{"type": "surprise"}) }},
		{"early", "before the welcome", func(c *court) { c.hears("new", playing(0, 4)) }},
		{"late", "after the goodbye", func(c *court) {
			c.hears("cat", obj{"type": "closed", "reason": "ended"}, obj{"type": "pong"})
		}},
		{"a strange goodbye", "the table closed", func(c *court) { c.hears("cat", obj{"type": "closed", "reason": "crashed"}) }},
		{"back in time", "after version 4", func(c *court) { c.hears("cat", playing(0, 3)) }},
		{"no answer", "was never answered", func(c *court) {
			c.move("m1", "a")
			c.judge.Settled()
		}},
		{"two answers", "wasn't waiting", func(c *court) {
			c.move("m1", "zzz")
			no := obj{"type": "reject", "ref": "m1", "v": 4, "reason": "illegal"}
			c.hears("cat", no, no)
		}},
		{"the wrong kind of answer", "was answered with ack", func(c *court) {
			c.judge.Sent("cat", Request{Type: "sync", Ref: "s"})
			c.hears("cat", ack("s", 4))
		}},
		{"an internal error", "failed", func(c *court) {
			c.move("m1", "a")
			c.hears("cat", obj{"type": "reject", "ref": "m1", "v": 4, "reason": "internal"})
		}},
		{"an illegal move played", "never offered", func(c *court) {
			c.move("m1", "zzz")
			st := moved(0, 5)
			st["lastMove"] = obj{"seat": 0, "move": "zzz", "v": 5}
			c.hears("cat", st, ack("m1", 5))
		}},
		{"a move sent as others moved, to a list then on its way", "", func(c *court) {
			c.judge.Sent("cat", Request{Type: "move", Ref: "m1", V: 5, Move: "c", MoveID: "id-m1"})
			c.hears("cat", with(playing(0, 5), obj{"legal": []string{"c"}, "lastMove": obj{"seat": 1, "move": "x", "v": 5}}))
			st := moved(0, 6)
			st["lastMove"] = obj{"seat": 0, "move": "c", "v": 6}
			c.hears("cat", st, ack("m1", 6))
			c.judge.Settled("dan")
		}},
		{"an illegal move played, and offered only afterwards", "never offered", func(c *court) {
			c.move("m1", "zzz")
			st := moved(0, 5)
			st["lastMove"], st["toMove"], st["legal"] = obj{"seat": 0, "move": "zzz", "v": 5}, []int{0}, []string{"zzz"}
			c.hears("cat", st, ack("m1", 5))
		}},
		{"an ack too soon", "without a state that shows it", func(c *court) {
			c.move("m1", "a")
			c.hears("cat", ack("m1", 5))
		}},
		{"another move played", "but the last move is", func(c *court) {
			c.move("m1", "b")
			c.hears("cat", moved(0, 5), ack("m1", 5))
		}},
		{"someone not told", "while the table is at 5", func(c *court) {
			c.move("m1", "a")
			c.hears("cat", moved(0, 5), ack("m1", 5))
			c.judge.Settled()
		}},
		{"an acked move lost", "was acked at version 5", func(c *court) {
			c.move("m1", "a")
			c.hears("cat", moved(0, 5), ack("m1", 5))
			c.judge.Restarted(4, true)
		}},
		{"news lost in a crash", "only version 3 was kept", func(c *court) { c.judge.Restarted(3, false) }},
		{"an end undone by a crash", "and is now playing", func(c *court) {
			c.judge.Sent("cat", Request{Type: "resign", Ref: "r"})
			c.hears("cat", finished(0, 5, []int{1}), over(5, []int{1}), ack("r", 5))
			c.judge.Restarted(5, false)
			c.judge.Sent("cat2", Request{Type: "hello", Ref: "h"})
			c.hears("cat2", welcome(0, 5, "h"), moved(0, 5))
		}},
		{"an acked move forgotten", "is gone at version 6", func(c *court) {
			c.move("m1", "a")
			c.hears("cat", moved(0, 5), ack("m1", 5), playing(0, 6))
		}},
		{"two stories", "version 4 was playing", func(c *court) {
			c.hears("dan", with(playing(1, 4), obj{"toMove": []int{1}, "legal": []string{"a"}}))
		}},
		{"two views", "view of version 4 was", func(c *court) { c.hears("cat", with(playing(0, 4), obj{"view": obj{"n": 9}})) }},
		{"someone else's view", "got the view of seat 1", func(c *court) { c.hears("cat", playing(1, 4)) }},
		{"a stuck game", "nobody can move", func(c *court) {
			c.hears("cat", with(playing(0, 5), obj{"toMove": []int{}, "legal": []string{}}))
		}},
		{"a turn without moves", "has 0 moves", func(c *court) { c.hears("cat", with(playing(0, 5), obj{"legal": []string{}})) }},
		{"moves without a turn", "has 1 moves", func(c *court) { c.hears("dan", with(playing(1, 5), obj{"legal": []string{"a"}})) }},
		{"over without a result", "with result", func(c *court) {
			c.hears("cat", with(playing(0, 5), obj{"phase": "finished", "toMove": []int{}, "legal": []string{}}))
		}},
		{"a player who left to move", "are to move at version 5", func(c *court) {
			c.hears("dan", with(playing(1, 5), obj{"seats": seatsOf(obj{"out": true})}))
		}},
		{"hidden turns, kept from everyone", "", func(c *court) {
			c.hears("cat", with(playing(0, 5), obj{"turnsHidden": true}))
			c.hears("dan", with(playing(1, 5), obj{"turnsHidden": true, "toMove": []int{}}))
			mine := obj{"lastMove": obj{"seat": 0, "move": "a", "v": 6}}
			c.hears("cat", with(playing(0, 6), mine))
			c.hears("dan", with(playing(1, 6), obj{"lastMove": obj{"seat": -1, "move": "", "v": 6}}))
			c.judge.Settled()
		}},
		{"a hidden turn told", "turns are hidden", func(c *court) {
			c.hears("dan", with(playing(1, 5), obj{"turnsHidden": true}))
		}},
		{"a hidden turn given away by its limit", "turns are hidden", func(c *court) {
			c.hears("dan", with(playing(1, 5), obj{"turnsHidden": true, "toMove": []int{}, "moveBy": "2026-01-02T03:04:05Z"}))
		}},
		{"a hidden turn given away by its clock", "clock runs", func(c *court) {
			c.hears("dan", with(playing(1, 5), obj{"turnsHidden": true, "toMove": []int{}, "clock": obj{"left": []int{1, 1}, "running": []int{0}}}))
		}},
		{"a hidden turn given away by the move", "though turns were hidden", func(c *court) {
			c.hears("dan", with(playing(1, 5), obj{"turnsHidden": true, "toMove": []int{}}))
			c.hears("dan", with(playing(1, 6), obj{"lastMove": obj{"seat": 0, "move": "a", "v": 6}}))
		}},
		{"turns hidden from one player only", "version 5 was playing", func(c *court) {
			c.hears("cat", playing(0, 5))
			c.hears("dan", with(playing(1, 5), obj{"turnsHidden": true, "toMove": []int{}}))
		}},
		{"a clock for someone waiting", "clock runs", func(c *court) {
			c.hears("cat", with(playing(0, 5), obj{"clock": obj{"left": []int{1, 1}, "running": []int{1}}}))
		}},
		{"time below zero", "clocks", func(c *court) {
			c.hears("cat", with(playing(0, 5), obj{"clock": obj{"left": []int{-1, 1}, "running": []int{0}}}))
		}},
		{"a second result", "the result was", func(c *court) {
			c.hears("cat", finished(0, 5, []int{0}), finished(0, 6, []int{1}))
		}},
		{"a game that goes on after its end", "being played again", func(c *court) {
			c.hears("cat", finished(0, 5, []int{0}), playing(0, 6))
		}},
		{"a winner who left", "left, but won", func(c *court) {
			c.hears("cat", with(finished(0, 5, []int{1}), obj{"seats": seatsOf(obj{}, obj{"out": true})}))
		}},
		{"a winner who isn't there", "the winners are", func(c *court) { c.hears("cat", finished(0, 5, []int{2})) }},
		{"two endings", "but the state doesn't say so", func(c *court) {
			c.hears("cat", finished(0, 5, []int{0}), over(5, []int{1}))
		}},
		{"two rematches", "already offered", func(c *court) {
			c.hears("cat", obj{"type": "offer", "kind": "rematch", "slug": "one"})
			c.hears("dan", obj{"type": "offer", "kind": "rematch", "slug": "two"})
		}},
		{"a lobby that miscounts", "open seats", func(c *court) {
			c.hears("cat", obj{"type": "lobby", "v": 4, "setup": obj{"players": 2}, "seats": seatsOf(obj{"ready": true}, obj{"ready": true}), "openSeats": 1, "canStart": true})
		}},
		{"a lobby that starts too soon", "can start false", func(c *court) {
			c.hears("cat", obj{"type": "lobby", "v": 4, "setup": obj{"players": 2}, "seats": seatsOf(), "openSeats": 0, "canStart": true})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCourt(t)
			c.sit()
			c.expect("") // the table is in order so far
			tc.run(c)
			c.expect(tc.want)
		})
	}
}
