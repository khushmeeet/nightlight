package table

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strings"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

// Store keeps member tables in the database, so they survive restarts and
// slow games can sleep between moves. *store.Store implements it.
type Store interface {
	SaveTable(ctx context.Context, t store.TableRow) error
	SaveTableState(ctx context.Context, slug, phase string, version int64, state json.RawMessage, expiresAt *time.Time) error
	TableState(ctx context.Context, slug string) (json.RawMessage, error)
	TableExists(ctx context.Context, slug string) (bool, error)
	DeleteTable(ctx context.Context, slug string) error
	UserTables(ctx context.Context, userID int64) ([]string, error)
	AddPlays(ctx context.Context, game string, userIDs []int64) error
}

const (
	saveTimeout = 5 * time.Second
	// sleepAfter unloads a slow game nobody has been connected to for this
	// long; it reloads from its snapshot when someone comes back.
	sleepAfter = 10 * time.Minute
	// abandonAfter ends a live game everyone has left.
	abandonAfter = 10 * time.Minute
	// maxPanics is how many times a member table may panic before it is
	// closed rather than loaded again.
	maxPanics = 3
)

// ErrSaveFailed rejects a move that could not be stored. Players never see
// a move the server could lose.
var ErrSaveFailed = &Error{"save_failed", "That move couldn't be saved. Try again."}

// ErrRematchFailed rejects a rematch whose table could not be stored.
var ErrRematchFailed = &Error{"save_failed", "The rematch couldn't be opened. Try again."}

// snapshot is everything needed to rebuild a table. Member tables store it
// after every change, and a move whose save fails is undone with it.
type snapshot struct {
	Game      string          `json:"game"`
	Setup     Setup           `json:"setup"`
	Host      Player          `json:"host"`
	Phase     Phase           `json:"phase"`
	Version   int64           `json:"version"`
	Seats     []seatSnapshot  `json:"seats"`
	State     json.RawMessage `json:"state,omitempty"`
	RNG       []byte          `json:"rng"`
	LastMove  *LastMove       `json:"lastMove,omitempty"`
	Result    *game.Result    `json:"result,omitempty"`
	MoveIDs   []string        `json:"moveIds,omitempty"`
	TurnStart time.Time       `json:"turnStart"`
	EndedAt   time.Time       `json:"endedAt"`
	Rematch   string          `json:"rematch,omitempty"`
	IdleSince time.Time       `json:"idleSince"`
}

type seatSnapshot struct {
	Player   Player        `json:"player"`
	Taken    bool          `json:"taken"`
	Bot      bool          `json:"bot"`
	Ready    bool          `json:"ready"`
	JoinedAt time.Time     `json:"joinedAt"`
	BotPlays bool          `json:"botPlays"`
	Resigned bool          `json:"resigned"`
	Dropped  bool          `json:"dropped,omitempty"`
	Left     time.Duration `json:"left"`
	TurnV    int64         `json:"turnV,omitempty"`
}

func (t *Table) snapshot() (json.RawMessage, error) {
	rng, err := t.src.MarshalBinary()
	if err != nil {
		return nil, err
	}
	s := snapshot{
		Game:      t.info.ID,
		Setup:     t.setup,
		Host:      t.host,
		Phase:     t.phase,
		Version:   t.version,
		Seats:     make([]seatSnapshot, len(t.seats)),
		RNG:       rng,
		LastMove:  t.lastMove,
		Result:    t.result,
		MoveIDs:   t.moveIDs,
		TurnStart: t.turnStart,
		EndedAt:   t.endedAt,
		Rematch:   t.rematch,
		IdleSince: t.idleSince,
	}
	for i := range t.seats {
		st := &t.seats[i]
		s.Seats[i] = seatSnapshot{
			Player: st.player, Taken: st.taken, Bot: st.bot, Ready: st.ready, JoinedAt: st.joinedAt,
			BotPlays: st.botPlays, Resigned: st.resigned, Dropped: st.dropped, Left: st.left, TurnV: st.turnV,
		}
	}
	if t.game != nil {
		if s.State, err = json.Marshal(t.game); err != nil {
			return nil, err
		}
	}
	return json.Marshal(s)
}

