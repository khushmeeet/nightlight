package sim

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/judge"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// kind is a kind of player: what they do, and how often.
type kind struct {
	name string
	does []habit
}

type habit struct {
	weight int
	what   string
	do     func(p *person, w *world)
}

// kinds are the players there are.
var kinds = []*kind{
	{"regular", []habit{{90, "move", play}, {3, "sync", resync}, {2, "list", list}}},
	{"a dropper", []habit{{60, "move", play}, {20, "drop", dropOut}, {4, "phone asleep", sleepPhone}, {4, "second tab", secondTab}, {3, "sync", resync}}},
	{"a quitter", []habit{{85, "move", play}, {3, "resign", giveUp}, {2, "quit", quit}, {6, "delete account", deleteAccount}, {3, "drop", dropOut}}},
	{"a staller", []habit{{35, "move", play}, {30, "stall", stall}, {4, "sync", resync}}},
	{"a cheater", []habit{{45, "move", play}, {50, "cheat", cheat}}},
	{"a vandal", []habit{{50, "move", play}, {25, "garbage", vandalise}, {3, "flood", flood}, {3, "stop reading", goDeaf}, {5, "second tab", secondTab}, {2, "knock", knock}}},
	{"a socialiser", []habit{{55, "move", play}, {18, "draw", drawish}, {5, "sync", resync}, {5, "list", list}, {8, "rematch", rematch}}},
}

// person is one simulated player.
type person struct {
	name   string
	kind   *kind
	player table.Player
	seated bool

	link     *link
	links    int
	refs     int
	welcome  bool
	why      int       // the close code of the last connection
	lostAt   time.Time // when one that worked last ended
	back     time.Time // when they mean to be back
	movedAt  time.Time // when they last made a move, as far as they know
	farewell string    // what the table said as it closed
	mute     bool      // their app has stopped pinging
	gone     bool      // they won't be back
	deleted  bool
	resigned bool
	wasOut   bool // out of the game when they last looked
	longAway bool // away long enough to have left, at least once
	leaving  bool // deleting their account failed halfway: any seat may be gone

	seat   int
	state  *judge.Message
	lobby  *judge.Message
	answer *judge.Message
	last   judge.Request // the last move that was acked
	token  string        // for the rematch
}

func (p *person) isMember() bool { return p.player.IsMember() }

// owns reports whether l is one of p's connections.
func (p *person) owns(l *link) bool { return strings.HasPrefix(l.name, p.name+"/") }

// stand forgets the table, before another.
func (p *person) stand() {
	p.seated, p.link, p.welcome, p.state, p.lobby, p.seat, p.lostAt = false, nil, false, nil, nil, -1, time.Time{}
	p.farewell, p.back, p.last, p.wasOut, p.longAway = "", time.Time{}, judge.Request{}, false, false
}

// hosts reports whether p is the table's host.
func (p *person) hosts() bool { return p.lobby != nil && p.lobby.Seats[p.seat].Host }

func (p *person) canMove() bool { return p.state != nil && len(p.state.Legal) > 0 }

// listening reports whether p hears what the table says.
func (p *person) listening() bool { return p.link != nil && p.welcome && p.link.deaf == nil }

// out reports whether p is out of the game.
func (p *person) out() bool {
	return p.state != nil && (p.state.Seats[p.seat].Out || p.state.Seats[p.seat].Resigned)
}

