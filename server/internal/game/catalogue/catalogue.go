// Package catalogue lists the games the server offers.
package catalogue

import (
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/checkers"
	"github.com/khushmeeet/nightlight/server/internal/game/chess"
	"github.com/khushmeeet/nightlight/server/internal/game/eights"
	"github.com/khushmeeet/nightlight/server/internal/game/fourinarow"
	"github.com/khushmeeet/nightlight/server/internal/game/hearts"
	"github.com/khushmeeet/nightlight/server/internal/game/yacht"
)

// Games returns every game the server offers, in the order the home
// screen shows them. chessBot picks the chess bot's moves; with nil, the
// bot uses its own short search.
func Games(chessBot chess.Advisor) *game.Catalogue {
	return game.NewCatalogue(
		chess.Engine{Advisor: chessBot},
		checkers.Engine{},
		fourinarow.Engine{},
		hearts.Engine{},
		eights.Engine{},
		yacht.Engine{},
	)
}