// restore puts the table back as data describes it. Connections stay
// attached to their seats.
func (t *Table) restore(data json.RawMessage) error {
	var s snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s.Game != t.info.ID || len(s.Seats) != s.Setup.Players {
		return fmt.Errorf("table: snapshot of %s with %d seats does not fit", s.Game, len(s.Seats))
	}
	var g game.Game
	if len(s.State) > 0 {
		var err error
		if g, err = t.engine.Load(s.State); err != nil {
			return err
		}
	}
	if err := t.src.UnmarshalBinary(s.RNG); err != nil {
		return err
	}

	seats := make([]seat, len(s.Seats))
	for i, ss := range s.Seats {
		seats[i] = seat{
			player: ss.Player, taken: ss.Taken, bot: ss.Bot, ready: ss.Ready, joinedAt: ss.JoinedAt,
			botPlays: ss.BotPlays, resigned: ss.Resigned, dropped: ss.Dropped, left: ss.Left, turnV: ss.TurnV,
		}
		if i < len(t.seats) {
			seats[i].conn = t.seats[i].conn
			seats[i].awaySince = t.seats[i].awaySince
		}
	}
	t.setup, t.host, t.phase, t.version = s.Setup, s.Host, s.Phase, s.Version
	t.seats, t.game, t.moving = seats, g, nil
	if g != nil {
		t.moving = g.ToMove()
	}
	t.lastMove, t.result, t.moveIDs = s.LastMove, s.Result, s.MoveIDs
	t.turnStart, t.endedAt, t.rematch = s.TurnStart, s.EndedAt, s.Rematch
	if !s.IdleSince.IsZero() {
		t.idleSince = s.IdleSince
	}
	t.draw = drawOffer{from: -1}
	return nil
}

// resume restarts a table's timers after it was loaded from the database.
// Time spent asleep or with the server down is not charged to anyone.
func (t *Table) resume() {
	now := time.Now()
	// A lobby's idle time and a slow game's result window carry on from
	// the snapshot, so loading a table doesn't keep it alive.
	t.turnStart, t.emptySince = now, now
	if t.phase == PhaseFinished && t.setup.Pace == PaceLive {
		t.endedAt = now
	}
	for i := range t.seats {
		if s := &t.seats[i]; t.phase == PhasePlaying && t.setup.Pace == PaceLive && s.taken && !s.botControlled() && !s.dropped {
			s.awaySince = now
		}
	}
	t.stored = true
	if t.phase == PhasePlaying && t.setup.Pace == PaceLive {
		t.saveDue = now // its row expires a day after the last save
	}
	// A server that saved the last move and the end of the game one after
	// the other could die between the two, leaving a game nobody can move
	// in and nothing ends.
	if t.phase == PhasePlaying {
		if res := t.game.Result(); res != nil {
			t.finish(res)
		}
	}
}

func (t *Table) hasMember() bool {
	for i := range t.seats {
		if s := &t.seats[i]; s.taken && !s.bot && s.player.IsMember() {
			return true
		}
	}
	return false
}

// save stores a member table's snapshot, with its seats when full is set
// or the table is not stored yet. A table with no member seated is kept
// in memory only, and its row is removed if it had one.
func (t *Table) save(full bool) error {
	if full {
		t.seatsBehind.Store(true) // until they are saved
	}
	if err := t.store(t.seatsBehind.Load()); err != nil {
		return err
	}
	t.saveDue = time.Time{}
	t.seatsBehind.Store(false)
	if t.stored && t.phase == PhasePlaying && t.setup.Pace == PaceLive {
		t.saveDue = time.Now().Add(liveIdle / 2)
	}
	return nil
}

func (t *Table) store(full bool) error {
	st := t.reg.store
	if st == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()

	if !t.hasMember() {
		if t.stored {
			if err := st.DeleteTable(ctx, t.slug); err != nil {
				return err
			}
			t.stored = false
		}
		return nil
	}
	state, err := t.snapshot()
	if err != nil {
		return err
	}
	if t.stored && !full {
		return st.SaveTableState(ctx, t.slug, string(t.phase), t.version, state, t.expiresAt())
	}
	if err := st.SaveTable(ctx, t.row(state)); err != nil {
		return err
	}
	t.stored = true
	return nil
}

