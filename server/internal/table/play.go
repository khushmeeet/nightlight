package table

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/game"
)

// handle acts on one message from a connected player.
func (t *Table) handle(c *client, m inMsg) {
	if c.closed || t.seats[c.seat].conn != c {
		return // a replaced connection's last words
	}
	switch m.Type {
	case msgPing:
		c.send(pongMsg{Type: "pong"})
	case msgSync:
		t.sendFull(c, m.Ref)
	case msgReady, msgUnready:
		t.reply(c, m.Ref, t.setReady(c.seat, m.Type == msgReady))
	case msgStart:
		t.reply(c, m.Ref, t.start(c.player))
	case msgMove:
		t.move(c, m)
	case msgResign:
		t.reply(c, m.Ref, t.resign(c.seat))
	case msgOfferDraw:
		t.reply(c, m.Ref, t.offerDraw(c.seat))
	case msgAnswerDraw:
		t.reply(c, m.Ref, t.answerDraw(c.seat, m.Accept))
	case msgRematch:
		t.reply(c, m.Ref, t.requestRematch(c.seat))
	default:
		c.send(rejectMsg{Type: "reject", Ref: m.Ref, V: t.version, Reason: "bad_message", Message: "Unknown message type."})
	}
}

func (t *Table) move(c *client, m inMsg) {
	switch {
	case t.phase != PhasePlaying:
		t.reply(c, m.Ref, ErrWrongPhase)
	case m.MoveID != "" && slices.Contains(t.moveIDs, m.MoveID):
		// Sent again after a reconnect; it was applied the first time.
		t.reply(c, m.Ref, nil)
	case m.V > t.version || m.V < t.seats[c.seat].turnV:
		// Only changes since this seat's turn began make a move stale, so
		// players who move at once, such as passing cards in Hearts, don't
		// knock each other's moves out.
		t.reply(c, m.Ref, ErrStale)
	case t.seats[c.seat].botControlled():
		t.reply(c, m.Ref, ErrNotYourTurn)
	default:
		if m.MoveID != "" {
			// Noted before the move is saved, so that it is saved with
			// it: after a crash, an app sending the move again is told it
			// was played.
			t.moveIDs = append(t.moveIDs, m.MoveID)
		}
		err := t.play(c.seat, m.Move)
		if m.MoveID != "" {
			if err != nil {
				t.moveIDs = t.moveIDs[:len(t.moveIDs)-1]
			} else if len(t.moveIDs) > recentMoveIDs {
				t.moveIDs = t.moveIDs[1:]
			}
		}
		t.reply(c, m.Ref, err)
	}
}

// play applies a move for seat, saves it and tells everyone. For a member
// table the move is stored before anyone hears of it; if that fails, the
// move is undone and refused.
func (t *Table) play(seat int, move string) error {
	if !slices.Contains(t.game.ToMove(), seat) {
		return ErrNotYourTurn
	}
	var before json.RawMessage
	if t.reg.store != nil && t.hasMember() {
		var err error
		if before, err = t.snapshot(); err != nil {
			return err
		}
	}
	t.chargeClocks(time.Now())
	for _, i := range t.runningClocks() {
		if t.seats[i].left <= 0 {
			// The clock ran out before the timer fired.
			t.forfeit(i, "timeout")
			return ErrWrongPhase
		}
	}
	if i := t.lateSeat(time.Now()); i >= 0 {
		t.tooLate(i) // before the timer fired, as above
		return ErrWrongPhase
	}
	hidden := game.HidesTurns(t.game)
	if err := t.game.Apply(seat, move, t.rng); err != nil {
		if errors.Is(err, game.ErrIllegal) {
			return ErrIllegal
		}
		return err
	}
	if c := t.setup.Clock; c != nil {
		t.seats[seat].left += time.Duration(c.Increment) * time.Second
	}
	draw := t.draw
	t.draw = drawOffer{from: -1}
	t.version++
	t.lastMove = &LastMove{Seat: seat, Move: move, V: t.version, Hidden: hidden}
	t.noteTurns(seat)
	// The move that ends the game and the end itself are saved together,
	// so a crash can't leave a game that is over but still being played.
	res := t.game.Result()
	if res != nil {
		t.end(res)
	}
	if err := t.save(res != nil); err != nil {
		t.log.Error("save move", "seat", seat, "move", move, "err", err)
		if before != nil {
			if err := t.restore(before); err != nil {
				t.log.Error("undo unsaved move", "err", err)
			}
			t.draw = draw // not in the snapshot, and still on offer
			// The move may be stored all the same, if only the answer was
			// lost. Store the game without it again soon.
			t.saveDue = time.Now().Add(saveRetry)
		}
		return ErrSaveFailed
	}
	if res != nil {
		t.announceEnd()
		return nil
	}
	t.broadcastState()
	if draw.from >= 0 {
		// A move is an answer too: the offer is off the table.
		t.sendAll(offerMsg{Type: "offer", Kind: "draw", Status: "declined", From: draw.from})
	}
	t.planBot()
	return nil
}

