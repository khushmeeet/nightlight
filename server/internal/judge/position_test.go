package judge

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/catalogue"
)

// hunt is how long to spend looking for broken positions in each game:
//
//	go test ./internal/judge -run TestEveryPositionHolds -hunt 2m
var hunt = flag.Duration("hunt", 1500*time.Millisecond, "how long to play each game")

// secretive are the games that keep something from the players. The rest
// show everyone everything.
var secretive = []string{"solitaire", "hearts", "spades", "eights", "gin-rummy", "poker", "dominoes", "mahjong", "landlord"}

// setups lists every combination of a game's options at every table size.
func setups(info game.Info) []setup {
	all := []game.Options{{}}
	for _, o := range info.Options {
		var next []game.Options
		for _, base := range all {
			for _, c := range o.Choices {
				opts := maps.Clone(base)
				opts[o.Key] = c.Value
				next = append(next, opts)
			}
		}
		all = next
	}
	var out []setup
	for n := info.MinPlayers; n <= info.MaxPlayers; n++ {
		for _, o := range all {
			out = append(out, setup{n, o})
		}
	}
	return out
}

type setup struct {
	players int
	opts    game.Options
}

// TestEveryPositionHolds plays every game with every choice of options and
// players, with random moves, the bot's moves and players who leave, and
// has each position judged.
func TestEveryPositionHolds(t *testing.T) {
	budget := *hunt
	if testing.Short() {
		budget /= 5
	}
	games := catalogue.Games(nil)
	for _, info := range games.Infos() {
		t.Run(info.ID, func(t *testing.T) {
			t.Parallel()
			e, _ := games.Lookup(info.ID)
			all := setups(info)
			positions, ends, plays := 0, 0, 0
			// Every setup once, then again until the time is up.
			for start := time.Now(); plays < len(all) || time.Since(start) < budget; plays++ {
				s := all[plays%len(all)]
				n, over := playJudged(t, e, s, uint64(plays), 6*budget/time.Duration(5*len(all)))
				positions += n
				if over {
					ends++
				}
			}
			t.Logf("%d positions of %d games judged, %d played to the end", positions, plays, ends)
		})
	}
}

// playJudged plays one game for at most budget and has each position
// judged. It returns how many there were and whether the game ended.
func playJudged(t *testing.T, e game.Engine, s setup, seed uint64, budget time.Duration) (positions int, over bool) {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 11))
	g, err := e.New(s.players, s.opts, rng)
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	check := func() {
		positions++
		if err := Position(e, g, s.players); err != nil {
			t.Fatalf("seed %d, %d players, %v, after %s: %v", seed, s.players, s.opts, strings.Join(log[max(0, len(log)-12):], " "), err)
		}
	}
	check()
	gone, left := make([]bool, s.players), s.players
	// Some games are played by people who know what they are doing, so
	// that they get somewhere; some at random.
	skill := rng.IntN(5)
	for start := time.Now(); g.Result() == nil && time.Since(start) < budget; {
		if d, ok := g.(game.Dropper); ok && rng.IntN(150) == 0 {
			// The last player at a table is never dropped: the game ends.
			if seat := rng.IntN(s.players); !gone[seat] && left > 1 {
				gone[seat] = true
				left--
				log = append(log, fmt.Sprintf("%d:leaves", seat))
				d.Drop(seat, rng)
				check()
				continue
			}
		}
		toMove := g.ToMove()
		seat := toMove[rng.IntN(len(toMove))]
		legal := g.Legal(seat)
		move := legal[rng.IntN(len(legal))]
		if e.Info().Bots && rng.IntN(5) < skill {
			move = e.BotMove(g, seat, rng)
		}
		log = append(log, fmt.Sprintf("%d:%s", seat, move))
		if err := g.Apply(seat, move, rng); err != nil {
			t.Fatalf("seed %d: %v refused: %v", seed, log[len(log)-1], err)
		}
		check()
	}
	return positions, g.Result() != nil
}