// trySave saves a change that is not worth refusing if the database is
// briefly away. If it fails, the table keeps trying until the database has
// caught up, here or with the next change.
func (t *Table) trySave(full bool) {
	if err := t.save(full); err != nil {
		t.log.Error("save table", "err", err)
		t.saveDue = time.Now().Add(saveRetry)
	}
}

func (t *Table) row(state json.RawMessage) store.TableRow {
	config, _ := json.Marshal(t.setup)
	row := store.TableRow{
		Slug:      t.slug,
		Game:      t.info.ID,
		Config:    config,
		Phase:     string(t.phase),
		Version:   t.version,
		State:     state,
		ExpiresAt: t.expiresAt(),
	}
	if t.host.IsMember() {
		row.HostID = &t.host.UserID
	}
	for i := range t.seats {
		s := &t.seats[i]
		if !s.taken {
			continue
		}
		sr := store.SeatRow{Seat: i, IsBot: s.bot, Ready: s.ready, JoinedAt: s.joinedAt}
		if s.player.IsMember() && !s.bot {
			sr.UserID = &s.player.UserID
		} else {
			name := s.player.Name
			sr.GuestName = &name
		}
		row.Seats = append(row.Seats, sr)
	}
	return row
}

// countPlays adds one play of the game to each member at the table.
func (t *Table) countPlays() {
	if t.reg.store == nil {
		return
	}
	var ids []int64
	for i := range t.seats {
		if s := &t.seats[i]; !s.bot && s.player.IsMember() {
			ids = append(ids, s.player.UserID)
		}
	}
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	if err := t.reg.store.AddPlays(ctx, t.info.ID, ids); err != nil {
		t.log.Error("count plays", "err", err)
	}
}

// sleep saves an idle slow game and stops it until someone comes back. If
// the save fails the table stays awake rather than lose the game.
func (t *Table) sleep() {
	if err := t.save(true); err != nil {
		t.log.Error("save table before sleeping", "err", err)
		t.emptySince = time.Now()
		return
	}
	t.stop()
}

// stop ends the goroutine but keeps the table's row, so the registry can
// load it again. Connections are dropped without a closed message, so
// clients reconnect.
func (t *Table) stop() {
	t.phase = PhaseClosed
	t.asleep = true
	for i := range t.seats {
		t.hangUp(i, "restarting", false)
	}
}

// crashed stops the table after a panic. The game in memory may be half
// changed, so a stored table goes back to its last save, as it does after
// a restart: it stops, and its players' apps reconnect, which loads it. A
// table that keeps panicking is closed for good, and so is a guest table,
// which has no save to go back to.
func (t *Table) crashed(v any) {
	t.log.Error("table panicked", "game", t.info.ID, "v", t.version, "panic", v, "stack", string(debug.Stack()))
	if t.stored && t.reg.panicked(t.slug) < maxPanics {
		t.stop()
		return
	}
	t.close("crashed")
}

// removeMember takes a member who is deleting their account out of the
// table: they leave a lobby, leave a game as if they never came back,
// and their name is wiped.
func (t *Table) removeMember(userID int64) {
	i := t.seatOf(Player{UserID: userID})
	if i < 0 {
		return
	}
	if t.phase == PhaseLobby && t.isHost(t.seats[i].player) {
		t.close("cancelled")
		return
	}
	t.hangUp(i, "left", true)
	former := Player{GuestID: fmt.Sprintf("%s%d", formerPrefix, i), Name: "Former player"}
	if t.isHost(t.seats[i].player) {
		t.host = former
	}
	if t.phase == PhaseLobby {
		t.seats[i] = seat{}
		t.lobbyChanged()
		return
	}
	s := &t.seats[i]
	s.player = former
	if t.phase == PhasePlaying && !s.resigned && !s.dropped {
		t.leaveGame(i)
		t.trySave(true)
		return
	}
	// They were out of the game already, or it is over: only their name
	// changes.
	t.version++
	t.trySave(true)
	t.broadcastState()
}

// formerPrefix begins the guest id given to a seat whose player deleted
// their account. No guest's own id looks like it.
const formerPrefix = "former-"

// isFormer reports whether p stands for a player who deleted their
// account, and so can never come back.
func (p Player) isFormer() bool { return strings.HasPrefix(p.GuestID, formerPrefix) }
