// Package table runs live game tables.
//
// Each table is one goroutine that owns all of its state and handles
// events from a single inbox, one at a time, so a game needs no locks and
// two moves can never race. HTTP handlers and connections talk to a table
// by posting closures to its inbox.
package table

import (
	"context"
	"errors"
	"log/slog"
	mathrand "math/rand/v2"
	"sync/atomic"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Timings.
const (
	// slowMove is how long a player has for each move of a slow game while
	// someone else waits for it. The app says so too: slowPace in format.ts.
	slowMove = 3 * 24 * time.Hour
	// lobbyIdle closes a lobby nobody has touched for this long.
	lobbyIdle = 24 * time.Hour
	// gracePeriod holds a live player's seat after their connection
	// drops. A player who isn't back by then has left the game.
	gracePeriod = time.Minute
	// rematchWindow keeps a finished live table around for a rematch.
	rematchWindow = 5 * time.Minute
	// resultWindow keeps a finished slow game for a week, so players who
	// were away still see how it ended.
	resultWindow = 7 * 24 * time.Hour
	// botRetry is how long a bot waits to try again after its move
	// couldn't be played, such as when the database was briefly down.
	botRetry = 5 * time.Second
	// liveIdle keeps a live game's row after its last save, in case the
	// server stops and nobody ever comes back to the game.
	liveIdle = 24 * time.Hour
	// saveRetry is how long a table waits to save again after a save that
	// failed.
	saveRetry = 15 * time.Second
	// botDelay paces bot moves so people can follow them.
	botDelay = 700 * time.Millisecond
)

// recentMoveIDs is how many move ids a table remembers to ignore repeats
// sent again after a reconnect.
const recentMoveIDs = 32

type seat struct {
	player   Player
	taken    bool
	bot      bool // a bot sits here from the start
	ready    bool
	joinedAt time.Time

	conn      *client
	awaySince time.Time // when a live player dropped out; zero if present
	botPlays  bool      // a bot plays for a resigned player
	resigned  bool
	dropped   bool          // left a game that played on without them
	left      time.Duration // time on the clock, for timed games
	// turnV is the version at which this seat's turn began, or at which
	// it last moved. A move made on an older view is stale.
	turnV int64
	// turnAt is the time turnV was set, for a slow game's time limit.
	turnAt time.Time
}

func (s *seat) botControlled() bool { return s.bot || s.botPlays }

func (s *seat) kind() string {
	switch {
	case !s.taken:
		return "open"
	case s.bot:
		return "bot"
	case s.player.IsMember():
		return "member"
	default:
		return "guest"
	}
}

// Table is one running table. Its exported methods are safe to call from
// any goroutine.
type Table struct {
	slug   string
	engine game.Engine
	info   game.Info
	reg    *Registry
	log    *slog.Logger

	inbox chan func()
	done  chan struct{} // closed when the goroutine has exited

	// Everything below belongs to the table goroutine.
	setup     Setup
	host      Player
	phase     Phase
	version   int64
	seats     []seat
	game      game.Game
	src       *mathrand.ChaCha8 // kept to save the generator's state
	rng       *mathrand.Rand
	lastMove  *LastMove
	result    *game.Result
	moveIDs   []string
	moving    []int     // the seats to move as of the last change
	turnStart time.Time // when the running clocks last started
	botDue    time.Time
	draw      drawOffer
	idleSince time.Time // last lobby change
	endedAt   time.Time
	rematch   string // the rematch table's slug, once someone asks
	timer     *time.Timer

	// emptySince is when the last connection went; zero while anyone is
	// connected.
	emptySince time.Time
	stored     bool // the table has a database row
	// saveDue is when to save again without a change: soon after a save
	// that failed, and now and then during a live game, so that its row
	// doesn't expire. seatsBehind says that a save of the seats failed,
	// not only one of the game.
	saveDue     time.Time
	seatsBehind atomic.Bool // set by the table, read by the registry too
	asleep      bool        // the table stopped but keeps its row, to be reloaded
}

type drawOffer struct {
	from     int // -1 when no draw is on offer
	accepted map[int]bool
}

func newTable(reg *Registry, slug string, engine game.Engine, setup Setup, host Player) *Table {
	src := mathrand.NewChaCha8(reg.seed())
	now := time.Now()
	t := &Table{
		slug:       slug,
		engine:     engine,
		info:       engine.Info(),
		reg:        reg,
		log:        reg.log.With("table", slug),
		inbox:      make(chan func(), 64),
		done:       make(chan struct{}),
		setup:      setup,
		host:       host,
		phase:      PhaseLobby,
		seats:      make([]seat, setup.Players),
		src:        src,
		rng:        mathrand.New(src),
		draw:       drawOffer{from: -1},
		idleSince:  now,
		emptySince: now,
		timer:      time.NewTimer(time.Hour),
	}
	t.timer.Stop()
	return t
}

// Slug is the table's link name, e.g. rosy-wren-51.
func (t *Table) Slug() string { return t.slug }

// Game is the id of the game played at the table.
func (t *Table) Game() string { return t.info.ID }

// run is the table goroutine.
func (t *Table) run() {
	defer close(t.done)
	defer t.reg.remove(t)
	defer t.timer.Stop()
	for t.phase != PhaseClosed {
		t.step()
	}
}

// step waits for the table's next event and handles it. A panic, which
// takes a bug in a game's rules or in this package, stops this table and
// leaves the others running.
func (t *Table) step() {
	defer func() {
		if v := recover(); v != nil {
			t.crashed(v)
		}
	}()
	t.schedule()
	select {
	case fn := <-t.inbox:
		fn()
	case <-t.timer.C:
		t.tick()
	}
}

// do runs fn on the table goroutine and returns its result.
func do[T any](ctx context.Context, t *Table, fn func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	var zero T
	reply := make(chan result, 1)
	select {
	case t.inbox <- func() { v, err := fn(); reply <- result{v, err} }:
	case <-t.done:
		return zero, t.gone()
	case <-ctx.Done():
		return zero, ctx.Err()
	}
	select {
	case r := <-reply:
		return r.v, r.err
	case <-t.done:
		// fn may have been the table's last act.
		select {
		case r := <-reply:
			return r.v, r.err
		default:
			return zero, t.gone()
		}
	}
}

// gone is the error for a request that reached the table after it
// stopped: ErrClosing while the server is stopping, so the client tries
// again after the restart, and otherwise ErrNotFound.
func (t *Table) gone() error {
	if t.reg.isClosing() {
		return ErrClosing
	}
	return ErrNotFound
}

func (t *Table) call(ctx context.Context, fn func() error) error {
	_, err := do(ctx, t, func() (struct{}, error) { return struct{}{}, fn() })
	return err
}

// post queues fn for the table goroutine without waiting for it. It
// reports false if the table has already shut down.
func (t *Table) post(fn func()) bool {
	select {
	case t.inbox <- fn:
		return true
	case <-t.done:
		return false
	}
}

// schedule arms the table's single timer for its earliest deadline.
func (t *Table) schedule() {
	t.timer.Stop()
	if next, ok := t.nextDeadline(); ok {
		t.timer.Reset(max(time.Until(next), 0))
	}
}

func (t *Table) nextDeadline() (time.Time, bool) {
	var next time.Time
	consider := func(at time.Time) {
		if !at.IsZero() && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	switch t.phase {
	case PhaseLobby:
		consider(t.idleSince.Add(lobbyIdle))
	case PhasePlaying:
		consider(t.botDue)
		for _, i := range t.runningClocks() {
			consider(t.turnStart.Add(t.seats[i].left))
		}
		for i := range t.seats {
			if t.inGrace(i) && t.anyoneConnected() {
				consider(t.seats[i].awaySince.Add(gracePeriod))
			}
		}
		if t.setup.Pace == PaceLive && !t.emptySince.IsZero() {
			consider(t.emptySince.Add(abandonAfter))
		}
		for i := range t.seats {
			consider(t.moveBy(i))
		}
	case PhaseFinished:
		consider(t.closesAt())
	}
	if t.canSleep() {
		consider(t.emptySince.Add(sleepAfter))
	}
	consider(t.saveDue)
	return next, !next.IsZero()
}

// canSleep reports whether the table is a slow game nobody is connected
// to, which can be unloaded until someone comes back.
func (t *Table) canSleep() bool {
	return t.setup.Pace == PaceSlow && !t.emptySince.IsZero() && t.reg.store != nil
}

// keepFinished is how long a finished table stays.
func (t *Table) keepFinished() time.Duration {
	if t.setup.Pace == PaceSlow {
		return resultWindow
	}
	return rematchWindow
}

// closesAt is when a finished table closes. One whose end the database has
// yet to hear of waits for it, for up to a day: closed any sooner, it would
// be stored as still being played, and count for nobody.
func (t *Table) closesAt() time.Time {
	at := t.endedAt.Add(t.keepFinished())
	if !t.saveDue.IsZero() {
		at = at.Add(liveIdle)
	}
	return at
}

// expiresAt is when a stored table may be deleted if nothing happens: a
// lobby a day after its last change, a finished game when its window
// ends, and a live game a day after its last save. A slow game being
// played doesn't expire.
func (t *Table) expiresAt() *time.Time {
	var at time.Time
	switch t.phase {
	case PhaseLobby:
		at = t.idleSince.Add(lobbyIdle)
	case PhaseFinished:
		at = t.endedAt.Add(t.keepFinished())
	default:
		if t.setup.Pace == PaceSlow {
			return nil
		}
		at = time.Now().Add(liveIdle)
	}
	return &at
}

// tick handles whatever deadlines have passed.
func (t *Table) tick() {
	now := time.Now()
	if t.canSleep() && !now.Before(t.emptySince.Add(sleepAfter)) {
		t.sleep()
		return
	}
	if !t.saveDue.IsZero() && !now.Before(t.saveDue) {
		t.trySave(false)
	}
	switch t.phase {
	case PhaseLobby:
		if !now.Before(t.idleSince.Add(lobbyIdle)) {
			t.close("expired")
		}
	case PhasePlaying:
		if t.setup.Pace == PaceLive && !t.emptySince.IsZero() && !now.Before(t.emptySince.Add(abandonAfter)) {
			t.close("abandoned")
			return
		}
		for _, i := range t.runningClocks() {
			if t.timeLeft(i, now) <= 0 {
				t.forfeit(i, "timeout")
				return
			}
		}
		if i := t.lateSeat(now); i >= 0 {
			t.tooLate(i)
			return
		}
		// Someone has to be there to play on or take the win; a table
		// everyone has left waits to be abandoned instead.
		for i := range t.seats {
			if t.phase == PhasePlaying && t.graceRanOut(i, now) {
				t.graceOver(i)
			}
		}
		if t.phase == PhasePlaying && !t.botDue.IsZero() && !now.Before(t.botDue) {
			t.playBot()
		}
	case PhaseFinished:
		if !now.Before(t.closesAt()) {
			t.close("ended")
		}
	}
}

// close ends the table for good: its row is deleted, every connection is
// closed, and the goroutine exits after the current event.
func (t *Table) close(reason string) {
	if t.stored {
		ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
		if err := t.reg.store.DeleteTable(ctx, t.slug); err != nil {
			t.log.Error("delete table", "err", err)
		}
		cancel()
		t.stored = false
	}
	t.phase = PhaseClosed
	for i := range t.seats {
		t.hangUp(i, reason, true)
	}
}

// Lobby -----------------------------------------------------------------

func (t *Table) seatOf(p Player) int {
	for i := range t.seats {
		if s := &t.seats[i]; s.taken && !s.bot && s.player.Is(p) {
			return i
		}
	}
	return -1
}

func (t *Table) isHost(p Player) bool { return t.host.Is(p) }

// Join seats p at seat want, or at the first open seat if want is -1. A
// player who is already seated keeps their seat.
func (t *Table) Join(ctx context.Context, p Player, want int) (int, error) {
	return do(ctx, t, func() (int, error) { return t.join(p, want) })
}

func (t *Table) join(p Player, want int) (int, error) {
	if i := t.seatOf(p); i >= 0 {
		return i, nil
	}
	if t.phase != PhaseLobby {
		return -1, ErrStarted
	}
	if t.setup.Pace == PaceSlow && !p.IsMember() {
		return -1, ErrMembersOnly
	}
	if want < 0 {
		for i := range t.seats {
			if !t.seats[i].taken {
				want = i
				break
			}
		}
		if want < 0 {
			return -1, ErrFull
		}
	} else if want >= len(t.seats) {
		return -1, invalidf("There is no seat %d.", want+1)
	} else if t.seats[want].taken {
		return -1, ErrSeatTaken
	}
	t.seats[want] = seat{player: p, taken: true, joinedAt: time.Now()}
	t.lobbyChanged()
	return want, nil
}

// Leave gives up p's seat before the start.
func (t *Table) Leave(ctx context.Context, p Player) error {
	return t.call(ctx, func() error {
		i := t.seatOf(p)
		switch {
		case i < 0:
			return ErrNotSeated
		case t.phase != PhaseLobby:
			return ErrStarted
		case t.isHost(p):
			return ErrHostLeaving
		}
		t.vacate(i, "left")
		return nil
	})
}

// Remove takes another player's seat back before the start, for a host
// whose game waits for someone who isn't coming: a rematch seats everyone
// from the last game, there or not. The player may join again from the
// link. name is the player the host means, as the seat may have changed
// hands since the host saw it.
func (t *Table) Remove(ctx context.Context, by Player, i int, name string) error {
	return t.call(ctx, func() error {
		switch {
		case !t.isHost(by):
			return ErrNotHost
		case t.phase != PhaseLobby:
			return ErrStarted
		case i < 0 || i >= len(t.seats) || !t.seats[i].taken || t.seats[i].player.Name != name:
			return ErrSeatChanged
		case t.isHost(t.seats[i].player):
			return ErrHostLeaving
		}
		t.vacate(i, "removed")
		return nil
	})
}

// vacate empties seat i of a lobby, telling whoever sat there why.
func (t *Table) vacate(i int, reason string) {
	t.hangUp(i, reason, true)
	t.seats[i] = seat{}
	t.lobbyChanged()
}

// Configure changes the setup before the start. Everyone must then say
// they are ready again.
func (t *Table) Configure(ctx context.Context, by Player, setup Setup) error {
	return t.call(ctx, func() error {
		switch {
		case !t.isHost(by):
			return ErrNotHost
		case t.phase != PhaseLobby:
			return ErrStarted
		}
		setup, err := setup.normalize(t.info, t.host)
		if err != nil {
			return err
		}
		for i := range t.seats {
			s := &t.seats[i]
			if s.taken && i >= setup.Players {
				return invalidf("Seat %d is taken, so the table needs at least %d seats.", i+1, i+1)
			}
			if s.taken && setup.Pace == PaceSlow && !s.player.IsMember() {
				return ErrMembersOnly
			}
		}
		seats := make([]seat, setup.Players)
		copy(seats, t.seats)
		for i := range seats {
			if !t.isHost(seats[i].player) {
				seats[i].ready = false
			}
		}
		t.seats, t.setup = seats, setup
		t.lobbyChanged()
		return nil
	})
}

func (t *Table) setReady(i int, ready bool) error {
	if t.phase != PhaseLobby {
		return ErrStarted
	}
	t.seats[i].ready = ready
	t.lobbyChanged()
	return nil
}

func (t *Table) canStart() bool {
	for i := range t.seats {
		s := &t.seats[i]
		if !s.taken && !t.setup.FillWithBots {
			return false
		}
		if s.taken && !s.ready && !t.isHost(s.player) {
			return false
		}
	}
	return true
}

// Start begins the game. Only the host may start it, once every seat is
// filled (or will be by bots) and everyone else is ready.
func (t *Table) Start(ctx context.Context, by Player) error {
	return t.call(ctx, func() error { return t.start(by) })
}

func (t *Table) start(by Player) error {
	switch {
	case t.phase != PhaseLobby:
		return ErrStarted
	case !t.isHost(by):
		return ErrNotHost
	case !t.canStart():
		return ErrNotReady
	}
	g, err := t.engine.New(len(t.seats), t.setup.Options, t.rng)
	if err != nil {
		return err
	}
	now := time.Now()
	t.game = g
	t.phase = PhasePlaying
	t.turnStart = now
	if !t.anyoneConnected() {
		t.emptySince = now // the abandonment clock starts with the game
	}
	for i := range t.seats {
		s := &t.seats[i]
		if !s.taken {
			*s = seat{player: Player{Name: botNames[i%len(botNames)]}, taken: true, bot: true, ready: true, joinedAt: now}
		}
		if t.setup.Clock != nil {
			s.left = time.Duration(t.setup.Clock.Initial) * time.Second
		}
		if !s.bot && s.conn == nil && t.setup.Pace == PaceLive {
			s.awaySince = now
		}
	}
	t.version++
	t.noteTurns(-1)
	t.trySave(true)
	t.broadcastState()
	t.planBot()
	return nil
}

// botNames has a name for each seat of the biggest table (Poker's eight),
// so no two bots at a table share one.
var botNames = []string{"Pip", "Juniper", "Moss", "Wren", "Clover", "Basil", "Hazel", "Fern"}

// Cancel closes the table before the start.
func (t *Table) Cancel(ctx context.Context, by Player) error {
	return t.call(ctx, func() error {
		switch {
		case !t.isHost(by):
			return ErrNotHost
		case t.phase != PhaseLobby:
			return ErrStarted
		}
		t.close("cancelled")
		return nil
	})
}

// lobbyChanged bumps the version, saves a member table and sends everyone
// the new lobby.
func (t *Table) lobbyChanged() {
	t.version++
	t.idleSince = time.Now()
	t.trySave(true)
	t.sendAll(t.lobbyMsg())
}

func (t *Table) openSeats() int {
	n := 0
	for i := range t.seats {
		if !t.seats[i].taken {
			n++
		}
	}
	return n
}

// Summary describes a table, as the join page and the Your games list
// show it.
type Summary struct {
	Slug      string     `json:"slug"`
	Game      string     `json:"game"`
	Phase     Phase      `json:"phase"`
	Setup     Setup      `json:"setup"`
	Seats     []SeatInfo `json:"seats"`
	OpenSeats int        `json:"openSeats"`
	V         int64      `json:"v"`
	ToMove    []int      `json:"toMove,omitempty"`
	// MoveBy is as in stateMsg.
	MoveBy *time.Time `json:"moveBy,omitempty"`
	// YourSeat is the viewer's seat, if they have one.
	YourSeat *int `json:"yourSeat,omitempty"`
}

// Summary describes the table as viewer sees it.
func (t *Table) Summary(ctx context.Context, viewer Player) (Summary, error) {
	return do(ctx, t, func() (Summary, error) { return t.summary(viewer), nil })
}

func (t *Table) summary(viewer Player) Summary {
	i := t.seatOf(viewer)
	s := Summary{
		Slug:      t.slug,
		Game:      t.info.ID,
		Phase:     t.phase,
		Setup:     t.setup,
		Seats:     t.seatInfos(),
		OpenSeats: t.openSeats(),
		V:         t.version,
	}
	if t.phase == PhasePlaying {
		s.ToMove = game.ToMoveFor(t.game, i)
	}
	if i >= 0 {
		s.YourSeat = &i
	}
	s.MoveBy = t.moveByFor(i)
	return s
}

func (t *Table) seatInfos() []SeatInfo {
	out := make([]SeatInfo, len(t.seats))
	for i := range t.seats {
		s := &t.seats[i]
		out[i] = SeatInfo{
			Seat:       i,
			Kind:       s.kind(),
			Name:       s.player.Name,
			Handle:     s.player.Handle,
			UserID:     s.player.UserID,
			Colour:     s.player.Colour,
			Host:       s.taken && t.isHost(s.player),
			Ready:      s.ready,
			Connected:  s.conn != nil || s.bot,
			BotPlaying: s.botPlays,
			Resigned:   s.resigned,
			Out:        s.dropped,
		}
	}
	return out
}

func (t *Table) lobbyMsg() lobbyMsg {
	return lobbyMsg{
		Type:      "lobby",
		V:         t.version,
		Setup:     t.setup,
		Seats:     t.seatInfos(),
		OpenSeats: t.openSeats(),
		CanStart:  t.canStart(),
	}
}

// Connections ------------------------------------------------------------

// setConn changes seat i's connection. All changes go through here so
// presence stays in step.
func (t *Table) setConn(i int, c *client) {
	s := &t.seats[i]
	if p := t.reg.presence; p != nil && s.player.IsMember() && (s.conn != nil || c != nil) {
		if c != nil {
			p.Connected(s.player.UserID, t.slug, t.info.ID)
		} else {
			p.Disconnected(s.player.UserID, t.slug)
		}
	}
	s.conn = c
	// However the last connection goes, the table is empty from now: the
	// grace periods of players away stop until someone is back.
	if c == nil && t.emptySince.IsZero() && !t.anyoneConnected() {
		t.emptySince = time.Now()
	}
}

// hangUp drops seat i's connection, if it has one. A final hang-up tells
// the client first, so it does not try to reconnect.
func (t *Table) hangUp(i int, reason string, final bool) {
	c := t.seats[i].conn
	if c == nil {
		return
	}
	if final {
		c.send(closedMsg{Type: "closed", Reason: reason})
	}
	c.close(reason)
	t.setConn(i, nil)
}

// attach makes c the connection for its player's seat, replacing any
// earlier one, and sends it the full state.
func (t *Table) attach(c *client, ref string) error {
	i := t.seatOf(c.player)
	if i < 0 {
		return ErrNotSeated
	}
	s := &t.seats[i]
	if old := s.conn; old != nil {
		old.send(newError("", "This table was opened somewhere else."))
		old.close("replaced")
	}
	c.seat = i
	if !t.anyoneConnected() {
		t.resumeGrace()
	}
	t.setConn(i, c)
	s.awaySince = time.Time{}
	t.emptySince = time.Time{}
	tookBack := s.botPlays && !s.resigned
	if tookBack {
		t.chargeClocks(time.Now()) // the seat's clock starts again from now
		s.botPlays = false
		t.version++
		t.trySave(false)
	}

	t.sendFull(c, ref)
	t.sendOthers(i, presenceMsg{Type: "presence", Seat: i, Connected: true})
	if tookBack {
		t.broadcastState()
	}
	t.planBot() // bots wait while nobody is watching
	return nil
}

// resumeGrace restarts the grace period of every player still away from
// where it stopped. It runs when someone comes back to a table everyone
// had left: grace only counts while someone is there, so the time the
// table was empty is not charged to anyone, and no one gets the time
// back that had already run out.
func (t *Table) resumeGrace() {
	if t.phase != PhasePlaying || t.emptySince.IsZero() {
		return
	}
	paused := time.Since(t.emptySince)
	for j := range t.seats {
		if t.inGrace(j) {
			t.seats[j].awaySince = t.seats[j].awaySince.Add(paused)
		}
	}
}

// detach notes that c has gone. In a live game the seat is held for the
// grace period.
func (t *Table) detach(c *client) {
	c.close("gone")
	if c.seat < 0 || t.seats[c.seat].conn != c {
		return // replaced already
	}
	t.setConn(c.seat, nil)
	s := &t.seats[c.seat]
	if t.phase == PhaseLobby && s.ready && !t.isHost(s.player) {
		s.ready = false
		t.lobbyChanged()
		return
	}
	msg := presenceMsg{Type: "presence", Seat: c.seat}
	if t.phase == PhasePlaying && t.setup.Pace == PaceLive && !s.botPlays && !s.dropped {
		s.awaySince = time.Now()
		until := s.awaySince.Add(gracePeriod)
		msg.HeldUntil = &until
	}
	t.sendAll(msg)
}

// sendFull sends c everything it needs to draw the table from scratch.
func (t *Table) sendFull(c *client, ref string) {
	c.send(welcomeMsg{
		Type:       "welcome",
		Ref:        ref,
		V:          t.version,
		Slug:       t.slug,
		Game:       t.info.ID,
		Seat:       c.seat,
		Host:       t.isHost(c.player),
		Phase:      t.phase,
		ServerTime: time.Now(),
	})
	if t.phase == PhaseLobby {
		c.send(t.lobbyMsg())
		return
	}
	c.send(t.stateFor(c.seat))
	// Tell the newcomer how long each seat that dropped out is held for.
	for j := range t.seats {
		if j != c.seat && t.phase == PhasePlaying && t.inGrace(j) {
			until := t.seats[j].awaySince.Add(gracePeriod)
			c.send(presenceMsg{Type: "presence", Seat: j, HeldUntil: &until})
		}
	}
	if t.draw.from >= 0 {
		c.send(offerMsg{Type: "offer", Kind: "draw", Status: "open", From: t.draw.from})
	}
	if t.phase == PhaseFinished {
		c.send(gameOverMsg{Type: "game-over", V: t.version, Result: t.result, Rematch: true})
		if t.rematch != "" {
			c.send(t.rematchOffer(c.seat, c.player))
		}
	}
}

func (t *Table) anyoneConnected() bool {
	for i := range t.seats {
		if t.seats[i].conn != nil {
			return true
		}
	}
	return false
}

func (t *Table) sendAll(msg any) {
	for i := range t.seats {
		if c := t.seats[i].conn; c != nil {
			c.send(msg)
		}
	}
}

func (t *Table) sendOthers(except int, msg any) {
	for i := range t.seats {
		if c := t.seats[i].conn; c != nil && i != except {
			c.send(msg)
		}
	}
}

// reply answers a request with ack, or reject and the reason.
func (t *Table) reply(c *client, ref string, err error) {
	if err == nil {
		c.send(ackMsg{Type: "ack", Ref: ref, V: t.version})
		return
	}
	var e *Error
	if !errors.As(err, &e) {
		t.log.Error("request failed", "err", err)
		e = &Error{Code: "internal", Message: "Something went wrong on our side."}
	}
	c.send(rejectMsg{Type: "reject", Ref: ref, V: t.version, Reason: e.Code, Message: e.Message})
	if e == ErrStale && t.phase != PhaseLobby {
		c.send(t.stateFor(c.seat))
	}
}
