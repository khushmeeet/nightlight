// Package ludo implements Ludo for two to four players. Each player has
// four tokens in their yard; a six brings one out onto their start
// square, and tokens race once round the 52-square track and up their own
// home column. Landing on another player's token sends it back to its
// yard, except on the start squares and the starred squares, which are
// safe. A six or a capture earns another roll. A token needs the exact
// roll to reach home, and the first player with all four home wins.
//
// Moves are "roll", then "move:2" to move token 2 by the roll. When the
// roll can't be used the turn passes by itself.
package ludo

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

const (
	tokens = 4
	// Track is the number of squares round the board.
	Track = 52
	// LastTrack is the last square of the track a token passes before
	// turning up its home column, counted from its start square.
	LastTrack = 50
	// Home is a finished token's position; 51 to 55 are the home column.
	Home = 56
	// Yard is a token waiting to come out.
	Yard = -1
)

// Phases of a turn.
const (
	PhaseRoll = "roll"
	PhaseMove = "move"
)

// Engine is the Ludo rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "ludo",
		Name:       "Ludo",
		Kind:       "Board, dice",
		MinPlayers: 2,
		MaxPlayers: 4,
		Options:    []game.Option{},
		Bots:       true,
	}
}

func (Engine) New(players int, _ game.Options, _ *rand.Rand) (game.Game, error) {
	if players < 2 || players > 4 {
		return nil, errors.New("ludo: needs two to four players")
	}
	g := &Game{Phase: PhaseRoll}
	// Two players sit opposite each other; three take three corners.
	g.Quarters = [][]int{2: {0, 2}, 3: {0, 1, 2}, 4: {0, 1, 2, 3}}[players]
	g.Tokens = make([][tokens]int, players)
	for i := range g.Tokens {
		g.Tokens[i] = [tokens]int{Yard, Yard, Yard, Yard}
	}
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if len(g.Tokens) < 2 || len(g.Quarters) != len(g.Tokens) {
		return nil, errors.New("ludo: bad game")
	}
	return g, nil
}

// Last is the move before this one, for the others to see.
type Last struct {
	Seat  int  `json:"seat"`
	Roll  int  `json:"roll"`
	Token int  `json:"token"` // -1 if the roll couldn't be used
	From  int  `json:"from"`
	To    int  `json:"to"`
	Hit   bool `json:"hit"`
}

// Game is a game in progress. Nothing is hidden.
type Game struct {
	// Quarters gives each seat's corner of the board, 0 to 3 in the order
	// play goes round it. Corner q's start square is square 13q.
	Quarters []int `json:"quarters"`
	// Tokens holds each seat's token positions, counted from its start
	// square: Yard, 0 to 50 on the track, 51 to 55 up the home column,
	// or Home.
	Tokens [][tokens]int `json:"tokens"`
	Turn   int           `json:"turn"`
	Phase  string        `json:"phase"`
	Roll   int           `json:"roll"`
	Last   *Last         `json:"last,omitempty"`
	Winner int           `json:"winner"` // the winning seat + 1, or 0
	// Gone marks players who left; their tokens are off the board.
	Gone []bool `json:"gone,omitempty"`
}

func (g *Game) gone(seat int) bool { return seat < len(g.Gone) && g.Gone[seat] }

// Drop takes seat out: its tokens leave the board and its turns are
// skipped. The last player left wins.
func (g *Game) Drop(seat int, _ *rand.Rand) *game.Result {
	if g.over() || g.gone(seat) {
		return g.Result()
	}
	if g.Gone == nil {
		g.Gone = make([]bool, len(g.Tokens))
	}
	g.Gone[seat] = true
	for t := range g.Tokens[seat] {
		g.Tokens[seat][t] = Yard
	}
	var left []int
	for s := range g.Tokens {
		if !g.gone(s) {
			left = append(left, s)
		}
	}
	if len(left) == 1 {
		g.Winner = left[0] + 1
		g.Phase = ""
		return g.Result()
	}
	if g.Turn == seat {
		g.next(false)
	}
	return nil
}

// Square is the track square of a token at position pos, or -1 when it
// is off the track.
func (g *Game) Square(seat, pos int) int {
	if pos < 0 || pos > LastTrack {
		return -1
	}
	return (13*g.Quarters[seat] + pos) % Track
}

// Safe reports whether a track square is a start square or a star.
func Safe(square int) bool { return square%13 == 0 || square%13 == 8 }

func (g *Game) over() bool { return g.Winner != 0 }

func (g *Game) ToMove() []int {
	if g.over() {
		return nil
	}
	return []int{g.Turn}
}

// target is where token t of seat would go with the roll, or -1.
func (g *Game) target(seat, t, roll int) int {
	pos := g.Tokens[seat][t]
	switch {
	case pos == Home:
		return -1
	case pos == Yard:
		if roll == 6 {
			return 0
		}
		return -1
	case pos+roll > Home:
		return -1
	}
	return pos + roll
}

func (g *Game) movable(seat int) []int {
	var out []int
	for t := range tokens {
		if g.target(seat, t, g.Roll) >= 0 {
			out = append(out, t)
		}
	}
	return out
}

