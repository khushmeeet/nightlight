// Package fourinarow implements Four in a Row: two players drop discs into
// a seven-column, six-row grid, and the first to line up four wins.
package fourinarow

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

const (
	Cols = 7
	Rows = 6
)

// Engine is the Four in a Row rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "four-in-a-row",
		Name:       "Four in a Row",
		Kind:       "Board",
		MinPlayers: 2,
		MaxPlayers: 2,
		Options:    []game.Option{},
		Bots:       true,
	}
}

func (Engine) New(players int, _ game.Options, _ *rand.Rand) (game.Game, error) {
	if players != 2 {
		return nil, errors.New("fourinarow: needs exactly two players")
	}
	return &Game{Winner: -1}, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	return g, nil
}

// Cell is a [row, column] position; row 0 is the bottom.
type Cell [2]int

// Game is a game in progress. Nothing is hidden, so it is also every
// player's view.
type Game struct {
	// Cells holds 0 for an empty cell, otherwise 1 + the owner's seat.
	Cells  [Rows][Cols]int8 `json:"cells"`
	Turn   int              `json:"turn"`
	Last   *Cell            `json:"last,omitempty"`
	Over   bool             `json:"over"`
	Winner int              `json:"winner"` // -1 for none or a draw
	Line   []Cell           `json:"line,omitempty"`
}

func (g *Game) ToMove() []int {
	if g.Over {
		return nil
	}
	return []int{g.Turn}
}

// Legal lists the columns that still have room, as "0" to "6".
func (g *Game) Legal(seat int) []string {
	if g.Over || seat != g.Turn {
		return nil
	}
	var moves []string
	for c := range Cols {
		if g.Cells[Rows-1][c] == 0 {
			moves = append(moves, strconv.Itoa(c))
		}
	}
	return moves
}

func (g *Game) Apply(seat int, move string, _ *rand.Rand) error {
	if g.Over || seat != g.Turn {
		return game.ErrIllegal
	}
	// A column is written as Legal writes it: "03" or "+3" is not "3".
	col, err := strconv.Atoi(move)
	if err != nil || col < 0 || col >= Cols || strconv.Itoa(col) != move {
		return game.ErrIllegal
	}
	row := g.landingRow(col)
	if row < 0 {
		return game.ErrIllegal
	}

	g.Cells[row][col] = int8(seat + 1)
	g.Last = &Cell{row, col}
	if line := g.lineThrough(row, col); line != nil {
		g.Over, g.Winner, g.Line = true, seat, line
	} else if g.full() {
		g.Over = true
	} else {
		g.Turn = 1 - g.Turn
	}
	return nil
}

func (g *Game) View(int) any { return g }

func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	winners := []int{}
	if g.Winner >= 0 {
		winners = append(winners, g.Winner)
	}
	return &game.Result{Winners: winners, Reason: "finished"}
}

// landingRow returns the row a disc dropped in col comes to rest on, or -1
// if the column is full.
func (g *Game) landingRow(col int) int {
	for r := range Rows {
		if g.Cells[r][col] == 0 {
			return r
		}
	}
	return -1
}

func (g *Game) full() bool {
	return !slices.Contains(g.Cells[Rows-1][:], 0)
}

// lineThrough returns the cells of a line of four or more discs through
// (row, col) that all belong to that cell's owner, or nil.
func (g *Game) lineThrough(row, col int) []Cell {
	owner := g.Cells[row][col]
	for _, d := range []Cell{{0, 1}, {1, 0}, {1, 1}, {1, -1}} {
		line := []Cell{{row, col}}
		for _, sign := range []int{1, -1} {
			r, c := row+sign*d[0], col+sign*d[1]
			for r >= 0 && r < Rows && c >= 0 && c < Cols && g.Cells[r][c] == owner {
				line = append(line, Cell{r, c})
				r, c = r+sign*d[0], c+sign*d[1]
			}
		}
		if len(line) >= 4 {
			slices.SortFunc(line, func(a, b Cell) int {
				if a[0] != b[0] {
					return a[0] - b[0]
				}
				return a[1] - b[1]
			})
			return line
		}
	}
	return nil
}

// BotMove plays a simple, sound strategy: win if it can, block a win if it
// must, never set up the opponent's win, and otherwise lean towards the
// centre, where discs take part in the most lines.
func (Engine) BotMove(gg game.Game, seat int, rng *rand.Rand) string {
	g := gg.(*Game)
	legal := g.Legal(seat)
	opponent := 1 - seat

	for _, m := range legal {
		if g.wins(seat, m) {
			return m
		}
	}
	for _, m := range legal {
		if g.wins(opponent, m) {
			return m
		}
	}

	safe := slices.DeleteFunc(slices.Clone(legal), func(m string) bool { return g.setsUpOpponent(seat, m) })
	if len(safe) == 0 {
		safe = legal
	}

	// Weight each column by how central it is: 4 in the middle, 1 at the edges.
	total := 0
	weights := make([]int, len(safe))
	for i, m := range safe {
		col, _ := strconv.Atoi(m)
		weights[i] = 4 - abs(col-Cols/2)
		total += weights[i]
	}
	n := rng.IntN(total)
	for i, w := range weights {
		if n < w {
			return safe[i]
		}
		n -= w
	}
	return safe[len(safe)-1]
}

// wins reports whether seat would win at once by playing move.
func (g *Game) wins(seat int, move string) bool {
	h := *g
	h.Turn = seat
	return h.Apply(seat, move, nil) == nil && h.Over && h.Winner == seat
}

// setsUpOpponent reports whether playing move lets the opponent win with
// their reply.
func (g *Game) setsUpOpponent(seat int, move string) bool {
	h := *g
	if h.Apply(seat, move, nil) != nil || h.Over {
		return false
	}
	return slices.ContainsFunc(h.Legal(1-seat), func(m string) bool { return h.wins(1-seat, m) })
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