// hear takes in a message.
func (p *person) hear(w *world, l *link, m judge.Message) {
	ev := w.table
	current := p.link == l
	switch m.Type {
	case "welcome":
		if current {
			p.welcome, p.seat = true, m.Seat
		}
	case "lobby":
		if current {
			p.lobby, p.state = &m, nil
		}
		if m.V >= ev.judge.Newest() {
			ev.phase, ev.seats = "lobby", m.Seats
		}
	case "state":
		if current {
			p.state, p.lobby = &m, nil
		}
		if ev.started.IsZero() {
			ev.started = time.Now()
		}
		if by := m.MoveBy; by != nil && (!w.slow() || time.Until(*by) > slowMove) {
			w.fail("%s is told of a limit at %v from now", p.name, time.Until(*by))
		}
		if m.V >= ev.judge.Newest() { // not one another player has passed
			ev.phase, ev.seats = m.Phase, m.Seats
		}
		if m.Phase == "finished" {
			ev.drawFrom = -1
		}
		for _, mv := range m.Legal {
			if len(ev.seen) < 500 && w.rng.IntN(4) == 0 {
				ev.seen = append(ev.seen, mv)
			}
		}
		p.checkSeat(w, m)
	case "game-over":
		if !ev.over {
			ev.over = true
			w.note("the game is over: %+v", *m.Result)
			w.did("game over: " + m.Result.Reason)
			w.checkReason(m)
			for _, s := range ev.seats {
				if s.Kind == "member" {
					w.finishes[ev.slug] = append(w.finishes[ev.slug], s.UserID)
				}
			}
		}
	case "offer":
		switch {
		case m.Kind == "rematch":
			ev.next = m.Slug
			if (m.Token == "") != p.isMember() {
				w.fail("%s was offered a rematch with token %q", p.name, m.Token)
			}
		case m.Status == "open":
			ev.drawFrom = m.From
		default:
			ev.drawFrom = -1
		}
	case "closed":
		p.farewell = m.Reason
		w.note("%s is told the table closed: %s", p.name, m.Reason)
		if m.Reason != "left" && m.Reason != "removed" {
			ev.closed = m.Reason
		}
	case "ack", "reject":
		if current {
			p.answer = &m
		}
	}
}

// checkSeat checks that a player who was only briefly away keeps their
// seat.
func (p *person) checkSeat(w *world, m judge.Message) {
	out := m.Seats[m.Seat].Out
	if out && !p.wasOut && !p.resigned && w.table.setup.Clock == nil && !p.lostAt.IsZero() && time.Since(p.lostAt) < 55*time.Second {
		w.fail("%s was away for %v and lost their seat", p.name, time.Since(p.lostAt))
	}
	if out && !p.wasOut && w.slow() && !m.Seats[m.Seat].Resigned && !p.leaving && !w.tookTooLong(p) {
		w.fail("%s is out of a slow game, having moved %v ago", p.name, time.Since(p.movedAt))
	}
	p.wasOut = out
}

// tookTooLong reports whether p may have run out of time in a slow game:
// it is that long since the start, and since they moved.
func (w *world) tookTooLong(p *person) bool {
	return time.Since(w.table.started) >= slowMove && time.Since(p.movedAt) >= slowMove
}

// gone is about how long a player must be away to have left a live game.
const gone = 59 * time.Second

// checkReason checks that a game ended for a reason someone gave.
func (w *world) checkReason(m judge.Message) {
	any := func(f func(p *person) bool) bool { return slices.ContainsFunc(w.people, f) }
	ok := true
	switch m.Result.Reason {
	case "finished":
	case "resigned":
		ok = any(func(p *person) bool { return p.resigned })
	case "timeout":
		ok = w.table.setup.Clock != nil || w.slow() && any(w.tookTooLong)
	case "draw":
		ok = w.info.Draws && len(m.Result.Winners) == 0
	case "left":
		ok = any(func(p *person) bool {
			return p.deleted || p.longAway || p.link == nil && !p.lostAt.IsZero() && time.Since(p.lostAt) >= gone || p.link != nil && p.link.deaf != nil
		})
	default:
		ok = false
	}
	if !ok {
		w.fail("the game ended with %+v, but nobody did that", *m.Result)
	}
	for _, p := range w.people {
		if p.seated && p.resigned && slices.Contains(m.Result.Winners, p.seat) && len(m.Result.Winners) == 1 && m.Result.Reason == "resigned" {
			w.fail("%s resigned and won: %+v", p.name, *m.Result)
		}
	}
}

// Connecting ------------------------------------------------------------------

