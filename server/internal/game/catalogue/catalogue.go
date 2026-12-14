// Package catalogue lists the games the server offers.
package catalogue

import (
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/checkers"
	"github.com/khushmeeet/nightlight/server/internal/game/eights"
	"github.com/khushmeeet/nightlight/server/internal/game/fourinarow"
	"github.com/khushmeeet/nightlight/server/internal/game/hearts"
	"github.com/khushmeeet/nightlight/server/internal/game/yacht"
)

// Games returns every game the server offers, in the order the home
// screen shows them.
func Games() *game.Catalogue {
	return game.NewCatalogue(
		checkers.Engine{},
		fourinarow.Engine{},
		hearts.Engine{},
		eights.Engine{},
		yacht.Engine{},
	)
}
