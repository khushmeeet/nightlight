package chess

import (
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// TestCheckFindsBrokenBoards breaks the board in ways a saved game can't
// show, since a chess game is saved as its moves alone.
func TestCheckFindsBrokenBoards(t *testing.T) {
	for want, breakIt := range map[string]func(*Game){
		"0 kings":               func(g *Game) { g.pos.board[g.pos.king(white)] = empty },
		"a pawn on":             func(g *Game) { g.pos.board[0] = 'P' },
		"that just moved is in": func(g *Game) { g.pos.board[3], g.pos.board[g.pos.king(black)-8] = empty, 'Q' },
		"the legal moves noted": func(g *Game) { g.legal = g.legal[1:] },
		"in the history":        func(g *Game) { g.history = append(g.history, "e4") },
		"the end is":            func(g *Game) { g.end = EndCheckmate },
	} {
		g, err := Engine{}.New(2, game.Options{"side": "white"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := g.(*Game)
		if err := c.Check(); err != nil {
			t.Fatalf("the starting position: %v", err)
		}
		breakIt(c)
		if err := c.Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}