// TestSecretsAreDeclared checks that the games with something to hide say
// so, and that dealing it again really changes the game: without either,
// a leak would pass unseen.
func TestSecretsAreDeclared(t *testing.T) {
	games := catalogue.Games(nil)
	for _, info := range games.Infos() {
		e, _ := games.Lookup(info.ID)
		opts, _ := info.CheckOptions(nil)
		g, err := e.New(info.MaxPlayers, opts, rand.New(rand.NewPCG(1, 2)))
		if err != nil {
			t.Fatal(err)
		}
		s, ok := g.(game.Secrets)
		if want := slices.Contains(secretive, info.ID); ok != want {
			t.Errorf("%s declares secrets %v, want %v", info.ID, ok, want)
		}
		if !ok {
			continue
		}
		before, _ := json.Marshal(g)
		s.Reshuffle(0, rand.New(rand.NewPCG(3, 4)))
		if after, _ := json.Marshal(g); string(after) == string(before) {
			t.Errorf("%s: dealing the secrets again changed nothing", info.ID)
		}
	}
}

// TestBrokenPositionsAreCaught breaks a position of each game in ways a
// bug might, and checks the judge says so. A check that lets these pass
// would let the bugs pass too.
func TestBrokenPositionsAreCaught(t *testing.T) {
	games := catalogue.Games(nil)
	for _, c := range []struct {
		game, what string
		players    int
		opts       game.Options
		moves      int
		breakIt    func(s map[string]any)
	}{
		{"four-in-a-row", "a disc in mid-air", 2, nil, 4, func(s map[string]any) { at(s, "cells", 5)[0] = 1 }},
		{"four-in-a-row", "the wrong player to move", 2, nil, 4, func(s map[string]any) { s["turn"] = 1 }},
		{"checkers", "a man too many", 2, nil, 2, func(s map[string]any) { s["board"] = "bbbbbbbbbbbbb.......wwwwwwwwwwww" }},
		{"checkers", "an uncrowned man", 2, nil, 0, func(s map[string]any) { s["board"] = "wbbbbbbbbbbb........wwwwwwwwwww." }},
		{"go", "a stone from nowhere", 2, nil, 4, func(s map[string]any) { s["prisoners"] = []int{1, 0} }},
		{"backgammon", "a checker lost", 2, nil, 6, func(s map[string]any) { s["bar"] = []int{1, 0} }},
		{"backgammon", "a score nobody won", 2, nil, 6, func(s map[string]any) { s["score"] = []int{1, 0} }},
		{"ludo", "a token of a player who left", 3, nil, 40, func(s map[string]any) {
			s["gone"] = []bool{true, false, false}
			at(s, "tokens", 0)[0] = 3
		}},
		{"solitaire", "a card twice", 1, nil, 3, func(s map[string]any) { twice(s["state"].(map[string]any), "stock") }},
		{"hearts", "a card twice", 4, nil, 0, func(s map[string]any) { at(s, "hands", 0)[0] = at(s, "hands", 1)[0] }},
		{"hearts", "points nobody took", 4, nil, 20, func(s map[string]any) { list(s, "taken")[0] = 30 }},
		{"spades", "a trick nobody took", 4, nil, 20, func(s map[string]any) { list(s, "tricks")[0] = 9 }},
		{"eights", "a card twice", 3, nil, 3, func(s map[string]any) { twice(s, "stock") }},
		{"eights", "a card lost", 3, nil, 3, func(s map[string]any) { s["stock"] = list(s, "stock")[1:] }},
		{"gin-rummy", "a card twice", 2, nil, 3, func(s map[string]any) { twice(s, "stock") }},
		{"poker", "chips from nowhere", 3, nil, 5, func(s map[string]any) { list(s, "stacks")[0] = 5000 }},
		{"poker", "a card twice", 3, nil, 5, func(s map[string]any) { twice(s, "deck") }},
		{"dominoes", "a tile twice", 3, nil, 3, func(s map[string]any) { twice(s, "boneyard") }},
		{"mahjong", "a tile lost", 4, nil, 5, func(s map[string]any) { s["wall"] = list(s, "wall")[1:] }},
		{"mahjong", "points from nowhere", 4, nil, 5, func(s map[string]any) { s["sticks"] = 1 }},
		{"yacht", "a score no dice give", 2, nil, 8, func(s map[string]any) {
			list(s, "cards")[0].(map[string]any)["boxes"].([]any)[0] = 7
		}},
		{"landlord", "a house on a street nobody owns", 3, nil, 5, func(s map[string]any) { list(s, "houses")[39] = 1 }},
		{"landlord", "a card lost", 3, nil, 5, func(s map[string]any) { s["luck"] = list(s, "luck")[1:] }},
	} {
		t.Run(c.game+"/"+c.what, func(t *testing.T) {
			e, _ := games.Lookup(c.game)
			opts, err := e.Info().CheckOptions(c.opts)
			if err != nil {
				t.Fatal(err)
			}
			rng := rand.New(rand.NewPCG(5, 6))
			g, err := e.New(c.players, opts, rng)
			if err != nil {
				t.Fatal(err)
			}
			for range c.moves {
				seat := g.ToMove()[0]
				if err := g.Apply(seat, e.BotMove(g, seat, rng), rng); err != nil {
					t.Fatal(err)
				}
			}
			if err := Position(e, g, c.players); err != nil {
				t.Fatalf("before breaking it: %v", err)
			}
			data, _ := json.Marshal(g)
			var state map[string]any
			json.Unmarshal(data, &state)
			c.breakIt(state)
			data, _ = json.Marshal(state)
			broken, err := e.Load(data)
			if err != nil {
				t.Fatalf("the broken game doesn't load: %v", err)
			}
			err = Position(e, broken, c.players)
			if err == nil {
				t.Fatal("the judge saw nothing wrong")
			}
			t.Log(err)
		})
	}
}