func (p *person) connect(w *world) {
	if w.srv == nil {
		return
	}
	ev := w.table
	p.links++
	name := fmt.Sprintf("%s/%d", p.name, p.links)
	before, empty := w.db.trouble(), ev.emptySince
	l, err := w.srv.dial(name, ev.slug)
	if err != nil {
		w.note("%s can't connect: %v", p.name, err)
		p.back = time.Now().Add(time.Second)
		w.settle()
		return
	}
	p.link, p.welcome, p.farewell, p.mute = l, false, "", false
	p.longAway = p.longAway || !p.lostAt.IsZero() && time.Since(p.lostAt) >= gone
	w.links = append(w.links, l)
	token := ev.slug + "." + p.player.GuestID
	if p.isMember() {
		token = strconv.FormatInt(p.player.UserID, 10)
	}
	p.refs++
	r := judge.Request{Type: "hello", Token: token, Ref: fmt.Sprintf("%s-%d", p.name, p.refs)}
	w.note("%s connects", p.name)
	ev.judge.Sent(name, r)
	l.send(r)
	srv := w.srv
	w.settle()
	if p.link != nil && p.welcome {
		p.back, p.gone = time.Time{}, false
		return
	}
	p.back = time.Now().Add(w.between(time.Second, 30*time.Second))
	if w.srv != srv {
		return // it died meanwhile
	}
	switch {
	case p.farewell == "not_found":
		// Tables close on their own once everyone has been away a while.
		row, stored := w.db.row(ev.slug)
		if stored {
			w.fail("%s was told the table is gone, but it is stored in phase %s at version %d", p.name, row.Phase, row.Version)
		}
		// A clock or a deleted account may end the game while they are away,
		// and a finished one closes sooner.
		wait := 10 * time.Minute
		if ev.setup.Clock != nil || ev.phase == "finished" || slices.ContainsFunc(w.people, func(p *person) bool { return p.deleted }) {
			wait = 0
		}
		if empty.IsZero() || time.Since(empty) < wait {
			w.fail("%s was told the table is gone, but nothing should have ended it", p.name)
		}
		if ev.closed == "" {
			ev.closed = "not_found"
		}
	case w.db.trouble() > before:
		w.note("%s couldn't connect while the database was in trouble (%d)", p.name, p.why)
		if p.why == 1008 {
			w.fail("%s was refused for good because the database was in trouble", p.name)
		}
	default:
		w.fail("%s couldn't connect (%d)", p.name, p.why)
	}
}

// drop loses the connection for a while.
func (p *person) drop(w *world, away time.Duration) {
	w.note("%s drops for %v", p.name, away.Round(time.Second))
	p.back = time.Now().Add(away)
	p.link.drop()
	w.settle()
}

// Asking ----------------------------------------------------------------------

// ask sends a request and returns the answer, or nil if the connection
// went before there was one.
func (p *person) ask(w *world, r judge.Request) *judge.Message {
	p.refs++
	r.Ref = fmt.Sprintf("%s-%d", p.name, p.refs)
	p.answer = nil
	w.note("%s: %s %q (v%d)", p.name, r.Type, r.Move, r.V)
	w.table.judge.Sent(p.link.name, r)
	p.link.send(r)
	w.settle()
	if a := p.answer; a != nil && a.Type == "reject" {
		w.note("  refused: %s", a.Reason)
	}
	return p.answer
}

// expectAck sends a request that must be granted.
func (p *person) expectAck(w *world, r judge.Request) bool {
	a := p.ask(w, r)
	if a != nil && a.Type != "ack" {
		w.fail("%s's %s was refused: %s", p.name, r.Type, a.Reason)
	}
	return a != nil
}

// refused sends a request that must be refused, for one of the reasons
// given if there are any, and change nothing.
func (p *person) refused(w *world, r judge.Request, reasons ...string) {
	v, now := w.table.judge.Newest(), time.Now()
	a := p.ask(w, r)
	if a == nil {
		return
	}
	if a.Type != "reject" || len(reasons) > 0 && !slices.Contains(reasons, a.Reason) {
		w.fail("%s's %s %q should be refused as %v, but got %s %s", p.name, r.Type, r.Move, reasons, a.Type, a.Reason)
	}
	if w.table.judge.Newest() != v && time.Now().Equal(now) {
		w.fail("%s's %s %q was refused, but changed the table", p.name, r.Type, r.Move)
	}
}

