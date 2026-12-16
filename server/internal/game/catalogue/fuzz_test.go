package catalogue

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// FuzzApply sends any string as a move, from any seat, at a position
// reached by random play in any game. It must never panic; a move in
// Legal must be played; anything else must fail with ErrIllegal and
// leave the game as it was. Without -fuzz only the seeds below run; CI
// also fuzzes it for a while:
//
//	go test ./internal/game/catalogue -run '^$' -fuzz FuzzApply -fuzztime 60s
func FuzzApply(f *testing.F) {
	games := Games(nil)
	infos := games.Infos()
	for i, info := range infos {
		e, _ := games.Lookup(info.ID)
		g, err := e.New(info.MaxPlayers, defaults(info), rand.New(rand.NewPCG(1, 2)))
		if err != nil {
			f.Fatal(err)
		}
		// Each game's own opening moves, near misses of them, and garbage.
		seeds := []string{"", "pass", "draw", "roll", "\x00", "offer:1:5::0:"}
		for s := range info.MaxPlayers {
			for _, m := range g.Legal(s) {
				seeds = append(seeds, m)
				seeds = append(seeds, mutations(m)[:4]...)
				break
			}
		}
		for _, m := range seeds {
			f.Add(uint8(i), uint8(99), uint64(i), uint16(i*13), uint8(0), m)
		}
	}

	f.Fuzz(func(t *testing.T, gameIdx, playersPick uint8, seed uint64, steps uint16, seatPick uint8, move string) {
		info := infos[int(gameIdx)%len(infos)]
		e, _ := games.Lookup(info.ID)
		players := info.MinPlayers + int(playersPick)%(info.MaxPlayers-info.MinPlayers+1)
		rng := rand.New(rand.NewPCG(seed, 3))
		g, err := e.New(players, defaults(info), rng)
		if err != nil {
			t.Fatal(err)
		}
		for range int(steps) % 120 {
			movers := g.ToMove()
			if len(movers) == 0 {
				break
			}
			s := movers[rng.IntN(len(movers))]
			legal := g.Legal(s)
			if err := g.Apply(s, legal[rng.IntN(len(legal))], rng); err != nil {
				t.Fatalf("random legal move: %v", err)
			}
		}

		seat := int(seatPick) % players
		legal := g.Legal(seat)
		before := fingerprint(t, g, players)
		state, _ := json.Marshal(g)
		err = g.Apply(seat, move, rng)
		switch {
		case slices.Contains(legal, move):
			if err != nil {
				t.Fatalf("%s: seat %d's legal move %q failed: %v", info.ID, seat, move, err)
			}
		case err == nil && freeForm(info.ID, move):
			// A trade offer the engine accepted on its own terms.
		case !errors.Is(err, game.ErrIllegal):
			t.Fatalf("%s: seat %d played %q, not among its legal moves %s: got %v, want ErrIllegal", info.ID, seat, move, brief(legal), err)
		default:
			if after, _ := json.Marshal(g); string(after) != string(state) {
				t.Fatalf("%s: seat %d's refused move %q changed the game", info.ID, seat, move)
			}
			if fingerprint(t, g, players) != before {
				t.Fatalf("%s: seat %d's refused move %q changed what players see", info.ID, seat, move)
			}
		}
	})
}
