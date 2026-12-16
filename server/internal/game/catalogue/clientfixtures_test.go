package catalogue

import (
	"bytes"
	"encoding/json"
	"flag"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/landlord"
	"github.com/khushmeeet/nightlight/server/internal/game/ludo"
)

// The client draws each board from the views the server sends, and keeps
// its own copy of what a position means on the board: where Ludo's
// track runs, which Backgammon point is which, Landlord's squares. Its
// tests draw positions saved here from real games, so they check that
// copy against the rules themselves, early in a game and late.
//
// TestClientFixtures plays a seeded random game of each board game and
// saves positions from it, as each seat sees them, with facts the server
// works out (such as the track square of each Ludo token). It fails when
// a saved file is out of date; after a rules change, rewrite them with
//
//	go test ./internal/game/catalogue -run TestClientFixtures -update

var update = flag.Bool("update", false, "rewrite the client's board fixtures")

const fixtureDir = "../../../../client/src/lib/games/fixtures"

// fixtureGames are the games whose boards place pieces by position, with
// the table sizes to save.
var fixtureGames = []struct {
	id      string
	players int
	// Options other than the defaults, by key.
	options map[string]string
}{
	{"ludo", 4, nil},
	{"ludo", 2, nil},
	// Without the cube a game plays on to bearing off, not to a drop.
	{"backgammon", 2, map[string]string{"cube": "off", "match": "1"}},
	{"checkers", 2, nil},
	{"chess", 2, nil},
	{"go", 2, nil},
	{"four-in-a-row", 2, nil},
	{"landlord", 4, nil},
}

// Positions saved from each game, spread from the start to the end.
const fixturePositions = 8

type fixtureState struct {
	Ply    int      `json:"ply"`
	Seat   int      `json:"seat"`
	ToMove []int    `json:"toMove"`
	Legal  []string `json:"legal"`
	View   any      `json:"view"`
	Facts  any      `json:"facts,omitempty"`
}

type fixture struct {
	Game    string         `json:"game"`
	Players int            `json:"players"`
	Facts   any            `json:"facts,omitempty"`
	States  []fixtureState `json:"states"`
}

func TestClientFixtures(t *testing.T) {
	games := Games(nil)
	for _, fg := range fixtureGames {
		name := fg.id + "-" + string(rune('0'+fg.players)) + ".json"
		t.Run(name, func(t *testing.T) {
			e, ok := games.Lookup(fg.id)
			if !ok {
				t.Fatalf("no game %s", fg.id)
			}
			got := encodeFixture(t, makeFixture(t, e, fg.id, fg.players, fg.options))
			path := filepath.Join(fixtureDir, name)
			if *update {
				if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v: write it with -update", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("%s is out of date with the rules: rewrite it with -update, then run the client's tests", path)
			}
		})
	}
}

// makeFixture plays one seeded random game to the end, or a long way in,
// and saves positions spread across it, as each seat sees them.
func makeFixture(t *testing.T, e game.Engine, id string, players int, options map[string]string) fixture {
	t.Helper()
	opts, err := e.Info().CheckOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(uint64(players), 7))
	g, err := e.New(players, opts, rng)
	if err != nil {
		t.Fatal(err)
	}
	// Every position of the game, saved whole, to pick from afterwards.
	var plies [][]byte
	keep := func() {
		data, err := json.Marshal(g)
		if err != nil {
			t.Fatal(err)
		}
		plies = append(plies, data)
	}
	keep()
	for range 3000 {
		movers := g.ToMove()
		if len(movers) == 0 {
			break
		}
		s := movers[rng.IntN(len(movers))]
		legal := g.Legal(s)
		if err := g.Apply(s, legal[rng.IntN(len(legal))], rng); err != nil {
			t.Fatalf("random legal move: %v", err)
		}
		keep()
	}

	f := fixture{Game: id, Players: players, Facts: gameFacts(id)}
	for i := range fixturePositions {
		ply := i * (len(plies) - 1) / (fixturePositions - 1)
		at, err := e.Load(plies[ply])
		if err != nil {
			t.Fatal(err)
		}
		for seat := range players {
			legal := at.Legal(seat)
			if legal == nil {
				legal = []string{}
			}
			toMove := at.ToMove()
			if toMove == nil {
				toMove = []int{}
			}
			f.States = append(f.States, fixtureState{
				Ply:    ply,
				Seat:   seat,
				ToMove: toMove,
				Legal:  legal,
				View:   at.View(seat),
				Facts:  stateFacts(at, seat),
			})
		}
	}
	return f
}

// gameFacts are what the server knows about a game's board as a whole.
func gameFacts(id string) any {
	switch id {
	case "ludo":
		var safe []int
		for sq := range ludo.Track {
			if ludo.Safe(sq) {
				safe = append(safe, sq)
			}
		}
		return map[string]any{"track": ludo.Track, "lastTrack": ludo.LastTrack, "home": ludo.Home, "safe": safe}
	case "landlord":
		type square struct {
			Name  string `json:"name"`
			Kind  string `json:"kind"`
			Price int    `json:"price"`
			Group int    `json:"group"`
			Rent  [6]int `json:"rent"`
			House int    `json:"house"`
			Tax   int    `json:"tax"`
		}
		board := make([]square, len(landlord.Board))
		for i, s := range landlord.Board {
			board[i] = square{s.Name, s.Kind, s.Price, s.Group, s.Rent, s.House, s.Tax}
		}
		return map[string]any{"board": board}
	}
	return nil
}

// stateFacts are what the server knows about one position that its view
// leaves the client to work out.
func stateFacts(g game.Game, _ int) any {
	if lg, ok := g.(*ludo.Game); ok {
		// Each seat's tokens' track squares, or -1 off the track.
		squares := make([][]int, len(lg.Tokens))
		for s, ts := range lg.Tokens {
			for _, pos := range ts {
				squares[s] = append(squares[s], lg.Square(s, pos))
			}
		}
		return map[string]any{"squares": squares}
	}
	return nil
}

func encodeFixture(t *testing.T, f fixture) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "\t")
	if err := enc.Encode(f); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