// act does something p is given to doing.
func (p *person) act(w *world) {
	switch {
	case !p.seated:
		// Too late for a game that began without them.
		p.gone = w.table.phase == "playing" || w.table.phase == "finished"
		if !p.gone {
			w.join(p)
		}
		return
	case p.link == nil || !p.welcome:
		p.connect(w)
		return
	}
	if p.state == nil {
		w.lobbyStep()
		return
	}
	total := 0
	for _, h := range p.kind.does {
		total += h.weight
	}
	n := w.rng.IntN(total)
	for _, h := range p.kind.does {
		if n -= h.weight; n < 0 {
			w.did(h.what)
			h.do(p, w)
			return
		}
	}
}

// What players do ---------------------------------------------------------------

func play(p *person, w *world) {
	if p.canMove() {
		p.move(w, 60)
	}
}

// move makes a legal move, which must be played. One in a hundred minus
// sense is random; the others are the bot's choice.
func (p *person) move(w *world, sense int) {
	st := p.state
	mv := pick(w, st.Legal)
	if w.rng.IntN(100) < sense {
		w.mu.Lock()
		data := w.latest[w.table.slug]
		w.mu.Unlock()
		if g, err := w.engine.Load(data); err == nil && slices.Contains(g.ToMove(), p.seat) {
			mv = w.engine.BotMove(g, p.seat, rand.New(rand.NewPCG(w.rng.Uint64(), 1)))
		}
	}
	p.refs++
	r := judge.Request{Type: "move", V: st.V, Move: mv, MoveID: fmt.Sprintf("%s-m%d", p.name, p.refs)}
	before := w.db.trouble()
	a := p.ask(w, r)
	switch {
	case a == nil:
	case a.Type == "ack":
		p.last, p.movedAt = r, time.Now()
	case a.Reason == "save_failed":
		if w.db.trouble() == before {
			w.fail("%s's move %q wasn't saved, though the database is well", p.name, mv)
		}
	case a.Reason == "wrong_phase" && w.table.setup.Clock != nil && (w.table.phase == "finished" || p.out()):
		// Their time ran out first.
	default:
		w.fail("%s's move %q was offered, but refused: %s", p.name, mv, a.Reason)
	}
}

func resync(p *person, w *world) { p.ask(w, judge.Request{Type: "sync"}) }

// list looks at Your games, which must have the table in it.
func list(p *person, w *world) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	before, srv, asked := w.db.trouble(), w.srv, w.table.judge.Newest()
	tables, err := srv.reg.PlayerTables(ctx, p.player)
	w.settle()
	if w.db.trouble() > before || w.srv != srv || w.done() {
		return
	}
	i := slices.IndexFunc(tables, func(s table.Summary) bool { return s.Slug == w.table.slug })
	if err != nil || i < 0 {
		w.fail("%s's table isn't among their games: %v (%v)", p.name, tables, err)
	}
	// Others may play on while the list is made.
	if s, newest := tables[i], w.table.judge.Newest(); s.V < asked || s.V > newest || *s.YourSeat != p.seat {
		w.fail("%s's games say seat %d at version %d, not seat %d at %d to %d", p.name, *s.YourSeat, s.V, p.seat, asked, newest)
	}
}

func dropOut(p *person, w *world) {
	away := w.between(0, 90*time.Second)
	if w.chance(12) {
		away = w.between(time.Minute, 15*time.Minute)
	}
	if w.table.setup.Pace == table.PaceSlow && w.chance(3) {
		// Everybody has a life: the game sleeps until someone is back.
		w.note("everyone is away")
		for _, q := range w.people {
			if q.link != nil {
				q.drop(w, w.between(time.Hour, 100*time.Hour)) // some for too long
			}
		}
		return
	}
	p.drop(w, away)
}

