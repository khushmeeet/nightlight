package mahjong

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

func newGame(t *testing.T, length string, seed uint64) *Game {
	t.Helper()
	gg, err := Engine{}.New(4, game.Options{"length": length}, rand.New(rand.NewPCG(seed, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return gg.(*Game)
}

func apply(t *testing.T, g *Game, seat int, move string) {
	t.Helper()
	if err := g.Apply(seat, move, rand.New(rand.NewPCG(9, 9))); err != nil {
		t.Fatalf("seat %d %q: %v (legal %v)", seat, move, err, g.Legal(seat))
	}
}

// tileTotal counts every tile in the game, wherever it is.
func tileTotal(g *Game) counts {
	var c counts
	for _, t := range g.Wall {
		c[t]++
	}
	for _, t := range g.Dead {
		c[t]++
	}
	// The live wall gives a tile to the dead wall for each kan; the
	// replacement tiles drawn stay counted in the dead wall.
	for i := range g.Kans {
		c[g.Dead[i]]--
	}
	for _, p := range g.Players {
		for _, t := range p.Hand {
			c[t]++
		}
		if p.Drawn != nil {
			c[*p.Drawn]++
		}
		for _, m := range p.Melds {
			for i, t := range m.Tiles {
				// A called tile is counted in the pond it came from.
				if m.From >= 0 && i == 0 && m.Kind != "kakan" || m.Kind == "kakan" && i == 0 {
					continue
				}
				c[t]++
			}
		}
		for _, d := range p.Discards {
			c[d.Tile]++
		}
	}
	if g.Phase == PhaseCall && g.Call.Chankan {
		c[g.Call.Tile]++ // taken from the hand, not yet on the kan
	}
	return c
}

func TestNew(t *testing.T) {
	g := newGame(t, "east", 1)
	if g.Phase != PhaseDiscard || g.Turn != g.dealer() || len(g.Wall) != 69 {
		t.Fatalf("phase %s turn %d dealer %d wall %d", g.Phase, g.Turn, g.dealer(), len(g.Wall))
	}
	for s, p := range g.Players {
		if len(p.Hand) != 13 || p.Points != 25000 {
			t.Errorf("seat %d: %d tiles, %d points", s, len(p.Hand), p.Points)
		}
		if (p.Drawn != nil) != (s == g.dealer()) {
			t.Errorf("seat %d drawn %v", s, p.Drawn)
		}
	}
	if g.seatWind(g.dealer()) != East || g.seatWind((g.dealer()+1)%4) != South {
		t.Error("winds")
	}
	for _, n := range []int{3, 5} {
		if _, err := (Engine{}).New(n, game.Options{}, rand.New(rand.NewPCG(1, 1))); err == nil {
			t.Errorf("%d players accepted", n)
		}
	}
}

func TestBotsPlayWholeGames(t *testing.T) {
	kinds := map[string]int{}
	yaku := map[string]bool{}
	for seed := range uint64(12) {
		length := "east"
		if seed%3 == 0 {
			length = "south"
		}
		g := newGame(t, length, seed)
		rng := rand.New(rand.NewPCG(seed, 7))
		var last *Outcome
		for moves := 0; g.Result() == nil; moves++ {
			if moves > 20000 {
				t.Fatalf("seed %d: no end", seed)
			}
			if got := tileTotal(g); got != countsOf(shuffled(rand.New(rand.NewPCG(0, 0)))) {
				t.Fatalf("seed %d move %d: tiles don't add up: %v", seed, moves, got)
			}
			total := 1000 * g.Sticks
			for _, p := range g.Players {
				total += p.Points
			}
			if total != 100000 {
				t.Fatalf("seed %d move %d: points add to %d", seed, moves, total)
			}
			toMove := g.ToMove()
			if len(toMove) == 0 {
				t.Fatalf("seed %d: nobody to move in phase %s", seed, g.Phase)
			}
			seat := toMove[0]
			move := Engine{}.BotMove(g, seat, rng)
			if err := g.Apply(seat, move, rng); err != nil {
				t.Fatalf("seed %d: bot move %q: %v", seed, move, err)
			}
			if g.Last != last && g.Last != nil {
				last = g.Last
				kinds[last.Kind]++
				if last.Score != nil {
					for _, y := range last.Score.Yaku {
						yaku[y.Name] = true
					}
				}
			}
			data, err := json.Marshal(g)
			if err != nil {
				t.Fatal(err)
			}
			gg, err := Engine{}.Load(data)
			if err != nil {
				t.Fatal(err)
			}
			g = gg.(*Game)
			last = g.Last
			// Every view encodes.
			for s := range 4 {
				if _, err := json.Marshal(g.View(s)); err != nil {
					t.Fatal(err)
				}
			}
		}
		res := g.Result()
		if len(res.Winners) != 1 || len(res.Scores) != 4 {
			t.Fatalf("result %+v", res)
		}
		for _, s := range res.Scores {
			if s > res.Scores[res.Winners[0]] {
				t.Fatalf("winner isn't top: %+v", res)
			}
		}
	}
	if kinds["ron"] == 0 || kinds["tsumo"] == 0 || kinds["draw"] == 0 {
		t.Errorf("hand endings %v", kinds)
	}
	if !yaku["Riichi"] {
		t.Errorf("bots never won with riichi: %v", yaku)
	}
	t.Logf("endings %v, yaku %v", kinds, yaku)
}

// setup gives every player a chosen hand and stacks the wall so the next
// draws come in the given order. The dealer is seat 0, to move with the
// drawn tile.
func setup(t *testing.T, hands [4]string, drawn string, next string) *Game {
	t.Helper()
	g := newGame(t, "east", 3)
	g.Start, g.Round = 0, 0
	var used counts
	for s, h := range hands {
		g.Players[s].Hand = tiles(h)
		g.Players[s].Drawn = nil
		for _, x := range g.Players[s].Hand {
			used[x]++
		}
	}
	d := tiles(drawn)[0]
	g.Players[0].Drawn = &d
	used[d]++
	order := tiles(next)
	for _, x := range order {
		used[x]++
	}
	var rest []Tile
	for k := range Tile(numKinds) {
		for range 4 - int(used[k]) {
			rest = append(rest, k)
		}
		if used[k] > 4 {
			t.Fatalf("too many %v", k)
		}
	}
	// The dead wall comes from the rest; the live wall ends with the
	// stacked draws, last drawn first.
	g.Dead = rest[:14]
	rest = rest[14:]
	slices.Reverse(order)
	g.Wall = append(rest, order...)
	g.Turn, g.Phase = 0, PhaseDiscard
	return g
}

func TestRonPaysAndHonba(t *testing.T) {
	// Seat 1 waits on East or White with a shanpon.
	g := setup(t, [4]string{
		"4445556667778m", "123m456p789s1155z", "1112223338889p", "1112223334445s",
	}, "5z", "")
	g.Honba = 1
	apply(t, g, 0, "d:dW")
	if g.Phase != PhaseCall || !slices.Contains(g.Legal(1), "ron") {
		t.Fatalf("phase %s, seat 1 may %v", g.Phase, g.Legal(1))
	}
	apply(t, g, 1, "ron")
	last := g.Last
	if last == nil || last.Kind != "ron" || last.Winner != 1 || last.From != 0 {
		t.Fatalf("last %+v", last)
	}
	// Haku (and any dora), 20 + 10 closed ron + 4 for the triplet
	// completed by the discard, rounded up to 40 fu. A non-dealer is paid
	// base × 4, plus 300 for the repeat.
	if last.Score.Yaku[0].Name != "Haku" || last.Score.Fu != 40 {
		t.Errorf("score %+v", last.Score)
	}
	want := roundUp(4*last.Score.Base) + 300
	if last.Changes[1] != want || last.Changes[0] != -want || g.Players[1].Points != 25000+want {
		t.Errorf("changes %v, want %d", last.Changes, want)
	}
	if g.Phase != PhaseShown || g.Honba != 0 || g.dealer() != 1 {
		t.Errorf("phase %s honba %d dealer %d", g.Phase, g.Honba, g.dealer())
	}
	for s := range 4 {
		if !slices.Equal(g.ToMove(), []int{0, 1, 2, 3}[s:]) {
			t.Errorf("to move %v", g.ToMove())
		}
		apply(t, g, s, "next")
	}
	if g.Phase != PhaseDiscard || g.Turn != 1 || g.Last == nil || g.roundName() != "East 2" {
		t.Errorf("next hand: phase %s turn %d %s", g.Phase, g.Turn, g.roundName())
	}
}

func TestPonAndKuikae(t *testing.T) {
	g := setup(t, [4]string{
		"4445556667778m", "456p78s12s999s114z", "1112223338889p", "123456789m2233z",
	}, "9s", "")
	apply(t, g, 0, "d:s9")
	legal := g.Legal(1)
	for _, want := range []string{"pon", "kan", "chi:s7,s8", "skip"} {
		if !slices.Contains(legal, want) {
			t.Fatalf("seat 1 may %v, missing %s", legal, want)
		}
	}
	apply(t, g, 1, "pon")
	p := &g.Players[1]
	if g.Turn != 1 || len(p.Melds) != 1 || p.Melds[0].Kind != "pon" || p.Drawn != nil || len(p.Hand) != 11 {
		t.Fatalf("after pon: turn %d melds %v hand %v", g.Turn, p.Melds, p.Hand)
	}
	if legal := g.Legal(1); slices.Contains(legal, "d:s9") || slices.Contains(legal, "tsumo") || !slices.Contains(legal, "d:s7") {
		t.Errorf("after pon seat 1 may %v", legal)
	}
	if !g.Players[0].Discards[0].Called {
		t.Error("called discard not marked")
	}
}

func TestChi(t *testing.T) {
	g := setup(t, [4]string{
		"4447778889999m", "3567m123p456s155z", "1112223334448s", "5556667778889p",
	}, "1s", "")
	apply(t, g, 0, "d:m4")
	legal := g.Legal(1)
	for _, want := range []string{"chi:m3,m5", "chi:m5,m6"} {
		if !slices.Contains(legal, want) {
			t.Errorf("seat 1 may %v, missing %s", legal, want)
		}
	}
	if slices.Contains(legal, "chi:m2,m3") || len(g.Legal(2)) > 0 || len(g.Legal(3)) > 0 {
		t.Errorf("seat 1 may %v, seat 2 %v, seat 3 %v", legal, g.Legal(2), g.Legal(3))
	}
	apply(t, g, 1, "chi:m5,m6")
	// Called 4 with 5 and 6: discarding 7 would swap it back.
	legal = g.Legal(1)
	if slices.Contains(legal, "d:m7") || !slices.Contains(legal, "d:m3") {
		t.Errorf("after chi seat 1 may %v", legal)
	}
	if m := g.Players[1].Melds[0]; m.Kind != "chi" || m.From != 0 || m.low() != tiles("4m")[0] {
		t.Errorf("meld %+v", m)
	}
}

func TestRiichiAndFuriten(t *testing.T) {
	g := setup(t, [4]string{
		"123m456p789s1155z", "2468m2468p2468s3z", "1357m1357p1357s4z", "99p222333444z77z",
	}, "9m", "6z1z")
	if legal := g.Legal(0); !slices.Contains(legal, "riichi:m9") || slices.Contains(legal, "riichi:m1") {
		t.Fatalf("seat 0 may %v", legal)
	}
	apply(t, g, 0, "riichi:m9")
	if !g.Players[0].Riichi || g.Players[0].Points != 24000 || g.Sticks != 1 {
		t.Fatalf("riichi: %v %d %d", g.Players[0].Riichi, g.Players[0].Points, g.Sticks)
	}
	apply(t, g, 1, "d:dG")
	apply(t, g, 2, "d:wE")
	if !slices.Contains(g.Legal(0), "ron") {
		t.Fatalf("seat 0 may %v", g.Legal(0))
	}
	apply(t, g, 0, "skip")
	if !g.Players[0].Barred || !g.furiten(0) {
		t.Error("letting a win pass in riichi bars ron for the rest of the hand")
	}
	// Now seat 3 draws and it's seat 0's turn after; in riichi seat 0
	// may only throw what it draws.
	apply(t, g, 3, g.Legal(3)[len(g.Legal(3))-1])
	if g.Turn == 0 && g.Phase == PhaseDiscard {
		legal := g.Legal(0)
		if len(legal) > 2 || legal[len(legal)-1] != "d:"+g.Players[0].Drawn.String() {
			t.Errorf("in riichi seat 0 may %v", legal)
		}
	}
}

func TestExhaustiveDraw(t *testing.T) {
	g := setup(t, [4]string{
		"123m456p789s1155z", "2468m2468p2468s3z", "1357m1357p1357s4z", "99p222333444z77z",
	}, "9m", "")
	g.Wall = nil
	apply(t, g, 0, "d:m9")
	last := g.Last
	if last == nil || last.Kind != "draw" {
		t.Fatalf("last %+v", last)
	}
	if !slices.Equal(last.Tenpai, []bool{true, false, false, true}) {
		t.Errorf("tenpai %v", last.Tenpai)
	}
	if !slices.Equal(last.Changes, []int{1500, -1500, -1500, 1500}) {
		t.Errorf("changes %v", last.Changes)
	}
	if last.Hands[1] != nil || len(last.Hands[0]) != 13 {
		t.Errorf("hands shown %v", last.Hands)
	}
	if g.dealer() != 0 || g.Honba != 1 {
		t.Errorf("dealer %d honba %d: a ready dealer deals again", g.dealer(), g.Honba)
	}
}

func TestChankan(t *testing.T) {
	g := setup(t, [4]string{
		"222333444m5p", "23m456p789s11555z", "5678m1379p1357s4z", "99p222333444z77z",
	}, "1m", "")
	g.Players[0].Melds = []Meld{{Kind: "pon", Tiles: tiles("111m"), From: 2}}
	if legal := g.Legal(0); !slices.Contains(legal, "kakan:m1") {
		t.Fatalf("seat 0 may %v", legal)
	}
	apply(t, g, 0, "kakan:m1")
	if g.Phase != PhaseCall || !slices.Equal(g.Legal(1), []string{"ron", "skip"}) {
		t.Fatalf("phase %s seat 1 may %v", g.Phase, g.Legal(1))
	}
	apply(t, g, 1, "ron")
	if g.Last.Kind != "ron" || !slices.ContainsFunc(g.Last.Score.Yaku, func(y Yaku) bool { return y.Name == "Chankan" }) {
		t.Errorf("last %+v", g.Last)
	}
}

func TestKanTurnsADoraIndicator(t *testing.T) {
	g := setup(t, [4]string{
		"222333444m5p", "23m456p789s11555z", "5678m1379p1357s4z", "99p222333444z77z",
	}, "1m", "")
	g.Players[0].Melds = []Meld{{Kind: "pon", Tiles: tiles("111m"), From: 2}}
	g.Players[1].Hand = tiles("2378m456p789s1155z")[:13]
	wall := len(g.Wall)
	apply(t, g, 0, "kakan:m1")
	if g.Phase != PhaseDiscard || g.Kans != 1 || len(g.indicators()) != 2 || len(g.Wall) != wall-1 || !g.Rinshan {
		t.Fatalf("phase %s kans %d wall %d", g.Phase, g.Kans, len(g.Wall))
	}
	if m := g.Players[0].Melds[0]; m.Kind != "kakan" || len(m.Tiles) != 4 {
		t.Errorf("meld %+v", m)
	}
}

func TestGameEndsAfterEastFour(t *testing.T) {
	g := newGame(t, "east", 5)
	g.Round = 3
	g.endHand(false, false)
	if g.Result() == nil {
		t.Fatal("game goes on after East 4")
	}
	g = newGame(t, "south", 5)
	g.Round = 3
	g.endHand(false, false)
	if g.Result() != nil || g.roundName() != "South 1" {
		t.Fatalf("south game: %s", g.roundName())
	}
	g = newGame(t, "east", 5)
	g.Players[2].Points = -100
	g.endHand(false, false)
	if g.Result() == nil {
		t.Fatal("game goes on with a player below zero")
	}
}