// noteTurns records when each seat's turn began, and at which version: for
// the seat that just moved, and for any that has only now come to move.
// Pass mover -1 when nobody moved.
func (t *Table) noteTurns(mover int) {
	toMove, now := t.game.ToMove(), time.Now()
	for _, i := range toMove {
		if i == mover || !slices.Contains(t.moving, i) {
			t.seats[i].turnV, t.seats[i].turnAt = t.version, now
		}
	}
	if mover >= 0 {
		t.seats[mover].turnV = t.version
	}
	t.moving = toMove
}

// Bots ----------------------------------------------------------------------

// planBot schedules a bot move if a bot is to move. Bots only play while
// someone is connected, so a game nobody is watching never plays itself
// out.
func (t *Table) planBot() {
	t.botDue = time.Time{}
	if t.phase != PhasePlaying || !t.anyoneConnected() {
		return
	}
	for _, i := range t.game.ToMove() {
		if t.seats[i].botControlled() {
			t.botDue = time.Now().Add(botDelay)
			return
		}
	}
}

func (t *Table) playBot() {
	t.botDue = time.Time{}
	for _, i := range t.game.ToMove() {
		if !t.seats[i].botControlled() {
			continue
		}
		start := time.Now()
		move := t.engine.BotMove(t.game, i, t.rng)
		if !t.chargeThinking(i, time.Since(start)) {
			return
		}
		if err := t.play(i, move); err != nil {
			t.log.Error("bot move failed", "seat", i, "move", move, "err", err)
			if errors.Is(err, ErrSaveFailed) && t.phase == PhasePlaying && t.botDue.IsZero() {
				// Try again once the database is back.
				t.botDue = time.Now().Add(botRetry)
			}
		}
		return // play plans the next bot move
	}
}

// Clocks --------------------------------------------------------------------

// runningClocks lists the seats whose clocks are running. A bot's clock
// never runs on its own: the pause that paces its moves costs it nothing,
// and it pays only for its thinking (see chargeThinking). A seat out of
// the game, which a bot plays on for, has no clock at all. Call
// chargeClocks before a seat passes between a player and a bot.
func (t *Table) runningClocks() []int {
	if t.setup.Clock == nil || t.phase != PhasePlaying {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(t.game.ToMove()), func(i int) bool { return t.seats[i].botControlled() })
}

// chargeThinking takes the time a bot spent choosing its move off its
// seat's clock. If that runs the clock out, the seat loses on time and it
// reports false.
func (t *Table) chargeThinking(i int, think time.Duration) bool {
	s := &t.seats[i]
	if t.setup.Clock == nil || s.resigned {
		return true
	}
	if s.left -= think; s.left <= 0 {
		t.forfeit(i, "timeout")
		return false
	}
	return true
}

// chargeClocks takes the time since the clocks last started off every
// running clock.
func (t *Table) chargeClocks(now time.Time) {
	for _, i := range t.runningClocks() {
		t.seats[i].left -= now.Sub(t.turnStart)
	}
	t.turnStart = now
}

func (t *Table) timeLeft(i int, now time.Time) time.Duration {
	left := t.seats[i].left
	if slices.Contains(t.runningClocks(), i) {
		left -= now.Sub(t.turnStart)
	}
	return left
}

// clockFor is the clocks as seat viewer may see them. While turns are
// hidden, the others' seem to stand still, whether they run or not.
func (t *Table) clockFor(viewer int) *clockMsg {
	if t.setup.Clock == nil {
		return nil
	}
	now, hidden := time.Now(), game.HidesTurns(t.game)
	m := &clockMsg{Type: "clock", Left: make([]int64, len(t.seats)), Running: t.runningClocks(), ServerTime: now}
	for i := range t.seats {
		left := t.timeLeft(i, now)
		if hidden && i != viewer {
			left = t.seats[i].left
		}
		m.Left[i] = max(left, 0).Milliseconds()
	}
	if hidden {
		m.Running = slices.DeleteFunc(m.Running, func(i int) bool { return i != viewer })
	}
	if m.Running == nil {
		m.Running = []int{}
	}
	return m
}