// sleepPhone leaves the connection open, but silent.
func sleepPhone(p *person, w *world) {
	w.note("%s's phone goes to sleep", p.name)
	p.mute = true
	w.pass(w.between(10*time.Second, 90*time.Second))
}

func secondTab(p *person, w *world) {
	old := p.link
	w.note("%s opens a second tab", p.name)
	if old.deaf != nil {
		p.lostAt = old.lastAt // as far as the server knows, they were away
	}
	old.unplug()
	p.connect(w)
	if p.link != nil && slices.Contains(w.links, old) {
		w.fail("%s's first tab wasn't closed", p.name)
	}
}

func giveUp(p *person, w *world) {
	if w.table.phase == "playing" && !p.out() {
		p.resign(w)
	}
}

func (p *person) resign(w *world) {
	p.resigned = true
	p.expectAck(w, judge.Request{Type: "resign"})
}

func quit(p *person, w *world) {
	w.note("%s leaves for good", p.name)
	p.gone = true
	p.link.drop()
	w.settle()
}

func deleteAccount(p *person, w *world) {
	if !p.isMember() || w.db.down {
		return
	}
	w.note("%s deletes their account", p.name)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	before, srv := w.db.trouble(), w.srv
	p.gone, p.deleted = true, true
	err := srv.reg.RemoveMember(ctx, p.player.UserID)
	w.settle()
	if err != nil || w.srv != srv {
		// The account is only deleted once its tables are seen to.
		p.deleted, p.longAway, p.leaving = false, true, true
	} else {
		p.seated = false
	}
	if err != nil && w.db.trouble() == before && w.srv == srv {
		w.fail("deleting %s's account: %v", p.name, err)
	}
	if err == nil && p.link != nil {
		w.fail("%s deleted their account, but is still connected", p.name)
	}
}

func stall(p *person, w *world) {
	d := w.between(5*time.Second, 2*time.Minute)
	if c := w.table.setup.Clock; c != nil && w.chance(4) {
		d = time.Duration(c.Initial) * time.Second
	}
	w.note("%s thinks for %v", p.name, d.Round(time.Second))
	w.pass(d)
}

// cheat tries a move or a request that must be refused.
func cheat(p *person, w *world) {
	st, ev := p.state, w.table
	mv := "x"
	if len(ev.seen) > 0 {
		mv = pick(w, ev.seen)
	}
	illegal := func(m string) {
		if slices.Contains(st.Legal, m) || strings.HasPrefix(m, "offer:") {
			return
		}
		p.refused(w, judge.Request{Type: "move", V: st.V, Move: m, MoveID: fmt.Sprintf("%s-c%d", p.name, p.refs)}, "illegal", "not_your_turn", "wrong_phase")
	}
	switch w.rng.IntN(9) {
	case 0, 1:
		illegal(mv) // another time's move, or someone else's
	case 2:
		illegal(pick(w, []string{"", " ", mv + " ", "0" + mv, "+" + mv, strings.ToLower(mv) + "\n", "-1", "null", "raise:-5", "bid:99", "undo", "pass", "💥", strings.Repeat("9", 3000)}))
	case 3:
		p.refused(w, judge.Request{Type: "move", V: st.V + 1 + w.rng.Int64N(1000), Move: mv}, "stale", "wrong_phase")
	case 4:
		// An old view: refused as stale, or played if it still holds.
		if p.canMove() {
			p.ask(w, judge.Request{Type: "move", V: st.V - 1 - w.rng.Int64N(5), Move: pick(w, st.Legal)})
		}
	case 5:
		// The last move again, as an app that never heard the ack would.
		if p.last.MoveID != "" && ev.phase == "playing" {
			v := ev.judge.Newest()
			r := p.last
			if a := p.ask(w, r); a != nil && (a.Type != "ack" || ev.judge.Newest() != v) && a.Reason != "stale" {
				w.fail("%s's move %q, sent again, got %s %s", p.name, r.Move, a.Type, a.Reason)
			}
		}
	case 6:
		p.refused(w, judge.Request{Type: pick(w, []string{"start", "ready", "unready"})}, "started")
	case 7:
		if ev.drawFrom < 0 {
			p.refused(w, judge.Request{Type: "answer-draw", Accept: true}, "not_allowed")
		}
	case 8:
		if p.last.MoveID != "" {
			// An old move id on a new move must not get it played.
			illegalNow := !p.canMove()
			v := ev.judge.Newest()
			a := p.ask(w, judge.Request{Type: "move", V: st.V, Move: mv, MoveID: p.last.MoveID})
			if a != nil && a.Type == "ack" && ev.judge.Newest() != v && illegalNow {
				w.fail("%s moved out of turn with an old move id", p.name)
			}
		}
	}
}