func (g *Game) Legal(seat int) []string {
	if g.over() || seat != g.Turn {
		return nil
	}
	if g.Phase == PhaseRoll {
		return []string{"roll"}
	}
	var out []string
	for _, t := range g.movable(seat) {
		out = append(out, "move:"+strconv.Itoa(t))
	}
	return out
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	if move == "roll" {
		g.Roll = 1 + rng.IntN(6)
		g.Phase = PhaseMove
		if len(g.movable(seat)) == 0 {
			g.Last = &Last{Seat: seat, Roll: g.Roll, Token: -1}
			g.next(g.Roll == 6)
		}
		return nil
	}
	t, _ := strconv.Atoi(move[len("move:"):])
	from := g.Tokens[seat][t]
	to := g.target(seat, t, g.Roll)
	g.Tokens[seat][t] = to
	hit := g.capture(seat, to)
	g.Last = &Last{Seat: seat, Roll: g.Roll, Token: t, From: from, To: to, Hit: hit}
	if g.finished(seat) {
		g.Winner = seat + 1
		g.Phase = ""
		return nil
	}
	g.next(g.Roll == 6 || hit)
	return nil
}

// capture sends home the other players' tokens on the square seat's
// token just reached, unless the square is safe.
func (g *Game) capture(seat, pos int) bool {
	sq := g.Square(seat, pos)
	if sq < 0 || Safe(sq) {
		return false
	}
	hit := false
	for s := range g.Tokens {
		if s == seat {
			continue
		}
		for t, p := range g.Tokens[s] {
			if g.Square(s, p) == sq {
				g.Tokens[s][t] = Yard
				hit = true
			}
		}
	}
	return hit
}

func (g *Game) finished(seat int) bool {
	for _, p := range g.Tokens[seat] {
		if p != Home {
			return false
		}
	}
	return true
}

// next passes the turn on, unless the player rolls again.
func (g *Game) next(again bool) {
	g.Phase = PhaseRoll
	if !again {
		g.Turn = (g.Turn + 1) % len(g.Tokens)
		for g.gone(g.Turn) {
			g.Turn = (g.Turn + 1) % len(g.Tokens)
		}
	}
}

// View is the whole game, since nothing is hidden.
type View struct {
	Quarters []int         `json:"quarters"`
	Tokens   [][tokens]int `json:"tokens"`
	Turn     int           `json:"turn"`
	Phase    string        `json:"phase"`
	Roll     int           `json:"roll"`
	Last     *Last         `json:"last,omitempty"`
	Gone     []bool        `json:"gone,omitempty"`
}

func (g *Game) View(int) any {
	return View{Quarters: g.Quarters, Tokens: g.Tokens, Turn: g.Turn, Phase: g.Phase, Roll: g.Roll, Last: g.Last, Gone: g.Gone}
}

// Result names the first player home; Scores count each seat's tokens
// home.
func (g *Game) Result() *game.Result {
	if !g.over() {
		return nil
	}
	res := &game.Result{Winners: []int{g.Winner - 1}, Scores: make([]int, len(g.Tokens)), Reason: "finished"}
	for s, ts := range g.Tokens {
		for _, p := range ts {
			if p == Home {
				res.Scores[s]++
			}
		}
	}
	return res
}

// The bot ---------------------------------------------------------------------

// BotMove rolls, then scores each token it could move: a capture first,
// then getting a token home or out of the yard, then running from danger
// onto a safe square, while avoiding squares an opponent could reach with
// one roll. Otherwise it moves its leading token.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	if g.Phase == PhaseRoll {
		return "roll"
	}
	best, score := -1, -1e9
	for _, t := range g.movable(seat) {
		from := g.Tokens[seat][t]
		to := g.target(seat, t, g.Roll)
		v := float64(to) / 10
		sq := g.Square(seat, to)
		switch {
		case to == Home:
			v += 40
		case from == Yard:
			v += 30
		case to > LastTrack:
			v += 20 // into the home column: out of reach
		}
		if sq >= 0 && !Safe(sq) && g.occupied(seat, sq) {
			v += 50
		}
		if g.threatened(seat, g.Square(seat, from)) {
			v += 15
		}
		if g.threatened(seat, sq) {
			v -= 25
		}
		if sq >= 0 && Safe(sq) {
			v += 5
		}
		if v > score {
			best, score = t, v
		}
	}
	return "move:" + strconv.Itoa(best)
}

// occupied reports whether another player has a token on a track square.
func (g *Game) occupied(seat, sq int) bool {
	for s, ts := range g.Tokens {
		if s == seat {
			continue
		}
		for _, p := range ts {
			if g.Square(s, p) == sq {
				return true
			}
		}
	}
	return false
}

// threatened reports whether another player's token could land on a
// track square with one roll.
func (g *Game) threatened(seat, sq int) bool {
	if sq < 0 || Safe(sq) {
		return false
	}
	for s, ts := range g.Tokens {
		if s == seat {
			continue
		}
		for _, p := range ts {
			from := g.Square(s, p)
			if from < 0 {
				continue
			}
			d := (sq - from + Track) % Track
			if d >= 1 && d <= 6 && p+d <= LastTrack {
				return true
			}
		}
	}
	return false
}