// Slow games ----------------------------------------------------------------

// moveBy is when the time seat i has for its move in a slow game runs out,
// or zero if it has no limit: it isn't to move, or nobody else is waiting,
// as in a game against bots.
func (t *Table) moveBy(i int) time.Time {
	in := func(j int) bool { return t.seats[j].taken && !t.seats[j].botControlled() && !t.seats[j].dropped }
	if t.setup.Pace != PaceSlow || t.phase != PhasePlaying || !in(i) || !slices.Contains(t.game.ToMove(), i) {
		return time.Time{}
	}
	for j := range t.seats {
		if j != i && in(j) {
			return t.seats[i].turnAt.Add(slowMove)
		}
	}
	return time.Time{}
}

// moveByFor is the limit to show the player in seat viewer: their own if
// they are to move, or else the first of the others' to run out. While
// turns are hidden they aren't told of the others', as that would show
// that a person, and not a bot, is to move.
func (t *Table) moveByFor(viewer int) *time.Time {
	var first time.Time
	hidden := game.HidesTurns(t.game)
	for i := range t.seats {
		by := t.moveBy(i)
		if by.IsZero() {
			continue
		}
		if i == viewer {
			return &by
		}
		if !hidden && (first.IsZero() || by.Before(first)) {
			first = by
		}
	}
	if first.IsZero() {
		return nil
	}
	return &first
}

// late reports whether seat i has run out of time for its move in a slow
// game.
func (t *Table) late(i int, now time.Time) bool {
	by := t.moveBy(i)
	return !by.IsZero() && !now.Before(by)
}

// lateSeat is the seat that ran out of time first, or -1 if none has.
func (t *Table) lateSeat(now time.Time) int {
	first := -1
	for i := range t.seats {
		if t.late(i, now) && (first < 0 || t.moveBy(i).Before(t.moveBy(first))) {
			first = i
		}
	}
	return first
}

// tooLate takes a player who ran out of time out of a slow game. It ends
// as when a clock runs out, but if it plays on without them they are shown
// as gone rather than resigned.
func (t *Table) tooLate(i int) { t.lose(i, "timeout") }

// Leaving a game early ------------------------------------------------------

// inGrace reports whether seat i is a live player whose connection dropped
// and whose seat is still being held.
func (t *Table) inGrace(i int) bool {
	s := &t.seats[i]
	return t.setup.Pace == PaceLive && !s.awaySince.IsZero() && !s.botPlays && !s.dropped
}

// graceOver handles a live player who did not come back in time.
func (t *Table) graceOver(i int) { t.leaveGame(i) }

// leaveGame takes out a player who has left the game for good.
func (t *Table) leaveGame(i int) { t.takeOut(i, "left") }

// takeOut takes seat i out of the game for good, after they left,
// resigned or ran out of time; nobody plays the seat for them. In a team
// game their side loses. Otherwise, while at least two other people are
// still in the game, it plays on without the seat if its rules allow, and
// ends with whoever is ahead winning if not. Once only one person is
// left, they win on their own.
func (t *Table) takeOut(i int, reason string) {
	staying := t.peopleStayingWithout(i)
	var res *game.Result
	_, teams := t.game.(game.Teams)
	switch d, drops := t.game.(game.Dropper); {
	case teams:
		// A player who leaves a partnership loses for their partner too,
		// and the other side wins.
		res = &game.Result{Winners: t.winnersWithout(i)}
	case len(staying) == 1:
		res = &game.Result{Winners: staying}
	case len(staying) == 0:
		// Nobody else is a person: a game against bots, or alone.
		res = &game.Result{Winners: t.winnersWithout(i)}
	case drops:
		t.chargeClocks(time.Now())
		t.seats[i].dropped = true
		if res = d.Drop(i, t.rng); res != nil {
			// The game may have ended on its own terms, as Yacht does
			// when the leaver was the last with boxes to fill.
			t.finish(res)
			return
		}
		t.version++
		t.noteTurns(-1)
		t.trySave(false)
		t.broadcastState()
		t.planBot()
		return
	default:
		res = &game.Result{Winners: t.leaders(staying)}
	}
	res.Reason = reason
	t.finish(res)
}

