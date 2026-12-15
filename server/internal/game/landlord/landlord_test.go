package landlord

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

// dice returns a generator whose first roll is a and b.
func dice(t *testing.T, a, b int) *rand.Rand {
	t.Helper()
	for seed := uint64(0); seed < 10000; seed++ {
		r := rng(seed)
		if r.IntN(6) == a-1 && r.IntN(6) == b-1 {
			return rng(seed)
		}
	}
	t.Fatal("no seed")
	return nil
}

func newGame(t *testing.T, players int, opts game.Options) *Game {
	t.Helper()
	if opts == nil {
		opts = game.Options{"limit": "none", "trading": "on"}
	}
	g, err := Engine{}.New(players, opts, rng(1))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

func apply(t *testing.T, g *Game, seat int, move string, r *rand.Rand) {
	t.Helper()
	if r == nil {
		r = rng(1)
	}
	if err := g.Apply(seat, move, r); err != nil {
		t.Fatalf("seat %d %s: %v; legal %v", seat, move, err, g.Legal(seat))
	}
}

func cash(g *Game) int {
	n := 0
	for _, p := range g.Players {
		n += p.Cash
	}
	return n
}

func TestBoard(t *testing.T) {
	if Board[0].Kind != KindStart || Board[10].Kind != KindJail || Board[20].Kind != KindParking || Board[30].Kind != KindGoToJail {
		t.Fatal("corners")
	}
	n := 0
	for sq := range Board {
		if ownable(sq) {
			n++
		}
	}
	if n != 28 {
		t.Fatalf("%d deeds", n)
	}
	for g, sqs := range groups {
		if len(sqs) < 2 || len(sqs) > 3 {
			t.Errorf("group %d: %v", g, sqs)
		}
	}
	if s := Board[19]; s.Name != "Saffron Rise" || s.Price != 200 || s.Rent[0] != 16 || s.Rent[1] != 80 || s.Rent[4] != 800 || s.House != 100 {
		t.Fatalf("%+v", s)
	}
}

func TestNew(t *testing.T) {
	g := newGame(t, 4, nil)
	if len(g.Players) != 4 || g.Players[2].Cash != 1500 || g.Owner[1] != -1 || g.Turn != 0 || g.Phase != PhaseRoll || g.Lap != 1 {
		t.Fatalf("%+v", g)
	}
	if len(g.Luck) != len(luckCards) || len(g.Post) != len(postCards) {
		t.Fatal("decks")
	}
	if !slices.Equal(g.Legal(0), []string{"roll"}) || g.Legal(1) != nil {
		t.Fatalf("%v", g.Legal(0))
	}
	for _, n := range []int{1, 7} {
		if _, err := (Engine{}).New(n, game.Options{"limit": "none"}, rng(1)); err == nil {
			t.Errorf("%d players", n)
		}
	}
}

func TestRent(t *testing.T) {
	g := newGame(t, 2, nil)
	g.Owner[1] = 0
	if g.Rent(1, 7) != 2 {
		t.Fatal("base rent")
	}
	g.Owner[3] = 0
	if g.Rent(1, 7) != 4 || g.Rent(3, 7) != 8 {
		t.Fatal("a whole group doubles")
	}
	g.Houses[3] = 2
	if g.Rent(3, 7) != 60 {
		t.Fatal("two houses")
	}
	g.Houses[3] = hotel
	if g.Rent(3, 7) != 450 {
		t.Fatal("hotel")
	}
	for i, sq := range []int{5, 15, 25, 35} {
		g.Owner[sq] = 1
		if r := g.Rent(5, 7); r != 25<<i {
			t.Fatalf("%d stations: %d", i+1, r)
		}
	}
	g.Owner[12] = 0
	if g.Rent(12, 7) != 28 {
		t.Fatal("one utility")
	}
	g.Owner[28] = 0
	if g.Rent(12, 7) != 70 {
		t.Fatal("both utilities")
	}
	g.Mortgaged[12] = true
	if g.Rent(12, 7) != 0 {
		t.Fatal("mortgaged")
	}
}

func TestBuyingAndRent(t *testing.T) {
	g := newGame(t, 2, nil)
	apply(t, g, 0, "roll", dice(t, 2, 4)) // to Elm Street, 6
	if g.Players[0].Pos != 6 || g.Phase != PhaseBuy || !slices.Equal(g.Legal(0)[:2], []string{"buy", "auction"}) {
		t.Fatalf("%+v %v", g.Players[0], g.Legal(0))
	}
	apply(t, g, 0, "buy", nil)
	if g.Owner[6] != 0 || g.Players[0].Cash != 1400 || g.Turn != 1 || g.Phase != PhaseRoll {
		t.Fatalf("%+v", g)
	}
	apply(t, g, 1, "roll", dice(t, 1, 5))
	if g.Players[1].Pos != 6 || g.Players[1].Cash != 1494 || g.Players[0].Cash != 1406 || g.Turn != 0 {
		t.Fatalf("rent: %+v", g.Players)
	}
}

func TestDoublesAndJail(t *testing.T) {
	g := newGame(t, 2, nil)
	g.Owner[6] = 1 // nothing to buy at 6
	apply(t, g, 0, "roll", dice(t, 3, 3))
	if g.Turn != 0 || g.Phase != PhaseRoll || g.Doubles != 1 {
		t.Fatalf("no second roll: %+v", g)
	}
	g.Doubles = 2
	apply(t, g, 0, "roll", dice(t, 2, 2))
	p := g.Players[0]
	if !p.InJail || p.Pos != jailSquare || g.Turn != 1 {
		t.Fatalf("three doubles: %+v", p)
	}
	g.Turn = 0
	if got := g.Legal(0); !slices.Equal(got[:2], []string{"roll", "pay"}) {
		t.Fatalf("%v", got)
	}
	apply(t, g, 0, "roll", dice(t, 1, 2))
	if !g.Players[0].InJail || g.Players[0].JailTries != 1 || g.Turn != 1 {
		t.Fatal("left jail without a double")
	}
	g.Turn = 0
	g.Players[0].JailTries = 2
	apply(t, g, 0, "roll", dice(t, 1, 2)) // the third try: pay and move
	if p := g.Players[0]; p.InJail || p.Pos != 13 || p.Cash != 1500-6-50 || g.Phase != PhaseBuy {
		t.Fatalf("%+v", p)
	}

	h := newGame(t, 2, nil)
	h.Players[0].Pos = 27
	apply(t, h, 0, "roll", dice(t, 1, 2)) // Go to Jail at 30
	if p := h.Players[0]; !p.InJail || p.Pos != jailSquare || p.Cash != 1500 || h.Turn != 1 {
		t.Fatalf("%+v", p)
	}
	h.Turn = 0
	apply(t, h, 0, "pay", nil)
	if p := h.Players[0]; p.InJail || p.Cash != 1450 || h.Phase != PhaseRoll || h.Turn != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestPassingStartAndTax(t *testing.T) {
	g := newGame(t, 2, nil)
	g.Players[0].Pos = 36
	apply(t, g, 0, "roll", dice(t, 1, 1)) // to 38: Luxury Tax
	if g.Players[0].Cash != 1400 {
		t.Fatalf("%d", g.Players[0].Cash)
	}
	g.Owner[1], g.Owner[3] = 1, 1
	apply(t, g, 0, "roll", dice(t, 1, 2)) // a double: 38 → 1, Mill Lane
	if g.Players[0].Pos != 1 || g.Players[0].Cash != 1400+200-4 {
		t.Fatalf("%+v", g.Players[0])
	}
}

func TestCards(t *testing.T) {
	g := newGame(t, 2, nil)
	g.Players[0].Pos = 5
	g.Luck = []int{0, 1, 2}               // Advance to Start first
	apply(t, g, 0, "roll", dice(t, 1, 1)) // to 7, Luck
	if g.Players[0].Pos != 0 || g.Players[0].Cash != 1700 || g.Drawn != luckCards[0].Text || !slices.Equal(g.Luck, []int{1, 2, 0}) {
		t.Fatalf("%+v %v", g.Players[0], g.Luck)
	}

	g = newGame(t, 2, nil)
	g.Players[0].Pos = 5
	g.Luck = []int{7, 3}                  // get out of jail free
	apply(t, g, 0, "roll", dice(t, 1, 1)) // the double rolls again
	if !slices.Equal(g.Players[0].JailCards, []string{"luck"}) || !slices.Equal(g.Luck, []int{3}) || g.Turn != 0 {
		t.Fatalf("%+v %v", g.Players[0], g.Luck)
	}
	g.Players[0].InJail = true
	apply(t, g, 0, "card", nil)
	if g.Players[0].InJail || len(g.Players[0].JailCards) != 0 || !slices.Equal(g.Luck, []int{3, 7}) {
		t.Fatalf("%+v %v", g.Players[0], g.Luck)
	}

	// Birthday: everyone pays what they can.
	g = newGame(t, 3, nil)
	g.Players[2].Cash = 4
	g.Post = []int{8}
	g.Players[0].Pos = 15
	apply(t, g, 0, "roll", dice(t, 1, 1)) // 17: Post
	if g.Players[0].Cash != 1514 || g.Players[2].Cash != 0 || g.Players[1].Cash != 1490 {
		t.Fatalf("%+v", g.Players)
	}

	// Nearest station, owned: twice the rent.
	g = newGame(t, 2, nil)
	g.Owner[25] = 1
	g.Luck = []int{4}
	g.Players[0].Pos = 19
	apply(t, g, 0, "roll", dice(t, 1, 2)) // 22: Luck → South Station
	if g.Players[0].Pos != 25 || g.Players[0].Cash != 1450 || g.Players[1].Cash != 1550 {
		t.Fatalf("%+v", g.Players)
	}
}

func TestAuction(t *testing.T) {
	g := newGame(t, 3, nil)
	apply(t, g, 0, "roll", dice(t, 2, 4))
	apply(t, g, 0, "auction", nil)
	if g.Phase != PhaseAuction || g.Auction.Turn != 1 || !slices.Equal(g.Legal(1), []string{"bid:10", "bid:50", "bid:100", "pass"}) {
		t.Fatalf("%+v %v", g.Auction, g.Legal(1))
	}
	apply(t, g, 1, "bid:50", nil)
	apply(t, g, 2, "pass", nil)
	apply(t, g, 0, "bid:60", nil)
	apply(t, g, 1, "pass", nil)
	if g.Owner[6] != 0 || g.Players[0].Cash != 1440 || g.Auction != nil || g.Turn != 1 {
		t.Fatalf("%+v %+v", g.Owner[6], g.Players[0])
	}

	g = newGame(t, 2, nil)
	apply(t, g, 0, "roll", dice(t, 2, 4))
	apply(t, g, 0, "auction", nil)
	apply(t, g, 1, "pass", nil)
	apply(t, g, 0, "pass", nil)
	if g.Owner[6] != -1 || g.Turn != 1 {
		t.Fatal("nobody bid")
	}
}

func TestBuilding(t *testing.T) {
	g := newGame(t, 2, nil)
	g.Owner[1] = 0
	if slices.ContainsFunc(g.Legal(0), func(m string) bool { return m == "build:1" }) {
		t.Fatal("built without the whole group")
	}
	g.Owner[3] = 0
	apply(t, g, 0, "build:1", nil)
	if slices.Contains(g.Legal(0), "build:1") || !slices.Contains(g.Legal(0), "build:3") {
		t.Fatalf("build evenly: %v", g.Legal(0))
	}
	if slices.Contains(g.Legal(0), "mortgage:3") {
		t.Fatal("mortgaged in a built group")
	}
	apply(t, g, 0, "build:3", nil)
	apply(t, g, 0, "sell:1", nil)
	if slices.Contains(g.Legal(0), "sell:1") {
		t.Fatal("sell evenly")
	}
	if g.Players[0].Cash != 1500-100+25 || g.Houses[1] != 0 || g.Houses[3] != 1 {
		t.Fatalf("%+v %v", g.Players[0], g.Houses[:4])
	}
	apply(t, g, 0, "sell:3", nil)
	apply(t, g, 0, "mortgage:1", nil)
	if g.Players[0].Cash != 1500-100+50+30 || slices.Contains(g.Legal(0), "build:3") {
		t.Fatalf("%+v", g.Players[0])
	}
	apply(t, g, 0, "unmortgage:1", nil)
	if g.Players[0].Cash != 1480-33 || g.Mortgaged[1] {
		t.Fatalf("%+v", g.Players[0])
	}
}

func TestDebtAndBankruptcy(t *testing.T) {
	g := newGame(t, 3, nil)
	g.Owner[39], g.Owner[37], g.Houses[39], g.Houses[37] = 1, 1, hotel, hotel
	g.Owner[5] = 0
	g.Players[0].Pos = 33
	g.Players[0].Cash = 300
	apply(t, g, 0, "roll", dice(t, 2, 4)) // Crescent Hill with a hotel: $2,000
	if g.Phase != PhaseDebt || g.Debt.Amount != 2000 || g.Debt.To != 1 {
		t.Fatalf("%+v", g.Debt)
	}
	if got := g.Legal(0); !slices.Equal(got, []string{"bankrupt", "mortgage:5"}) {
		t.Fatalf("%v", got)
	}
	apply(t, g, 0, "mortgage:5", nil)
	before := cash(g)
	apply(t, g, 0, "bankrupt", nil)
	if !g.Players[0].Bankrupt || g.Owner[5] != 1 || !g.Mortgaged[5] || g.Players[1].Cash != 1500+400 || g.Turn != 1 || cash(g) != before {
		t.Fatalf("%+v %v", g.Players, g.Owner[5])
	}
	if g.Over {
		t.Fatal("two players left")
	}
	// The last two: one more bankruptcy ends it.
	g.Turn = 2
	g.Phase = PhaseDebt
	g.Debt = &Debt{Amount: 5000, To: -1}
	apply(t, g, 2, "bankrupt", nil)
	if res := g.Result(); !g.Over || !slices.Equal(res.Winners, []int{1}) || res.Scores[0] != 0 {
		t.Fatalf("%+v", res)
	}
	if g.ToMove() != nil {
		t.Fatal("play goes on")
	}
}

func TestDebtPaid(t *testing.T) {
	g := newGame(t, 2, nil)
	g.Owner[6] = 1
	g.Owner[1] = 0
	g.Players[0].Cash = 3
	apply(t, g, 0, "roll", dice(t, 2, 4)) // $6 rent
	apply(t, g, 0, "mortgage:1", nil)
	apply(t, g, 0, "pay", nil)
	if g.Players[0].Cash != 27 || g.Players[1].Cash != 1506 || g.Turn != 1 || g.Debt != nil {
		t.Fatalf("%+v", g)
	}
}

func TestTrading(t *testing.T) {
	g := newGame(t, 3, nil)
	g.Owner[1], g.Owner[3], g.Owner[6] = 0, 1, 2
	for _, bad := range []string{
		"offer:0:0:1:0:3",   // to themselves
		"offer:1:0:3:0:1",   // not theirs to give
		"offer:1:2000:1:0:", // more cash than they have
		"offer:1:0::0:",     // nothing at all
		"offer:1:0:1:0:6",   // seat 1 doesn't own 6
		"offer:1:x:1:0:3",
		"offer:1:0:1:0",
	} {
		if err := g.Apply(0, bad, rng(1)); !errors.Is(err, game.ErrIllegal) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if err := g.Apply(1, "offer:0:0:3:0:1", rng(1)); err == nil {
		t.Error("offer out of turn")
	}
	apply(t, g, 0, "offer:1:50:1:0:3", nil)
	if g.Phase != PhaseTrade || !slices.Equal(g.ToMove(), []int{1}) || !slices.Equal(g.Legal(1), []string{"accept", "reject"}) {
		t.Fatalf("%+v", g)
	}
	apply(t, g, 1, "reject", nil)
	if g.Phase != PhaseRoll || g.Owner[1] != 0 {
		t.Fatal("rejected")
	}
	apply(t, g, 0, "offer:1:50::0:3", nil)
	apply(t, g, 1, "accept", nil)
	if g.Owner[3] != 0 || g.Players[0].Cash != 1450 || g.Players[1].Cash != 1550 || g.Turn != 0 {
		t.Fatalf("%+v", g)
	}
	// Built groups can't be traded, and three offers a turn at most.
	g.Houses[1] = 1
	if err := g.Apply(0, "offer:2:0:3:0:", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error("traded a built group")
	}
	g.Houses[1] = 0
	apply(t, g, 0, "offer:2:1::0:", nil)
	apply(t, g, 2, "reject", nil)
	if err := g.Apply(0, "offer:2:1::0:", rng(1)); !errors.Is(err, game.ErrIllegal) || g.View(0).(View).CanOffer {
		t.Error("a fourth offer")
	}

	off := newGame(t, 2, game.Options{"limit": "none", "trading": "off"})
	off.Owner[1] = 0
	if err := off.Apply(0, "offer:1:0:1:0:", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error("traded with trading off")
	}
}

func TestLapLimit(t *testing.T) {
	g := newGame(t, 2, game.Options{"limit": "20", "trading": "on"})
	g.Lap = 20
	g.Turn = 1
	g.Owner[39] = 0
	g.Players[1].Pos = 1
	apply(t, g, 1, "roll", dice(t, 1, 2))
	// After seat 1's turn the 21st lap would start: the game ends.
	if !g.Over || g.Winner != 0 || g.Result().Scores[0] != 1500+400 {
		t.Fatalf("%+v %+v", g, g.Result())
	}
}

func TestViewAndLoad(t *testing.T) {
	g := newGame(t, 3, nil)
	v := g.View(0).(View)
	if !v.CanOffer || len(v.Worth) != 3 || v.Worth[0] != 1500 {
		t.Fatalf("%+v", v)
	}
	if g.View(1).(View).CanOffer {
		t.Error("offer out of turn")
	}
	data, _ := json.Marshal(g)
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatal(err)
	}
	if _, err := (Engine{}).Load([]byte(`{"players":[]}`)); err == nil {
		t.Error("bad game loaded")
	}
}

func TestBot(t *testing.T) {
	g := newGame(t, 2, nil)
	apply(t, g, 0, "roll", dice(t, 2, 4))
	if m := (Engine{}).BotMove(g, 0, nil); m != "buy" {
		t.Errorf("didn't buy: %s", m)
	}
	g.Players[0].Cash = 120
	if m := (Engine{}).BotMove(g, 0, nil); m != "auction" {
		t.Errorf("spent its last cash: %s", m)
	}
	// A trade that hands it a group is worth taking.
	g = newGame(t, 2, nil)
	g.Owner[1], g.Owner[3] = 1, 0
	apply(t, g, 0, "offer:1:0:3:100:", nil)
	if m := (Engine{}).BotMove(g, 1, nil); m != "accept" {
		t.Errorf("%s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for players := 2; players <= 6; players++ {
		for seed := range uint64(4) {
			g := newGame(t, players, nil)
			r := rng(seed)
			total := 0
			for step := 0; g.Result() == nil; step++ {
				if step > 100000 {
					t.Fatalf("%d players: no end at lap %d", players, g.Lap)
				}
				seat := g.ToMove()[0]
				m := Engine{}.BotMove(g, seat, r)
				if err := g.Apply(seat, m, r); err != nil {
					t.Fatalf("%s: %v", m, err)
				}
				total++
			}
			t.Logf("%d players: lap %d, winner %d, %d moves", players, g.Lap, g.Winner, total)
		}
	}
}

func TestBotOffers(t *testing.T) {
	g := newGame(t, 2, nil)
	g.Owner[1], g.Owner[3] = 0, 1                // seat 0 lacks Tanner Row
	g.Owner[6], g.Owner[8], g.Owner[9] = 1, 1, 0 // seat 1 lacks Birch Road
	if m := (Engine{}).BotMove(g, 0, nil); m != "offer:1:0:9:0:3" {
		t.Fatalf("swap: %s", m)
	}
	apply(t, g, 0, "offer:1:0:9:0:3", nil)
	if m := (Engine{}).BotMove(g, 1, nil); m != "accept" {
		t.Fatalf("a swap that completes both groups: %s", m)
	}
	apply(t, g, 1, "accept", nil)
	// One offer a turn: now it builds or rolls.
	if m := (Engine{}).BotMove(g, 0, nil); m != "build:1" {
		t.Fatalf("%s", m)
	}
}
