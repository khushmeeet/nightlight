package crowd

import (
	"fmt"
	"math"
	mathrand "math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/judge"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// evening is one table, from the lobby until everyone has left, with a
// judge who hears everything its players do.
type evening struct {
	c       *crowd
	slug    string
	info    game.Info
	setup   table.Setup
	rematch bool
	people  []*person // everyone who means to play
	// A rematch seats everyone from the last game, so the server may hold
	// a seat here for a member who stayed behind. Such a table is the
	// server's member table, which sleeps through a deploy rather than
	// closing, though everyone in people is a guest.
	memberBehind bool
	began        time.Time
	done         chan struct{} // closed when it is time to leave

	mu       sync.Mutex
	judge    *judge.Table
	v        int64 // the newest version anyone has seen
	phase    string
	seats    []judge.Seat
	changed  time.Time // when the version last went up
	over     bool
	overAt   time.Time
	next     string              // the rematch's slug
	closed   string              // why the table closed, once anyone was told
	lost     bool                // a guests' table that went with its server
	broken   bool                // something was wrong here; one report is enough
	hurry    bool                // everyone is to resign
	arriving int                 // people who have yet to ask for a seat
	invites  map[int64]time.Time // when each friend was invited
	drawFrom int
	seen     []string // moves that were offered to someone at some time
	log      []string
}

// story is how many lines about a table are kept to tell if it goes wrong.
const story = 60

// note adds a line to the table's story. The mutex must be held.
func (ev *evening) note(format string, args ...any) {
	line := fmt.Sprintf("%9.3fs  %.300s", time.Since(ev.c.start).Seconds(), fmt.Sprintf(format, args...))
	if len(ev.log) >= 2*story {
		ev.log = append(ev.log[:0], ev.log[story:]...)
	}
	ev.log = append(ev.log, line)
}

// wrong reports a problem at the table. The mutex must be held.
func (ev *evening) wrong(format string, args ...any) {
	if ev.broken {
		return
	}
	ev.broken = true
	what := fmt.Sprintf(format, args...)
	lines := []string{fmt.Sprintf("%s at %s, %+v", ev.info.ID, ev.slug, ev.setup)}
	lines = append(lines, ev.log[max(0, len(ev.log)-story):]...)
	ev.c.problem(lines, "%s: %s", ev.info.ID, what)
}

func (ev *evening) problem(format string, args ...any) {
	ev.mu.Lock()
	defer ev.mu.Unlock()
	ev.wrong(format, args...)
}

// hear takes in a message for p. The mutex must be held.
func (ev *evening) hear(p *person, l *link, m judge.Message) {
	c, now := ev.c, time.Now()
	current := p.ev == ev && p.link == l
	news, first := m.V > ev.v, m.V > l.v
	since := now.Sub(ev.changed)
	l.v = max(l.v, m.V)
	if news {
		ev.v, ev.changed = m.V, now
	}
	if m.V >= ev.v && (m.Type == "lobby" || m.Type == "state") {
		ev.seats = m.Seats
		ev.phase = "lobby"
		if m.Type == "state" {
			ev.phase = m.Phase
		}
	}
	switch m.Type {
	case "welcome":
		l.welcome, l.since = true, now
		if current {
			p.seat, p.sureAt = m.Seat, now
			if !p.lostAt.IsZero() {
				p.away = max(p.away, now.Sub(p.lostAt))
				if c.down.since(p.lostAt.Add(-time.Second)) {
					c.took("back after the server went", now.Sub(p.lostAt))
				}
				p.lostAt = time.Time{}
			}
		}
	case "lobby":
		if current {
			p.lobby, p.state = &m, nil
		}
	case "state":
		if current {
			p.state, p.lobby = &m, nil
		}
		if lm := m.LastMove; lm != nil && lm.V == m.V {
			if news {
				ev.moved(m, since)
			}
			if first {
				ev.passedOn(p, m)
			}
		}
		if m.Phase == "finished" {
			ev.drawFrom = -1
		}
		if n := len(m.Legal); n > 0 && len(ev.seen) < 300 {
			ev.seen = append(ev.seen, m.Legal[mathrand.IntN(n)])
		}
		ev.checkSeat(p, m)
	case "game-over":
		if !ev.over {
			ev.over, ev.overAt = true, now
			ev.note("the game is over: %+v", *m.Result)
			c.did("game over")
			c.did("game over: " + m.Result.Reason)
			ev.checkReason(m)
		}
	case "offer":
		switch {
		case m.Kind == "rematch":
			ev.next = m.Slug
			if current {
				p.heardNext, p.next = true, m.Token
			}
			if (m.Token == "") != p.member {
				ev.wrong("%s was offered a rematch with token %q", p.name, m.Token)
			}
		case m.Status == "open":
			ev.drawFrom = m.From
		default:
			ev.drawFrom = -1
		}
	case "closed":
		l.goodbye = m.Reason
		ev.note("%s is told the table closed: %s", p.name, m.Reason)
		switch {
		case !l.welcome: // see refusedEntry
		case m.Reason == "left" || m.Reason == "removed":
			if current {
				p.seated = false
			}
		default:
			ev.closed = m.Reason
		}
	}
	if came := l.waiting[m.Ref]; came != nil && slices.Contains([]string{"welcome", "ack", "reject"}, m.Type) {
		delete(l.waiting, m.Ref)
		came <- m
	}
	if current {
		p.nudge()
	}
}

// moved counts a move that nobody had seen yet, since after the last
// change.
func (ev *evening) moved(m judge.Message, since time.Duration) {
	i := m.LastMove.Seat
	if i < 0 || m.Seats[i].Kind != "bot" {
		ev.c.did("move")
		return
	}
	ev.c.did("bot move")
	if !ev.c.excused(time.Now().Add(-since)) {
		ev.c.took("a bot's move", since)
	}
}

// passedOn times how long a move took to reach p, from when its player
// sent it.
func (ev *evening) passedOn(p *person, m judge.Message) {
	for _, q := range ev.people {
		if q != p && q.ev == ev && q.seat == m.LastMove.Seat && q.doing.Move == m.LastMove.Move && !q.doneAt.IsZero() {
			// Only if they were there to hear of it.
			if q.steady() && p.steady() && p.link != nil && p.link.since.Before(q.doneAt) && !ev.c.excused(q.doneAt) {
				ev.c.took("a move reaches the others", time.Since(q.doneAt))
			}
			return
		}
	}
}

// checkSeat checks that a player who was only briefly away keeps their
// seat.
func (ev *evening) checkSeat(p *person, m judge.Message) {
	out := m.Seats[m.Seat].Out
	if out && !p.wasOut && !p.resigned && ev.setup.Clock == nil && p.away < 55*time.Second {
		ev.wrong("%s lost their seat, but was never away for longer than %v", p.name, p.away.Round(time.Millisecond))
	}
	p.wasOut = out
}

// checkReason checks that a game ended for a reason someone gave.
func (ev *evening) checkReason(m judge.Message) {
	any := func(f func(p *person) bool) bool { return slices.ContainsFunc(ev.people, f) }
	ok := true
	switch m.Result.Reason {
	case "finished":
	case "resigned":
		ok = any(func(p *person) bool { return p.resigned })
	case "timeout":
		ok = ev.setup.Clock != nil
	case "draw":
		ok = ev.info.Draws && len(m.Result.Winners) == 0
	case "left":
		ok = any(func(p *person) bool {
			return p.deleted || p.gone || p.away > 55*time.Second || !p.lostAt.IsZero() && time.Since(p.lostAt) > 55*time.Second || !p.seated
		})
	default:
		ok = false
	}
	if !ok {
		ev.wrong("the game ended with %+v, but nobody did that", *m.Result)
	}
}

// Circles -----------------------------------------------------------------------

// circle is a few people who play together all night.
type circle struct{ people []*person }

func (k *circle) play(c *crowd) {
	for _, p := range k.people {
		if p.member {
			p.openApp()
		}
	}
	// They don't all start at once.
	c.pause(between(0, min(10*time.Second, c.For/4)))
	for !c.isLate() {
		k.gather(c)
		if c.isLate() {
			break // someone may not have signed in again
		}
		ev := k.open(c)
		if ev == nil {
			c.pause(between(time.Second, 5*time.Second))
			continue
		}
		ev.run()
		for ev.next != "" && !c.isLate() && chance(70) {
			if ev = k.follow(ev); ev == nil {
				break
			}
			ev.run()
		}
	}
	for _, p := range k.people {
		p.closeApp()
	}
}

// gather gets everyone together before a game: someone new for anyone who
// deleted their account, friends for the members, and now and then a new
// sign-in.
func (k *circle) gather(c *crowd) {
	for i, p := range k.people {
		if p.deleted {
			p.closeApp()
			q := c.newcomer(true)
			if q.signUp(); q.member {
				q.openApp()
			}
			k.people[i] = q
		} else if p.member && chance(10) {
			p.closeApp()
			if a := p.call("sign out", "POST", "/api/auth/logout", nil, nil); a.ok() {
				old := p.token
				p.signIn("sign in")
				if a, _ := p.send("a stale session", "GET", "/api/me", "Bearer "+old, nil); a.ok() {
					c.problem(nil, "%s's session still works after they signed out of it", p.name)
				}
			}
			p.openApp()
		}
	}
	for i, p := range k.people {
		for _, q := range k.people[:i] {
			if p.member && q.member && !p.friends[q.id] && !c.isLate() {
				c.befriend(p, q)
			}
		}
	}
}

// befriend makes two members friends.
func (c *crowd) befriend(p, q *person) {
	start := time.Now()
	ask := func(from, to *person) answer {
		return from.call("ask someone to be friends", "POST", "/api/friend-requests", map[string]string{"handle": to.name}, nil)
	}
	var a, b answer
	if chance(50) {
		// Both ask at once. Whoever is second accepts by asking.
		var both sync.WaitGroup
		both.Go(func() { a = ask(p, q) })
		both.Go(func() { b = ask(q, p) })
		both.Wait()
	} else {
		a = ask(p, q)
		var requests struct {
			Received []struct {
				ID   int64
				User struct{ ID int64 }
			}
		}
		q.call("look at friend requests", "GET", "/api/friend-requests", nil, &requests)
		for _, r := range requests.Received {
			if r.User.ID == p.id {
				b = q.call("accept a friend request", "POST", fmt.Sprintf("/api/friend-requests/%d/accept", r.ID), nil, nil)
			}
		}
	}
	if a.status == 0 || b.status == 0 && !q.steady() {
		return // it never arrived, or perhaps only the answer got lost
	}
	know := func(p, q *person) bool {
		var friends []struct{ ID int64 }
		p.call("look at friends", "GET", "/api/friends", nil, &friends)
		return slices.ContainsFunc(friends, func(f struct{ ID int64 }) bool { return f.ID == q.id })
	}
	pq, qp := know(p, q), know(q, p)
	if pq && qp {
		p.friends[q.id], q.friends[p.id] = true, true
		c.did("friends made")
	} else if !c.excused(start) {
		c.problem(nil, "%s and %s asked to be friends (%v and %v), but are not: %v and %v", p.name, q.name, a, b, pq, qp)
	}
}

// open has the first person open a table for the circle.
func (k *circle) open(c *crowd) *evening {
	mathrand.Shuffle(len(k.people), func(i, j int) { k.people[i], k.people[j] = k.people[j], k.people[i] })
	n := len(k.people)
	fits := slices.DeleteFunc(slices.Clone(c.games), func(i game.Info) bool { return i.MaxPlayers < n })
	if len(fits) == 0 { // too many of them for what is played
		fits = c.games
		n = pick(fits).MaxPlayers
	}
	info := pick(fits)
	n = min(n, info.MaxPlayers)
	setup := table.Setup{Players: max(n, info.MinPlayers), Pace: table.PaceLive, Options: game.Options{}}
	if spare := info.MaxPlayers - setup.Players; spare > 0 && chance(c.Bots) {
		setup.Players += 1 + mathrand.IntN(spare)
	}
	setup.FillWithBots = setup.Players > n || chance(20)
	for _, o := range info.Options {
		setup.Options[o.Key] = pick(o.Choices).Value
	}
	people := slices.Clone(k.people[:n])
	switch {
	case n > 1 && chance(20) && !slices.ContainsFunc(people, func(p *person) bool { return !p.member }):
		setup.Pace = table.PaceSlow
	case chance(25):
		setup.Clock = &table.Clock{Initial: 30 + mathrand.IntN(200), Increment: mathrand.IntN(6)}
	}
	// Now and then the link gets about, and strangers race for the seats.
	if setup.Pace == table.PaceLive && chance(15) && setup.Players > 1 {
		for range 2 + mathrand.IntN(4) {
			people = append(people, c.newcomer(false))
		}
		c.did("race for the last seat")
	}

	host := people[0]
	host.seating = seating{}
	body := map[string]any{"game": info.ID, "setup": setup}
	if !host.member {
		body["name"] = host.name
	}
	start := time.Now()
	var t struct {
		Slug, Token string
		Seat        int
	}
	if a := host.call("open a table", "POST", "/api/tables", body, &t); !a.ok() {
		if a.status != 0 && a.status < 500 && a.status != 429 && !c.excused(start) {
			c.problem(nil, "%s couldn't open a table for %s with %+v: %v", host.name, info.ID, setup, a)
		}
		return nil
	}
	ev := c.newEvening(t.Slug, info, setup, people)
	host.pass, host.seated, host.seat, host.sureAt = t.Token, true, t.Seat, start
	ev.note("%s opens the table", host.name)
	c.satDown(host)
	return ev
}

// follow moves everyone who heard of the rematch on to it.
func (k *circle) follow(last *evening) *evening {
	var people []*person
	passes := map[*person]string{}
	for _, p := range last.people {
		if p.heardNext && !p.deleted && !p.gone && chance(90) {
			people = append(people, p)
			passes[p] = p.next
		}
	}
	if len(people) == 0 {
		return nil
	}
	ev := last.c.newEvening(last.next, last.info, last.setup, people)
	ev.rematch = true
	ev.memberBehind = slices.ContainsFunc(last.people, func(p *person) bool {
		return p.member && !p.deleted && !slices.Contains(people, p)
	})
	ev.note("a rematch of %s", last.slug)
	for _, p := range people {
		// Everyone from the last game has a seat, but maybe another one.
		p.seated, p.seat, p.pass, p.sureAt = true, -1, passes[p], time.Now()
		last.c.satDown(p)
	}
	last.c.did("rematch")
	return ev
}

// satDown counts a table a member has a seat at.
func (c *crowd) satDown(p *person) {
	if !p.member {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tables[p.id]++
}

func (c *crowd) newEvening(slug string, info game.Info, setup table.Setup, people []*person) *evening {
	ev := &evening{
		c: c, slug: slug, info: info, setup: setup, people: people, began: time.Now(), done: make(chan struct{}),
		changed: time.Now(), arriving: len(people), drawFrom: -1, invites: map[int64]time.Time{},
	}
	ev.judge = judge.NewTable(func(problem string) { ev.wrong("%s", problem) }) // called with the mutex held
	for _, p := range people {
		p.seating = seating{ev: ev, seat: -1}
	}
	return ev
}

// run plays the evening to its end.
func (ev *evening) run() {
	ev.c.mu.Lock()
	ev.c.evenings[ev] = true
	ev.c.most = max(ev.c.most, len(ev.c.evenings))
	ev.c.mu.Unlock()
	var all sync.WaitGroup
	for _, p := range ev.people {
		all.Go(p.attend)
	}
	for !ev.isDone() {
		time.Sleep(250 * time.Millisecond)
	}
	close(ev.done)
	all.Wait()
	ev.c.mu.Lock()
	defer ev.c.mu.Unlock()
	delete(ev.c.evenings, ev)
	if ev.over && !ev.broken && !ev.c.trouble.since(ev.overAt.Add(-catchUp)) {
		for _, s := range ev.seats {
			if s.Kind == "member" {
				ev.c.finished[s.UserID]++
			}
		}
	}
}

// isDone decides whether it is time to leave, and checks that things move
// along.
func (ev *evening) isDone() bool {
	c, now := ev.c, time.Now()
	ev.mu.Lock()
	defer ev.mu.Unlock()
	here := 0
	for _, p := range ev.people {
		if l := p.link; l != nil && l.welcome && l.deaf == nil {
			here++
		}
	}
	if ev.broken || ev.closed != "" || ev.lost {
		return true
	}
	if ev.over {
		return now.Sub(ev.overAt) > 3*time.Second || c.isLate()
	}
	if left := !slices.ContainsFunc(ev.people, func(p *person) bool { return !p.gone }); left {
		return true
	}
	if ev.phase != "playing" {
		// The host never came back from the last game, perhaps.
		return c.isLate() || now.Sub(ev.began) > 40*time.Second && now.Sub(ev.changed) > 20*time.Second
	}

	quiet := min(now.Sub(ev.changed), now.Sub(c.down.over()), now.Sub(c.trouble.over()))
	if !ev.hurry && (c.isLate() || now.Sub(ev.began) > c.Evening) {
		ev.note("everyone is to resign")
		ev.hurry = true
		ev.changed = now
		for _, p := range ev.people {
			p.nudge()
		}
		return false
	}
	ev.checkLag(now)
	bots := false
	if p := slices.IndexFunc(ev.people, func(p *person) bool { return p.link != nil && p.state != nil && p.link.welcome }); p >= 0 {
		// While turns are hidden nobody knows whether it is a bot's turn.
		st := ev.people[p].state
		bots = !st.TurnsHidden && st.V == ev.v && len(st.ToMove) > 0 &&
			!slices.ContainsFunc(st.ToMove, func(i int) bool { return st.Seats[i].Kind != "bot" && !st.Seats[i].BotPlaying })
	}
	gone := slices.ContainsFunc(ev.people, func(p *person) bool { return p.gone && p.seated })
	switch {
	case here == 0:
		return ev.hurry
	case bots && quiet > 15*time.Second:
		ev.wrong("it has been a bot's turn for %v", quiet.Round(time.Second))
	case ev.hurry && gone && (ev.setup.Pace == table.PaceSlow || c.isLate()) && quiet > 5*time.Second:
		return true // waiting for someone who has left
	case ev.hurry && quiet > 90*time.Second:
		ev.wrong("everyone has resigned, but the game goes on")
	case ev.setup.Pace == table.PaceLive && quiet > 3*time.Minute:
		ev.wrong("nothing has happened for %v", quiet.Round(time.Second))
	}
	return false
}

// lag is how far behind the others anyone may fall.
const lag = 10 * time.Second

// checkLag checks that everyone hears what the others do.
func (ev *evening) checkLag(now time.Time) {
	for _, p := range ev.people {
		l := p.link
		switch {
		case l == nil:
		case !l.welcome || l.deaf != nil || l.left || l.v >= ev.v:
			l.behind = time.Time{}
		case l.behind.IsZero():
			l.behind = now
		case now.Sub(l.behind) > lag && !ev.c.excused(l.behind) && !p.wifiTrouble(l.behind):
			ev.wrong("%s is still at version %d, %v after others saw %d", l.name, l.v, lag, ev.v)
		}
	}
}

// At the table --------------------------------------------------------------------

// attend has p come to the table, play, and go home.
func (p *person) attend() {
	ev := p.ev
	defer p.goHome()
	first := true
	for {
		select {
		case <-ev.done:
			return
		default:
		}
		ev.mu.Lock()
		over, gone, seated, connected, phase := ev.closed != "" || ev.lost, p.gone, p.seated, p.link != nil, ev.phase
		if first && (seated || gone) {
			ev.arriving--
			first = false
		}
		ev.mu.Unlock()
		switch {
		case gone:
			return
		case over:
			p.rest(time.Second)
		case !seated:
			p.takeSeat()
		case !connected:
			if !p.connect() {
				// As the app does: longer each time, and not all at once.
				p.pause(time.Duration(float64(time.Second) * (0.75 + mathrand.Float64()/2) * min(30, math.Exp2(float64(p.tries-1)))))
			}
		case phase == "lobby":
			p.wait()
		case phase == "playing":
			p.play()
		case phase == "finished":
			p.linger()
		default:
			p.rest(time.Second)
		}
	}
}

// goHome leaves the table, however p was connected.
func (p *person) goHome() {
	ev := p.ev
	ev.mu.Lock()
	l, host := p.link, p.lobby != nil && p.lobby.Seats[p.seat].Host
	lobby := ev.phase == "lobby" && p.seated && ev.closed == "" && !ev.broken
	if lobby && l != nil && host {
		// Whoever is still on their way here finds the table gone.
		ev.closed = "cancelled"
		ev.note("%s cancels the table", p.name)
	}
	ev.mu.Unlock()
	if lobby && l != nil {
		// Nobody leaves a lobby lying about.
		if host {
			p.call("cancel a table", "DELETE", "/api/tables/"+ev.slug, nil, nil)
		} else {
			p.leave()
		}
	}
	p.drop()
	for _, l := range p.lost {
		ev.mu.Lock()
		l.listen()
		ev.mu.Unlock()
		l.ws.CloseNow()
	}
	p.reading.Wait()
	p.pass = ""
}

// rest waits for d, or until the table says something.
func (p *person) rest(d time.Duration) (heard bool) {
	select {
	case <-p.wake:
		return true
	case <-time.After(d):
	case <-p.ev.done:
	}
	return false
}

// pause waits for d whatever the table says. It reports whether the
// evening goes on.
func (p *person) pause(d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-p.ev.done:
		return false
	}
}

// takeSeat has p ask for a seat, by the link or by the invite they got.
func (p *person) takeSeat() {
	c, ev := p.c, p.ev
	start := time.Now()
	var t struct {
		Slug, Token string
		Seat        int
	}
	var a answer
	invite, hoped := p.findInvite()
	if hoped && invite == 0 {
		p.rest(500 * time.Millisecond)
		return
	}
	if invite != 0 {
		a = p.call("accept an invite", "POST", fmt.Sprintf("/api/invites/%d/accept", invite), nil, &t)
	} else {
		body := map[string]any{}
		if !p.member && p.pass == "" {
			body["name"] = p.name
		}
		a = p.call("take a seat", "POST", "/api/tables/"+ev.slug+"/join", body, &t)
	}
	again := false
	ev.mu.Lock()
	ev.note("%s asks for a seat: %v (seat %d)", p.name, a, t.Seat)
	switch {
	case a.ok():
		for _, q := range ev.people {
			if q != p && q.seated && q.seat == t.Seat && !c.unsaved(q.sureAt) {
				ev.wrong("%s and %s both have seat %d", p.name, q.name, t.Seat)
			}
		}
		if t.Token != "" {
			p.pass = t.Token
		}
		if p.seat < 0 {
			c.satDown(p)
		}
		p.seated, p.seat, p.sureAt = true, t.Seat, start
	case a.code == "started" || a.code == "full":
		// They are too late.
		if a.code == "full" {
			c.did("found the table full")
		}
		p.gone = true
	case a.status == 404:
		// A table with nobody but guests goes with its server.
		if ev.closed == "" && !c.unsaved(ev.began) {
			ev.wrong("%s asked for a seat, but was told %v", p.name, a)
		}
		ev.closed = "not_found"
	case a.status == 429:
		p.gone = true
	case a.status != 0 && a.status < 500 && !c.excused(start):
		ev.wrong("%s couldn't have a seat: %v", p.name, a)
	default:
		again = true
		// If they were let in and only the answer got lost, the invite is
		// used up. The link gets them back to their seat.
		p.answered = p.answered || invite != 0
	}
	ev.mu.Unlock()
	if again {
		p.pause(between(500*time.Millisecond, 3*time.Second))
	}
}

// findInvite looks for an invite to the table, for a friend of its host.
// hoped is true if they should wait for one, as they were or will be sent
// one.
func (p *person) findInvite() (id int64, hoped bool) {
	c, ev := p.c, p.ev
	host := ev.people[0]
	if ev.rematch || p.answered || !p.member || p.seat >= 0 || !host.member || !p.friends[host.id] || time.Since(ev.began) > 10*time.Second {
		return 0, false
	}
	ev.mu.Lock()
	at := ev.invites[p.id]
	ev.mu.Unlock()
	if at.IsZero() {
		return 0, true
	}
	if p.app != nil {
		if after, ok := p.app.expect("invites", at); !ok && !c.excused(at) {
			ev.problem("%s was invited, but their app never heard of it", p.name)
		} else if after > 0 && p.steady() && !c.excused(at) {
			c.took("an invite reaches the friend", after)
		}
	}
	var invites []struct {
		ID    int64
		Table string
	}
	start := time.Now()
	a := p.call("look at invites", "GET", "/api/invites", nil, &invites)
	for _, i := range invites {
		if i.Table == ev.slug {
			return i.ID, true
		}
	}
	ev.mu.Lock()
	defer ev.mu.Unlock()
	if a.ok() && ev.phase == "lobby" && ev.closed == "" && !c.excused(start) {
		ev.wrong("%s was invited to %s, but has no invite", p.name, ev.slug)
	}
	return 0, false
}

// leave gives up p's seat before the start.
func (p *person) leave() {
	ev := p.ev
	ev.mu.Lock()
	p.seated = false
	ev.note("%s leaves the lobby", p.name)
	ev.mu.Unlock()
	start := time.Now()
	a := p.call("leave a lobby", "POST", "/api/tables/"+ev.slug+"/leave", nil, nil)
	if !a.ok() && !p.c.excused(start) && !slices.Contains([]string{"started", "not_found", "not_seated"}, a.code) {
		ev.problem("%s couldn't leave the lobby: %v", p.name, a)
	}
	ev.mu.Lock()
	if a.code == "started" {
		p.seated = true
	}
	ev.mu.Unlock()
}

// wait is what p does in the lobby.
func (p *person) wait() {
	ev := p.ev
	ev.mu.Lock()
	lobby := p.lobby
	if lobby == nil || p.seat < 0 || p.seat >= len(lobby.Seats) {
		ev.mu.Unlock()
		p.rest(time.Second)
		return
	}
	me := lobby.Seats[p.seat]
	waited := time.Since(ev.began)
	here := ev.arriving <= 0
	ev.mu.Unlock()
	switch {
	case me.Host:
		p.host(*lobby, waited, here)
	case !me.Ready:
		p.rest(between(100*time.Millisecond, p.c.Think))
		p.granted(judge.Request{Type: "ready"}, "started")
	case chance(3):
		p.leave()
		p.rest(time.Second)
	case chance(3):
		p.granted(judge.Request{Type: "unready"}, "started")
	default:
		p.rest(2 * time.Second)
	}
}

// host is what p does in a lobby of their own.
func (p *person) host(lobby judge.Message, waited time.Duration, here bool) {
	ev := p.ev
	if p.member && !ev.rematch && p.invite() {
		return
	}
	missing := slices.IndexFunc(lobby.Seats, func(s judge.Seat) bool {
		return s.Kind != "open" && !s.Host && !s.Ready && !s.Connected
	})
	switch {
	case lobby.CanStart && (here || waited > 8*time.Second):
		if chance(50) {
			// Someone may have sat down or got up just now.
			p.granted(judge.Request{Type: "start"}, "started", "not_ready")
			return
		}
		start := time.Now()
		a := p.call("start a game", "POST", "/api/tables/"+ev.slug+"/start", nil, nil)
		if !a.ok() && !p.c.excused(start) && !slices.Contains([]string{"started", "not_ready", "not_found"}, a.code) {
			ev.problem("%s couldn't start the game: %v", p.name, a)
		}
	case missing >= 0 && waited > 8*time.Second:
		// They aren't coming.
		s := lobby.Seats[missing]
		start := time.Now()
		a := p.call("take back a seat", "POST", "/api/tables/"+ev.slug+"/remove", map[string]any{"seat": s.Seat, "name": s.Name}, nil)
		ev.mu.Lock()
		ev.note("%s takes back seat %d from %s: %v", p.name, s.Seat, s.Name, a)
		if !a.ok() && !p.c.excused(start) && !slices.Contains([]string{"started", "seat_changed", "not_found"}, a.code) {
			ev.wrong("%s couldn't take back the seat of %s: %v", p.name, s.Name, a)
		}
		for _, q := range ev.people {
			if a.ok() && q.name == s.Name {
				q.seated = false
			}
		}
		ev.mu.Unlock()
		p.rest(200 * time.Millisecond)
	case lobby.OpenSeats > 0 && waited > 8*time.Second && !strings.Contains(string(lobby.Setup), `"fillWithBots":true`):
		// Some seats are left over, so bots will have to do.
		setup := ev.setup
		setup.FillWithBots = true
		start := time.Now()
		a := p.call("change the setup", "PATCH", "/api/tables/"+ev.slug, map[string]any{"setup": setup}, nil)
		if !a.ok() && !p.c.excused(start) && !slices.Contains([]string{"started", "not_found"}, a.code) {
			ev.problem("%s couldn't let bots play: %v", p.name, a)
		}
		p.rest(200 * time.Millisecond)
	default:
		p.rest(time.Second)
	}
}

// invite has a host invite their friends, once, and reports whether they
// had any to invite.
func (p *person) invite() bool {
	ev := p.ev
	var ids []int64
	ev.mu.Lock()
	for _, q := range ev.people {
		if q.member && p.friends[q.id] && ev.invites[q.id].IsZero() && q.seat < 0 && time.Since(ev.began) < 5*time.Second {
			ids = append(ids, q.id)
		}
	}
	ev.mu.Unlock()
	if len(ids) == 0 {
		return false
	}
	start := time.Now()
	a := p.call("invite friends", "POST", "/api/tables/"+ev.slug+"/invites", map[string]any{"userIds": ids}, nil)
	ev.mu.Lock()
	defer ev.mu.Unlock()
	ev.note("%s invites %v: %v", p.name, ids, a)
	switch {
	case a.ok():
		for _, id := range ids {
			ev.invites[id] = start
		}
	case a.status != 0 && a.status < 500 && a.code != "started" && !p.c.excused(start):
		ev.wrong("%s couldn't invite their friends: %v", p.name, a)
	}
	return a.ok()
}

// play is what p does while the game is on.
func (p *person) play() {
	ev := p.ev
	ev.mu.Lock()
	st, hurry := p.state, ev.hurry
	out := st != nil && (st.Seats[p.seat].Out || st.Seats[p.seat].Resigned)
	canMove := st != nil && len(st.Legal) > 0
	if hurry && !out {
		p.resigned = true
	}
	ev.mu.Unlock()
	switch {
	case hurry && !out:
		p.granted(judge.Request{Type: "resign"}, "wrong_phase", "not_allowed")
	case hurry:
		p.rest(time.Second)
	case canMove:
		if p.pause(p.think()) {
			p.act()
		}
	case !p.rest(between(time.Second, 5*time.Second)) && chance(30):
		p.act()
	}
}

// act does something p is given to doing.
func (p *person) act() {
	total := 0
	for _, h := range p.kind.does {
		total += h.weight
	}
	n := mathrand.IntN(total)
	for _, h := range p.kind.does {
		if n -= h.weight; n < 0 {
			if h.what != "move" {
				p.c.did("habit: " + h.what)
			}
			h.do(p)
			return
		}
	}
}

// linger is what p does once the game is over.
func (p *person) linger() {
	if !p.asked && chance(40) {
		p.asked = true
		p.pause(between(0, time.Second))
		p.granted(judge.Request{Type: "rematch"})
		return
	}
	p.asked = true
	p.rest(time.Second)
}