// leaders lists those of seats who are furthest ahead, for a game that
// must end before it is played out. A game that keeps no score as it
// goes has no leaders.
func (t *Table) leaders(seats []int) []int {
	st, ok := t.game.(game.Standings)
	if !ok {
		return []int{}
	}
	best := st.Standing(seats[0])
	for _, j := range seats[1:] {
		best = max(best, st.Standing(j))
	}
	out := []int{}
	for _, j := range seats {
		if st.Standing(j) == best {
			out = append(out, j)
		}
	}
	return out
}

// peopleStayingWithout lists the people other than seat i still playing
// their own seats, counting those away whose seats are still held. One
// whose time to come back has run out is gone, even if the table has yet
// to take them out: several can run out at once.
func (t *Table) peopleStayingWithout(i int) []int {
	var out []int
	now := time.Now()
	for j := range t.seats {
		if s := &t.seats[j]; j != i && s.taken && !s.botControlled() && !s.dropped && !t.graceRanOut(j, now) && !t.late(j, now) {
			out = append(out, j)
		}
	}
	return out
}

// graceRanOut reports whether seat j is away and its grace period is
// over. Grace only runs while someone is at the table.
func (t *Table) graceRanOut(j int, now time.Time) bool {
	return t.inGrace(j) && t.anyoneConnected() && !now.Before(t.seats[j].awaySince.Add(gracePeriod))
}

// winnersWithout lists the seats still in the game other than seat and
// its partners. Players who resigned don't win, unless nobody else is
// left to.
func (t *Table) winnersWithout(seat int) []int {
	teams, _ := t.game.(game.Teams)
	var in, stayed []int
	for i := range t.seats {
		switch {
		case i == seat, t.seats[i].dropped:
		case teams != nil && teams.Team(i) == teams.Team(seat):
		default:
			in = append(in, i)
			if !t.seats[i].resigned {
				stayed = append(stayed, i)
			}
		}
	}
	if len(stayed) > 0 {
		return stayed
	}
	if in == nil {
		return []int{}
	}
	return in
}

func (t *Table) resign(seat int) error {
	if t.phase != PhasePlaying {
		return ErrWrongPhase
	}
	if t.seats[seat].resigned || t.seats[seat].dropped {
		return ErrNotAllowed // already out of the game
	}
	t.forfeit(seat, "resigned")
	return nil
}

// forfeit takes seat out of the game after a resignation or when its clock
// runs out.
func (t *Table) forfeit(seat int, reason string) {
	t.seats[seat].resigned = true
	t.lose(seat, reason)
}

// lose takes seat out of the game. A timeout draws in games that say so,
// and a game may decide the result itself; otherwise the seat leaves play
// as if its player had left.
func (t *Table) lose(seat int, reason string) {
	var res *game.Result
	if d, ok := t.game.(game.TimeoutDrawer); ok && reason == "timeout" && d.DrawsOnTimeout(seat) {
		res = &game.Result{Winners: []int{}}
	} else if f, ok := t.game.(game.Forfeiter); ok {
		res = f.Forfeit(seat)
	}
	if res == nil {
		t.takeOut(seat, reason)
		return
	}
	res.Reason = reason
	t.finish(res)
}

// Draws ---------------------------------------------------------------------

func (t *Table) offerDraw(seat int) error {
	switch {
	case t.phase != PhasePlaying:
		return ErrWrongPhase
	case !t.info.Draws || t.draw.from >= 0 || t.seats[seat].dropped:
		return ErrNotAllowed
	}
	for i := range t.seats {
		if t.seats[i].botControlled() {
			return ErrNotAllowed // bots don't negotiate
		}
	}
	t.draw = drawOffer{from: seat, accepted: map[int]bool{seat: true}}
	t.sendAll(offerMsg{Type: "offer", Kind: "draw", Status: "open", From: seat})
	return nil
}

func (t *Table) answerDraw(seat int, accept bool) error {
	if t.phase != PhasePlaying || t.draw.from < 0 || t.draw.accepted[seat] || t.seats[seat].dropped {
		return ErrNotAllowed
	}
	from := t.draw.from
	if !accept {
		t.draw = drawOffer{from: -1}
		t.sendAll(offerMsg{Type: "offer", Kind: "draw", Status: "declined", From: from})
		return nil
	}
	t.draw.accepted[seat] = true
	if len(t.draw.accepted) == len(t.seats) {
		t.sendAll(offerMsg{Type: "offer", Kind: "draw", Status: "accepted", From: from})
		t.finish(&game.Result{Winners: []int{}, Reason: "draw"})
	}
	return nil
}

// The end -------------------------------------------------------------------

// finish ends the game with res, saves that and tells everyone.
func (t *Table) finish(res *game.Result) {
	t.end(res)
	t.trySave(true)
	t.announceEnd()
}

