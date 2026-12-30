// Package judge watches games and tables and says when something is wrong
// with them. It decides nothing about play: it holds what every game and
// every table promises, whatever its players and the network do, so that
// simulated players can do their worst and someone notices when a promise
// is broken.
//
// Position checks a game from the inside. Table checks a table from the
// outside, from the messages its players send and receive, so it can watch
// a table in a test and one on a running server alike.
package judge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Position checks one position of a game for the given number of seats:
//
//   - the game's own check passes (game.Checker)
//   - somebody can move, or the game is over, and never both
//   - the game says the same after being saved and loaded
//   - asking about the game doesn't change it
//   - no seat is shown anything that gives away what it may not know
//     (game.Secrets)
func Position(e game.Engine, g game.Game, seats int) error {
	saved, err := json.Marshal(g)
	if err != nil {
		return fmt.Errorf("saving: %w", err)
	}
	c, ok := g.(game.Checker)
	if !ok {
		return fmt.Errorf("%s has no Check method", e.Info().ID)
	}
	if err := c.Check(); err != nil {
		return err
	}
	if err := turns(g, seats); err != nil {
		return err
	}

	loaded, err := e.Load(saved)
	if err != nil {
		return fmt.Errorf("loading what was saved: %w", err)
	}
	if !reflect.DeepEqual(g.ToMove(), loaded.ToMove()) || !reflect.DeepEqual(g.Result(), loaded.Result()) {
		return fmt.Errorf("to move %v with result %+v, but %v with %+v once loaded", g.ToMove(), g.Result(), loaded.ToMove(), loaded.Result())
	}
	for seat := range seats {
		if err := sameFor(seat, g, loaded); err != nil {
			return fmt.Errorf("once loaded, %w", err)
		}
	}
	for what, g := range map[string]game.Game{"asking about the game": g, "loading the game": loaded} {
		if now, err := json.Marshal(g); err != nil || !bytes.Equal(now, saved) {
			return fmt.Errorf("%s changed it from %s to %s (%v)", what, saved, now, err)
		}
	}

	if _, ok := g.(game.Secrets); !ok {
		return nil
	}
	rng := rand.New(rand.NewPCG(uint64(len(saved)), 1))
	for seat := range seats {
		other, err := e.Load(saved)
		if err != nil {
			return err
		}
		other.(game.Secrets).Reshuffle(seat, rng)
		if err := sameFor(seat, g, other); err != nil {
			return fmt.Errorf("with the hidden cards dealt again, %w: it is shown something it may not know", err)
		}
	}
	return nil
}

// turns checks who may move and what, and the result.
func turns(g game.Game, seats int) error {
	toMove, res := g.ToMove(), g.Result()
	if res == nil && len(toMove) == 0 {
		return errors.New("nobody can move, and the game isn't over")
	}
	if res != nil && len(toMove) > 0 {
		return fmt.Errorf("the game is over, but seats %v are to move", toMove)
	}
	for i, s := range toMove {
		if s < 0 || s >= seats || slices.Contains(toMove[:i], s) {
			return fmt.Errorf("seats %v are to move at a table of %d", toMove, seats)
		}
	}
	for s := range seats {
		legal := g.Legal(s)
		if moves := slices.Contains(toMove, s); moves != (len(legal) > 0) {
			return fmt.Errorf("seat %d is to move %v, with %d moves to choose from", s, moves, len(legal))
		}
		if len(slices.Compact(slices.Sorted(slices.Values(legal)))) != len(legal) {
			return fmt.Errorf("seat %d is offered a move twice: %q", s, legal)
		}
	}
	if res == nil {
		return nil
	}
	if res.Winners == nil || res.Reason != "finished" || res.Scores != nil && len(res.Scores) != seats {
		return fmt.Errorf("a game played out ended with %+v", *res)
	}
	return winners(res.Winners, seats)
}

// winners checks a list of winning seats.
func winners(w []int, seats int) error {
	for i, s := range w {
		if s < 0 || s >= seats || slices.Contains(w[:i], s) {
			return fmt.Errorf("the winners are %v at a table of %d", w, seats)
		}
	}
	return nil
}

// sameFor checks that seat sees the same in both games, may make the same
// moves, and is told the same about who is to move.
func sameFor(seat int, a, b game.Game) error {
	va, errA := json.Marshal(a.View(seat))
	vb, errB := json.Marshal(b.View(seat))
	if errA != nil || errB != nil {
		return fmt.Errorf("seat %d's view can't be sent: %w", seat, errors.Join(errA, errB))
	}
	if !bytes.Equal(va, vb) {
		return fmt.Errorf("seat %d sees %s, not %s", seat, vb, va)
	}
	if la, lb := a.Legal(seat), b.Legal(seat); !slices.Equal(la, lb) {
		return fmt.Errorf("seat %d may play %q, not %q", seat, lb, la)
	}
	if ta, tb := game.ToMoveFor(a, seat), game.ToMoveFor(b, seat); !slices.Equal(ta, tb) {
		return fmt.Errorf("seat %d is told that seats %v are to move, not %v", seat, tb, ta)
	}
	return nil
}
