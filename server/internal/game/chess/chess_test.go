package chess

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// fromFEN starts a game from a position, with seat 0 playing White.
func fromFEN(t *testing.T, fen string) *Game {
	t.Helper()
	g := &Game{White: 0, Level: "easy"}
	if err := g.setUp(fen); err != nil {
		t.Fatal(err)
	}
	return g
}

func newGame(t *testing.T, opts game.Options) *Game {
	t.Helper()
	g, err := Engine{}.New(2, opts, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// play makes moves for whichever seat is to move.
func play(t *testing.T, g *Game, moves ...string) {
	t.Helper()
	for _, m := range moves {
		if err := g.Apply(g.seatToMove(), m, nil); err != nil {
			t.Fatalf("%s: %v (legal %v)", m, err, g.Legal(g.seatToMove()))
		}
	}
}

func view(g *Game) View { return g.View(0).(View) }

func lastSAN(g *Game) string { return g.history[len(g.history)-1] }

// perft counts the move paths depth half-moves deep: the standard check
// of a move generator against known counts.
func perft(p *position, depth int) int {
	moves := p.legalMoves()
	if depth == 1 {
		return len(moves)
	}
	n := 0
	for _, m := range moves {
		next := p.play(m)
		n += perft(&next, depth-1)
	}
	return n
}

func TestPerft(t *testing.T) {
	// Counts from the Chess Programming Wiki's perft results page.
	for _, c := range []struct {
		name, fen string
		counts    []int
	}{
		{"start", startFEN, []int{20, 400, 8902, 197281}},
		{"kiwipete", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", []int{48, 2039, 97862}},
		{"position 3", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", []int{14, 191, 2812, 43238}},
		{"position 4", "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", []int{6, 264, 9467}},
		{"position 5", "rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", []int{44, 1486, 62379}},
		{"position 6", "r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10", []int{46, 2079, 89890}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, err := parseFEN(c.fen)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.fen(); got != c.fen {
				t.Fatalf("FEN round trip: %q", got)
			}
			for i, want := range c.counts {
				if testing.Short() && want > 10_000 {
					break
				}
				if got := perft(&p, i+1); got != want {
					t.Fatalf("depth %d: %d paths, want %d", i+1, got, want)
				}
			}
		})
	}
}

func TestBadFEN(t *testing.T) {
	for _, fen := range []string{
		"",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP w KQkq - 0 1",
		"rnbqkbnr/pppppppp/9/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"rnbqkbnr/pppppppp/7/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"rnbqkbnr/ppppxppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"rnbqkbn2/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",  // nine squares, ending in a gap
		"rnbqkbnrp/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", // nine squares, ending in a piece
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR x KQkq - 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkx - 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq e4 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq e3x 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq i3 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - -1 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - x 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 y",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 0",
	} {
		if _, err := parseFEN(fen); err == nil {
			t.Errorf("%q should not parse", fen)
		}
	}
}

func TestEnPassantInFEN(t *testing.T) {
	for _, c := range []struct{ fen, capture string }{
		{"4k3/8/8/pP6/8/8/8/4K3 w - a6 0 1", "b5a6"},
		{"4k3/8/8/6Pp/8/8/8/4K3 w - h6 0 1", "g5h6"},
		{"4k3/8/8/8/Pp6/8/8/4K3 b - a3 0 1", "b4a3"},
		{"4k3/8/8/8/6pP/8/8/4K3 b - h3 0 1", "g4h3"},
	} {
		g := fromFEN(t, c.fen)
		if got := view(g).FEN; got != c.fen {
			t.Errorf("round trip: %q, want %q", got, c.fen)
		}
		if !slices.Contains(g.Legal(g.seatToMove()), c.capture) {
			t.Errorf("%s: en passant %s should be legal", c.fen, c.capture)
		}
	}
}

// TestTheCorner checks moves and attacks on a1, square 0.
func TestTheCorner(t *testing.T) {
	g := fromFEN(t, "7k/8/8/8/8/8/8/K6r w - - 0 1")
	if v := view(g); v.Check != "a1" {
		t.Fatalf("the rook checks the king on a1: %+v", v)
	}
	g = fromFEN(t, "7K/8/8/8/8/1k6/8/N7 b - - 0 1")
	if v := view(g); v.Check != "b3" {
		t.Fatalf("the knight on a1 checks b3: %+v", v)
	}
	g = fromFEN(t, "4k3/p7/8/8/8/1N6/8/4K3 w - - 0 1")
	if !slices.Contains(g.Legal(0), "b3a1") {
		t.Fatalf("the knight may go to a1: %v", g.Legal(0))
	}
	g = fromFEN(t, "4k3/8/8/8/8/8/p7/4K3 b - - 0 1")
	if !slices.Contains(g.Legal(1), "a2a1q") {
		t.Fatalf("Black promotes on a1: %v", g.Legal(1))
	}
}

func TestOpening(t *testing.T) {
	g := newGame(t, game.Options{"side": "white"})
	if g.White != 0 || !slices.Equal(g.ToMove(), []int{0}) || g.Legal(1) != nil {
		t.Fatal("the first seat plays White and moves first")
	}
	if legal := g.Legal(0); len(legal) != 20 || !slices.Contains(legal, "e2e4") || !slices.Contains(legal, "g1f3") {
		t.Fatalf("White's first moves: %v", legal)
	}
	for _, m := range []string{"e7e5", "e2e4"} {
		if err := g.Apply(1, m, nil); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("the second seat moving first, %s: %v", m, err)
		}
	}
	for _, bad := range []string{"e2e5", "e1e2", "e2e4q", "E2E4", "", "e2", "z9z9"} {
		if err := g.Apply(0, bad, nil); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	play(t, g, "e2e4", "e7e5", "g1f3")
	v := view(g)
	if v.FEN != "rnbqkbnr/pppp1ppp/8/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R b KQkq - 1 2" {
		t.Fatalf("FEN %q", v.FEN)
	}
	if !slices.Equal(v.History, []string{"e4", "e5", "Nf3"}) || v.Check != "" || v.End != "" || v.White != 0 {
		t.Fatalf("view %+v", v)
	}
	if g.Result() != nil || !slices.Equal(g.ToMove(), []int{1}) {
		t.Fatal("the game goes on with Black to move")
	}
}

func TestSides(t *testing.T) {
	g := newGame(t, game.Options{"side": "black"})
	if g.White != 1 || !slices.Equal(g.ToMove(), []int{1}) || g.Legal(0) != nil {
		t.Fatalf("the first seat plays Black, so the second moves first: white %d", g.White)
	}
	play(t, g, "e2e4")
	if !slices.Equal(g.ToMove(), []int{0}) || len(g.Legal(0)) != 20 || g.Legal(1) != nil {
		t.Fatalf("then the first seat moves Black: %v", g.ToMove())
	}
	seen := map[int]bool{}
	for i := range 20 {
		g, err := Engine{}.New(2, game.Options{"side": "random"}, rand.New(rand.NewPCG(uint64(i), 0)))
		if err != nil {
			t.Fatal(err)
		}
		seen[g.(*Game).White] = true
	}
	if !seen[0] || !seen[1] {
		t.Fatal("a random side should sometimes give White to each seat")
	}
	info := Engine{}.Info()
	if opts, err := info.CheckOptions(nil); err != nil || opts["side"] != "random" || opts["level"] != "easy" {
		t.Fatalf("defaults %v, %v", opts, err)
	}
	if _, err := info.CheckOptions(game.Options{"level": "grandmaster"}); err == nil {
		t.Fatal("unknown level accepted")
	}
	if _, err := (Engine{}).New(3, nil, nil); err == nil {
		t.Fatal("three players accepted")
	}
}

func TestCheckmate(t *testing.T) {
	g := newGame(t, game.Options{"side": "black"}) // seat 1 plays White
	play(t, g, "f2f3", "e7e5", "g2g4", "d8h4")
	v := view(g)
	if v.End != EndCheckmate || v.Check != "e1" || lastSAN(g) != "Qh4#" {
		t.Fatalf("fool's mate: %+v", v)
	}
	if res := g.Result(); res == nil || !slices.Equal(res.Winners, []int{0}) || res.Reason != "finished" {
		t.Fatalf("Black, the first seat, wins: %+v", res)
	}
	if g.ToMove() != nil || g.Legal(1) != nil {
		t.Fatal("nobody moves after mate")
	}
	if err := g.Apply(1, "a2a3", nil); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("a move after mate: %v", err)
	}
}

func TestCheck(t *testing.T) {
	g := fromFEN(t, "4k3/8/8/8/8/8/8/4K2R w K - 0 1")
	play(t, g, "h1h8")
	v := view(g)
	if lastSAN(g) != "Rh8+" || v.Check != "e8" || v.End != "" {
		t.Fatalf("check: %q, %+v", lastSAN(g), v)
	}
	// Black must get out of check: the king can't stay on the eighth rank.
	for _, m := range g.Legal(1) {
		if m[3] == '8' {
			t.Fatalf("Black may not stay in check with %s", m)
		}
	}
}

func TestCastling(t *testing.T) {
	g := fromFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	legal := g.Legal(0)
	if !slices.Contains(legal, "e1g1") || !slices.Contains(legal, "e1c1") {
		t.Fatalf("both castlings: %v", legal)
	}
	play(t, g, "e1g1")
	if v := view(g); !strings.HasPrefix(v.FEN, "r3k2r/8/8/8/8/8/8/R4RK1 b kq ") || lastSAN(g) != "O-O" {
		t.Fatalf("after short castling: %q, %q", v.FEN, lastSAN(g))
	}
	play(t, g, "e8c8")
	if v := view(g); !strings.HasPrefix(v.FEN, "2kr3r/8/8/8/8/8/8/R4RK1 w - ") || lastSAN(g) != "O-O-O" {
		t.Fatalf("after long castling: %q, %q", v.FEN, lastSAN(g))
	}

	// Not out of check, through an attacked square or into one.
	for fen, want := range map[string][]string{
		"4k3/8/8/8/8/8/4r3/R3K2R w KQ - 0 1": {},               // in check
		"4k3/8/8/8/8/8/5r2/R3K2R w KQ - 0 1": {"e1c1"},         // f1 attacked
		"4k3/8/8/8/8/8/6r1/R3K2R w KQ - 0 1": {"e1c1"},         // g1 attacked
		"4k3/8/8/8/8/8/1r6/R3K2R w KQ - 0 1": {"e1c1", "e1g1"}, // only b1 attacked: long castling is fine
		"4k3/8/8/8/8/8/3r4/R3K2R w KQ - 0 1": {"e1g1"},         // d1 attacked
		"4k3/8/8/8/8/8/8/RN2K1NR w KQ - 0 1": {},               // pieces in the way
		"4k3/8/8/8/8/8/8/R3K2R w - - 0 1":    {},               // no rights
	} {
		g := fromFEN(t, fen)
		var got []string
		for _, m := range g.Legal(0) {
			if m == "e1g1" || m == "e1c1" {
				got = append(got, m)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: castling %v, want %v", fen, got, want)
		}
	}

	// Moving the king or a rook, or losing a rook, gives up the right.
	for _, c := range []struct {
		moves  []string
		rights string
	}{
		{[]string{"e1e2"}, "kq"},
		{[]string{"h1h2"}, "Qkq"},
		{[]string{"a1a2"}, "Kkq"},
		{[]string{"a1a8"}, "Kk"}, // takes Black's rook too
		{[]string{"h1g1", "h8g8"}, "Qq"},
	} {
		g := fromFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
		play(t, g, c.moves...)
		if f := strings.Fields(view(g).FEN); f[2] != c.rights {
			t.Errorf("after %v: rights %q, want %q", c.moves, f[2], c.rights)
		}
	}
}

func TestEnPassant(t *testing.T) {
	g := fromFEN(t, "4k3/3p4/8/4P3/8/8/8/4K3 b - - 0 1")
	play(t, g, "d7d5")
	if f := strings.Fields(view(g).FEN); f[3] != "d6" {
		t.Fatalf("en passant square %q", f[3])
	}
	if !slices.Contains(g.Legal(0), "e5d6") {
		t.Fatalf("en passant should be legal: %v", g.Legal(0))
	}
	play(t, g, "e5d6")
	if v := view(g); !strings.HasPrefix(v.FEN, "4k3/8/3P4/8/8/8/8/4K3 b") || lastSAN(g) != "exd6" {
		t.Fatalf("after en passant: %q, %q", v.FEN, lastSAN(g))
	}

	// The chance lasts one move only.
	g = fromFEN(t, "4k3/3p4/8/4P3/8/8/8/4K3 b - - 0 1")
	play(t, g, "d7d5", "e1e2", "e8e7")
	if slices.Contains(g.Legal(0), "e5d6") {
		t.Fatal("en passant a move late")
	}

	// Not when it would leave the king in check along the rank.
	g = fromFEN(t, "8/8/8/8/k2Pp2Q/8/8/3K4 b - d3 0 1")
	if slices.Contains(g.Legal(1), "e4d3") {
		t.Fatal("en passant exposing the king")
	}
}

func TestPromotion(t *testing.T) {
	g := fromFEN(t, "8/4P3/8/8/8/8/k7/4K3 w - - 0 1")
	var promos []string
	for _, m := range g.Legal(0) {
		if strings.HasPrefix(m, "e7e8") {
			promos = append(promos, m)
		}
	}
	slices.Sort(promos)
	if !slices.Equal(promos, []string{"e7e8b", "e7e8n", "e7e8q", "e7e8r"}) {
		t.Fatalf("promotions %v", promos)
	}
	if err := g.Apply(0, "e7e8", nil); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("a promotion must name its piece: %v", err)
	}
	play(t, g, "e7e8n")
	if v := view(g); !strings.HasPrefix(v.FEN, "4N3/8/8/8/8/8/k7/4K3 b") || lastSAN(g) != "e8=N" {
		t.Fatalf("after promotion: %q, %q", v.FEN, lastSAN(g))
	}

	g = fromFEN(t, "3r3k/4P3/8/8/8/8/8/4K3 w - - 0 1")
	play(t, g, "e7d8q")
	if lastSAN(g) != "exd8=Q+" {
		t.Fatalf("capturing promotion with check: %q", lastSAN(g))
	}
}

func TestSANTellsPiecesApart(t *testing.T) {
	for _, c := range []struct {
		fen, move, want string
	}{
		{"4k3/8/8/8/8/8/4K3/R6R w - - 0 1", "a1d1", "Rad1"},
		{"4k3/8/8/8/8/8/4K3/R6R w - - 0 1", "h1f1", "Rhf1"},
		{"4k3/8/8/8/8/8/8/R3K2R w - - 0 1", "a1d1", "Rd1"}, // the king blocks the other rook
		{"4k3/8/8/R7/8/8/8/R3K3 w - - 0 1", "a1a3", "R1a3"},
		{"4k3/8/8/8/8/8/8/1N2KN2 w - - 0 1", "b1d2", "Nbd2"},
		{"4k3/p7/8/8/8/8/8/1N2K3 w - - 0 1", "b1d2", "Nd2"},
		{"8/8/1k6/8/4Q2Q/8/8/K6Q w - - 0 1", "h4e1", "Qh4e1"},
		{"4k3/8/8/8/8/3p4/8/2N1K3 w - - 0 1", "c1d3", "Nxd3"},
		{"4k3/8/8/8/8/8/3p4/4K3 w - - 0 1", "e1d2", "Kxd2"},
		{"4k3/8/8/3p4/4P3/8/8/4K3 w - - 0 1", "e4d5", "exd5"},
	} {
		g := fromFEN(t, c.fen)
		play(t, g, c.move)
		if got := lastSAN(g); got != c.want {
			t.Errorf("%s in %s: %q, want %q", c.move, c.fen, got, c.want)
		}
	}
}

func TestStalemate(t *testing.T) {
	g := fromFEN(t, "7k/8/4Q3/8/8/8/8/K7 w - - 0 1")
	play(t, g, "e6e7")
	if g.end != "" {
		t.Fatal("Qe7 leaves Black Kg8")
	}
	g = fromFEN(t, "7k/8/4Q3/8/8/8/8/K7 w - - 0 1")
	play(t, g, "e6f7")
	if g.end != EndStalemate || view(g).Check != "" {
		t.Fatalf("stalemate: %q", g.end)
	}
	if res := g.Result(); res == nil || len(res.Winners) != 0 {
		t.Fatalf("a draw: %+v", res)
	}
}

func TestRepetition(t *testing.T) {
	g := newGame(t, game.Options{"side": "white"})
	shuffle := []string{"g1f3", "g8f6", "f3g1", "f6g8"}
	play(t, g, shuffle...)
	play(t, g, shuffle[:3]...)
	if g.end != "" {
		t.Fatal("drawn too early")
	}
	play(t, g, shuffle[3])
	if g.end != EndRepetition || len(g.Result().Winners) != 0 {
		t.Fatalf("the third time the start position comes round: %q", g.end)
	}

	// Positions differ if castling rights differ.
	g = fromFEN(t, "r3k3/8/8/8/8/8/8/4K2R w Kq - 0 1")
	play(t, g, "h1h2", "a8a7", "h2h1", "a7a8", "h1h2", "a8a7", "h2h1", "a7a8")
	if g.end != "" {
		t.Fatalf("the start had castling rights, so its pieces have stood so only twice without them: %q", g.end)
	}
	play(t, g, "h1h2", "a8a7")
	if g.end != EndRepetition {
		t.Fatalf("the position after the rook moves comes round a third time: %q", g.end)
	}
}

// TestRepetitionAndEnPassant checks that a position with an en passant
// capture on offer differs from the same pieces without one, and that a
// double step with no capture to follow changes nothing.
func TestRepetitionAndEnPassant(t *testing.T) {
	kings := []string{"e8d8", "e1f1", "d8e8", "f1e1"}

	// Black's pawn on d4 could take on e3 after e2e4.
	g := fromFEN(t, "4k3/8/8/8/3p4/8/4P3/4K3 w - - 0 1")
	play(t, g, "e2e4")
	play(t, g, kings...)
	play(t, g, kings...)
	if g.end != "" {
		t.Fatal("the first position offered en passant, so it has come round only twice since")
	}
	play(t, g, kings[0])
	if g.end != EndRepetition {
		t.Fatalf("the position after Kd8 comes round a third time: %q", g.end)
	}

	// Nothing can take on e3 here, so the first position counts.
	g = fromFEN(t, "4k3/8/8/8/8/p7/4P3/4K3 w - - 0 1")
	play(t, g, "e2e4")
	play(t, g, kings...)
	play(t, g, kings...)
	if g.end != EndRepetition {
		t.Fatalf("no en passant was possible, so this is the third time: %q", g.end)
	}
}

func TestFiftyMoves(t *testing.T) {
	g := fromFEN(t, "4k3/8/8/8/8/8/8/R3K3 w - - 99 80")
	play(t, g, "a1a2")
	if g.end != EndFiftyMoves {
		t.Fatalf("fifty moves: %q", g.end)
	}
	// A capture or pawn move starts the count again.
	g = fromFEN(t, "4k3/8/8/8/8/8/P7/4K3 w - - 99 80")
	play(t, g, "a2a3")
	if g.end != "" || strings.Fields(view(g).FEN)[4] != "0" {
		t.Fatalf("a pawn move: %q, %q", g.end, view(g).FEN)
	}
	// Mate on the hundredth half-move still wins.
	g = fromFEN(t, "7k/8/6K1/8/8/8/8/R7 w - - 99 80")
	play(t, g, "a1a8")
	if g.end != EndCheckmate {
		t.Fatalf("mate comes first: %q", g.end)
	}
}

func TestInsufficientMaterial(t *testing.T) {
	for fen, dead := range map[string]bool{
		"4k3/8/8/8/8/8/8/4K3 w - - 0 1":     true,  // kings
		"4k3/8/8/8/8/8/8/2B1K3 w - - 0 1":   true,  // a bishop
		"4k3/8/8/8/8/8/8/1N2K3 w - - 0 1":   true,  // a knight
		"2b1k3/8/8/8/8/8/8/2B1K3 w - - 0 1": false, // bishops on both colours
		"3bk3/8/8/8/8/8/8/2B1K3 w - - 0 1":  true,  // bishops on one colour
		"1n2k3/8/8/8/8/8/8/1N2K3 w - - 0 1": false, // a knight each can still mate
		"4k3/8/8/8/8/8/8/1NN1K3 w - - 0 1":  false, // two knights
		"4k3/8/8/8/8/8/P7/4K3 w - - 0 1":    false, // a pawn
	} {
		p, err := parseFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.deadDraw(); got != dead {
			t.Errorf("%s: dead %v, want %v", fen, got, dead)
		}
	}

	g := fromFEN(t, "4k3/8/8/8/8/8/3r4/4K3 w - - 0 1")
	play(t, g, "e1d2")
	if g.end != EndNoMaterial || len(g.Result().Winners) != 0 {
		t.Fatalf("taking the last rook: %q", g.end)
	}
}

func TestDrawsOnTimeout(t *testing.T) {
	for _, c := range []struct {
		fen           string
		whiteFlagDraw bool // White runs out of time: a draw?
		blackFlagDraw bool
	}{
		{"4k3/8/8/8/8/8/P7/4K3 w - - 0 1", true, false},     // Black has a lone king
		{"4k3/8/8/8/8/8/8/1N2K3 w - - 0 1", true, true},     // a knight can't mate a bare king
		{"4k3/4p3/8/8/8/8/8/1N2K3 w - - 0 1", false, false}, // but can with a pawn in the way
		{"4kb2/8/8/8/8/8/8/1N2K3 w - - 0 1", false, false},
		{"4kr2/8/8/8/8/8/8/2B1K3 w - - 0 1", false, true}, // a bishop can't mate past a rook
		{"4kn2/8/8/8/8/8/8/2B1K3 w - - 0 1", false, false},
		{"3bk3/8/8/8/8/8/8/2B1K3 w - - 0 1", true, true},    // bishops on one colour
		{"4k1b1/8/8/8/8/8/8/2B1K3 w - - 0 1", false, false}, // and on both
		{"4k3/8/8/8/8/8/8/1NB1K3 w - - 0 1", true, false},
		{"4k3/8/8/8/8/8/8/1NN1K3 w - - 0 1", true, false},    // two knights, with help
		{"4k3/8/8/8/8/8/8/2B1KB2 w - - 0 1", true, false},    // bishops on both colours
		{"2b1kb2/8/8/8/8/8/8/2B1K3 w - - 0 1", false, false}, // Black's bishops on both colours
	} {
		g := fromFEN(t, c.fen)
		if got := g.DrawsOnTimeout(0); got != c.whiteFlagDraw {
			t.Errorf("%s: White out of time draws %v, want %v", c.fen, got, c.whiteFlagDraw)
		}
		if got := g.DrawsOnTimeout(1); got != c.blackFlagDraw {
			t.Errorf("%s: Black out of time draws %v, want %v", c.fen, got, c.blackFlagDraw)
		}
	}
}

func TestSaveAndLoad(t *testing.T) {
	g := newGame(t, game.Options{"side": "black", "level": "hard"})
	play(t, g, "e2e4", "d7d5", "e4d5", "g8f6", "f1b5", "c7c6")
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"white":1,"level":"hard","moves":["e2e4","d7d5","e4d5","g8f6","f1b5","c7c6"]}`; string(data) != want {
		t.Fatalf("saved %s", data)
	}
	loaded, err := Engine{}.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	l := loaded.(*Game)
	if a, b := view(g), view(l); a.FEN != b.FEN || !slices.Equal(a.History, b.History) || a.White != b.White {
		t.Fatalf("loaded %+v, want %+v", b, a)
	}
	if !slices.Equal(l.Legal(1), g.Legal(1)) || l.Level != "hard" {
		t.Fatal("the loaded game plays on the same")
	}

	// The repetition count comes back too.
	g = newGame(t, game.Options{"side": "white"})
	play(t, g, "g1f3", "g8f6", "f3g1", "f6g8", "g1f3", "g8f6", "f3g1")
	data, _ = json.Marshal(g)
	loaded, _ = Engine{}.Load(data)
	play(t, loaded.(*Game), "f6g8")
	if loaded.(*Game).end != EndRepetition {
		t.Fatal("repetition after loading")
	}

	for _, bad := range []string{
		`{"white":0,"level":"easy","moves":["e2e5"]}`,
		`{"white":2,"level":"easy","moves":[]}`,
		`{"white":0,"level":"silly","moves":[]}`,
		`{"white":0,"level":"easy","moves":["f2f3","e7e5","g2g4","d8h4","a2a3"]}`,
		`[]`,
	} {
		if _, err := (Engine{}).Load([]byte(bad)); err == nil {
			t.Errorf("%s should not load", bad)
		}
	}
}