// end makes the table a finished one, without saving it or telling anyone.
// It changes only what restore can put back.
func (t *Table) end(res *game.Result) {
	now := time.Now()
	t.chargeClocks(now)
	if res.Winners == nil {
		res.Winners = []int{}
	}
	t.result = res
	t.phase = PhaseFinished
	t.endedAt = now
	t.draw = drawOffer{from: -1}
	t.version++
}

// announceEnd tells everyone how a finished game ended.
func (t *Table) announceEnd() {
	t.botDue = time.Time{}
	t.broadcastState()
	t.sendAll(gameOverMsg{Type: "game-over", V: t.version, Result: t.result, Rematch: true})
}

// requestRematch opens a new table for the same people, the first time
// anyone asks, and points everyone at it. Seats move round by one, so
// whoever went first goes second. The seat of someone who has deleted
// their account is left open.
func (t *Table) requestRematch(from int) error {
	if t.phase != PhaseFinished {
		return ErrWrongPhase
	}
	if t.rematch == "" {
		n := len(t.seats)
		players := make([]*Player, n)
		for i := range t.seats {
			if s := &t.seats[i]; !s.bot && !s.player.isFormer() {
				p := s.player
				players[(i+1)%n] = &p
			}
		}
		nt, err := t.reg.createRematch(t, t.seats[from].player, players)
		if errors.Is(err, ErrClosing) {
			return err
		} else if err != nil {
			t.log.Error("open rematch", "err", err)
			return ErrRematchFailed
		}
		t.rematch = nt.slug
		t.endedAt = time.Now() // give everyone the full window to follow
		// Saved before anyone hears of it, so that after a crash nobody is
		// sent to a second rematch.
		t.trySave(false)
	}
	for i := range t.seats {
		if c := t.seats[i].conn; c != nil {
			c.send(t.rematchOffer(from, t.seats[i].player))
		}
	}
	return nil
}

// rematchOffer points p at the rematch table. Guest tokens name one table,
// so a guest also gets a token for the new one.
func (t *Table) rematchOffer(from int, p Player) offerMsg {
	m := offerMsg{Type: "offer", Kind: "rematch", Status: "open", From: from, Slug: t.rematch}
	if !p.IsMember() {
		m.Token = t.reg.signer.GuestToken(auth.Guest{
			ID:      p.GuestID,
			Name:    p.Name,
			Table:   t.rematch,
			Expires: time.Now().Add(GuestTokenTTL),
		})
	}
	return m
}

// State ---------------------------------------------------------------------

// stateFor is seat i's view of the game.
func (t *Table) stateFor(i int) stateMsg {
	m := stateMsg{
		Type:     "state",
		V:        t.version,
		Phase:    t.phase,
		Seat:     i,
		Seats:    t.seatInfos(),
		View:     t.game.View(i),
		ToMove:   []int{},
		Legal:    []string{},
		MoveBy:   t.moveByFor(i),
		LastMove: t.lastMoveFor(i),
		Clock:    t.clockFor(i),
		Result:   t.result,
	}
	if t.phase == PhasePlaying {
		if toMove := game.ToMoveFor(t.game, i); toMove != nil {
			m.ToMove = toMove
		}
		m.TurnsHidden = game.HidesTurns(t.game)
		if legal := t.game.Legal(i); legal != nil && !t.seats[i].botControlled() {
			m.Legal = legal
		}
	}
	return m
}

// lastMoveFor is the last move as seat i may see it: some games keep
// moves secret from everyone but the player who made them.
func (t *Table) lastMoveFor(i int) *LastMove {
	if t.lastMove == nil {
		return nil
	}
	lm := *t.lastMove
	hidden := lm.Hidden
	lm.Hidden = false
	if lm.Seat == i {
		return &lm
	}
	if hidden {
		return &LastMove{Seat: -1, V: lm.V}
	}
	if m, ok := t.game.(game.MoveMasker); ok {
		lm.Move = m.PublicMove(lm.Seat, lm.Move)
	}
	return &lm
}

func (t *Table) broadcastState() {
	t.audit()
	for i := range t.seats {
		if c := t.seats[i].conn; c != nil {
			c.send(t.stateFor(i))
		}
	}
}

// audit shows the game to whoever watches the registry's games.
func (t *Table) audit() {
	if t.reg.audit != nil && t.game != nil {
		t.reg.audit(Position{Slug: t.slug, V: t.version, Phase: t.phase, Seats: len(t.seats), Game: t.game, Engine: t.engine})
	}
}
