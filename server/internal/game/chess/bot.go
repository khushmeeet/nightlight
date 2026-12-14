package chess

import (
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// BotMove asks the advisor for a move at the game's bot level. Without an
// advisor, or if it fails or suggests a move that isn't legal, the bot
// searches a little itself.
func (e Engine) BotMove(gg game.Game, seat int, rng *rand.Rand) string {
	g := gg.(*Game)
	legal := g.Legal(seat)
	if e.Advisor != nil {
		lvl := levels[g.Level]
		if m, err := e.Advisor.BestMove(g.Moves, lvl.skill, lvl.depth); err == nil && slices.Contains(legal, m) {
			return m
		}
	}
	return g.pos.best(g.legal, searchDepth, rng).String()
}

const (
	// searchDepth is how many half-moves the built-in search looks
	// ahead: enough to take what is left hanging, keep its own pieces
	// out of reach and give mate in one.
	searchDepth = 2
	// mated scores a checkmate; any material count is far smaller.
	mated = 1 << 20
	inf   = 1 << 30
)

var values = map[byte]int{'p': 100, 'n': 300, 'b': 310, 'r': 500, 'q': 900}

// best is the side to move's best move from legal by a search depth
// half-moves deep, chosen at random among equally good moves.
func (p *position) best(legal []move, depth int, rng *rand.Rand) move {
	moves := slices.Clone(legal)
	rng.Shuffle(len(moves), func(i, j int) { moves[i], moves[j] = moves[j], moves[i] })
	best, alpha := moves[0], -inf
	for _, m := range moves {
		next := p.play(m)
		if score := -next.search(depth-1, -inf, -alpha); score > alpha {
			best, alpha = m, score
		}
	}
	return best
}

// search scores the position for the side to move by negamax with
// alpha-beta pruning.
func (p *position) search(depth, alpha, beta int) int {
	moves := p.legalMoves()
	if len(moves) == 0 {
		if p.inCheck() {
			return -mated - depth // being mated sooner is worse
		}
		return 0
	}
	if depth == 0 {
		return p.material()
	}
	for _, m := range moves {
		next := p.play(m)
		if score := -next.search(depth-1, -beta, -alpha); score > alpha {
			alpha = score
			if alpha >= beta {
				break
			}
		}
	}
	return alpha
}

// material counts the side to move's pieces against the other side's,
// with pawns worth a little more the further they have come, so the bot
// pushes them on to promote.
func (p *position) material() int {
	score := 0
	for sq, c := range p.board {
		k := kind(c)
		v, ok := values[k]
		if !ok {
			continue
		}
		if k == 'p' {
			if side(c) == white {
				v += 5 * (sq/8 - 1)
			} else {
				v += 5 * (6 - sq/8)
			}
		}
		if side(c) == p.turn {
			score += v
		} else {
			score -= v
		}
	}
	return score
}