func list(s map[string]any, key string) []any      { return s[key].([]any) }
func at(s map[string]any, key string, i int) []any { return list(s, key)[i].([]any) }

// twice puts the second of a pile in the place of the first.
func twice(s map[string]any, key string) { list(s, key)[0] = list(s, key)[1] }

// Broken rules, for the judge to find -----------------------------------------

// faulty is a game whose parts can be broken one at a time.
type faulty struct {
	N       int   `json:"n"`
	Secret  int   `json:"secret"`
	Movers  []int `json:"movers"`
	Ended   bool  `json:"ended"`
	Leaks   bool  `json:"leaks"`
	Forgets int   `json:"-"` // lost when saved
	Drifts  bool  `json:"drifts"`
	Bad     bool  `json:"bad"`
	Mute    bool  `json:"mute"`
	Asks    bool  `json:"asks"` // who is to move depends on the secret
}

func (g *faulty) ToMove() []int { return g.Movers }
func (g *faulty) Legal(seat int) []string {
	if g.Mute || !slices.Contains(g.Movers, seat) {
		return nil
	}
	return []string{"go"}
}
func (g *faulty) Apply(int, string, *rand.Rand) error { return nil }
func (g *faulty) View(int) any {
	if g.Drifts {
		g.N++
	}
	if g.Leaks {
		return []int{g.Forgets, g.Secret}
	}
	return []int{g.Forgets}
}
func (g *faulty) Result() *game.Result {
	if !g.Ended {
		return nil
	}
	return &game.Result{Winners: []int{0}, Reason: "finished"}
}
func (g *faulty) Check() error {
	if g.Bad {
		return errors.New("bad")
	}
	return nil
}
func (g *faulty) Reshuffle(_ int, rng *rand.Rand) {
	g.Secret = rng.Int()
	if g.Asks {
		g.Movers = []int{3 - g.Movers[0]}
	}
}

type faultyEngine struct{ game.Engine }

func (faultyEngine) Info() game.Info { return game.Info{ID: "faulty"} }
func (faultyEngine) Load(data []byte) (game.Game, error) {
	g := new(faulty)
	return g, json.Unmarshal(data, g)
}

// TestPositionFindsEachFault breaks a small game in each way Position
// looks for.
func TestPositionFindsEachFault(t *testing.T) {
	if err := Position(faultyEngine{}, &faulty{Movers: []int{1}}, 2); err != nil {
		t.Fatalf("nothing is wrong with this one: %v", err)
	}
	for want, g := range map[string]*faulty{
		"bad":                      {Movers: []int{1}, Bad: true},
		"nobody can move":          {},
		"the game is over, but":    {Movers: []int{1}, Ended: true},
		"at a table of 2":          {Movers: []int{2}},
		"0 moves to choose from":   {Movers: []int{1}, Mute: true},
		"once loaded, seat 0 sees": {Movers: []int{1}, Forgets: 4},
		"changed it from":          {Movers: []int{1}, Drifts: true},
		"may not know":             {Movers: []int{1}, Leaks: true},
	} {
		if err := Position(faultyEngine{}, g, 2); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// Who is to move is a secret like any other: seat 0 learns something
	// from whether 1 or 2 is asked.
	want := "seat 0 is told that seats [2] are to move, not [1]"
	if err := Position(faultyEngine{}, &faulty{Movers: []int{1}, Asks: true}, 3); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("want %q, got %v", want, err)
	}
}