// vandalise sends what no app would.
func vandalise(p *person, w *world) {
	junk := pick(w, []string{
		"", "{", "[]", "null", "42", `"hello"`, "{}", `{"type":7}`, `{"type":"nonsense"}`, `{"type":"move"}`, `{"type":"move","v":"x"}`,
		`{"type":"move","v":-1,"move":null}`, `{"type":"hello","token":"again"}`, `{"type":"answer-draw","accept":"yes"}`,
		`{"type":"move","v":99999999999999999999}`, "\x00\x01\x02", `{"type":"ping","type":"sync"}`, strings.Repeat("[", 4000), strings.Repeat("x", 5000),
	})
	w.note("%s sends %.40q", p.name, junk)
	v, now := w.table.judge.Newest(), time.Now()
	p.link.write([]byte(junk))
	w.settle()
	if w.table.judge.Newest() != v && time.Now().Equal(now) {
		w.fail("%s's %.40q changed the table", p.name, junk)
	}
	if len(junk) <= 4096 && p.link == nil && w.srv != nil {
		w.fail("%s was cut off for %.40q", p.name, junk)
	}
}

func flood(p *person, w *world) {
	n := 20 + w.rng.IntN(80)
	w.note("%s sends %d pings at once", p.name, n)
	for range n {
		if p.link != nil {
			p.link.send(judge.Request{Type: "ping"})
		}
	}
	w.settle()
	w.pass(time.Second)
}

// goDeaf has p's app stop reading, which must hold nobody else up.
func goDeaf(p *person, w *world) {
	w.note("%s's app stops reading", p.name)
	p.link.plug()
}

// knock opens connections that never say who they are.
func knock(p *person, w *world) {
	w.note("%s connects without a hello", p.name)
	l, err := w.srv.dial("stranger", "nowhere")
	if err != nil {
		return
	}
	w.pass(12 * time.Second)
	if _, ended := l.take(); !ended {
		w.fail("a connection that never said hello is still open")
	}
}

func drawish(p *person, w *world) {
	ev := w.table
	bots := slices.ContainsFunc(ev.seats, func(s judge.Seat) bool { return s.Kind == "bot" })
	switch {
	case ev.phase != "playing":
		p.refused(w, judge.Request{Type: "offer-draw"}, "wrong_phase")
	case !w.info.Draws || bots || p.out() || ev.drawFrom >= 0:
		if ev.drawFrom >= 0 && ev.drawFrom != p.seat && !p.out() {
			p.expectAck(w, judge.Request{Type: "answer-draw", Accept: w.chance(4)})
			return
		}
		p.refused(w, judge.Request{Type: "offer-draw"}, "not_allowed")
	default:
		p.expectAck(w, judge.Request{Type: "offer-draw"})
	}
}

func rematch(p *person, w *world) {
	if w.table.phase != "finished" {
		p.refused(w, judge.Request{Type: "rematch"}, "wrong_phase")
		return
	}
	before := w.db.trouble()
	if a := p.ask(w, judge.Request{Type: "rematch"}); a != nil && a.Type != "ack" && w.db.trouble() == before {
		w.fail("%s's rematch was refused: %s", p.name, a.Reason)
	}
}
