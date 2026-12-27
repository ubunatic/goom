package doom

import "github.com/tinogoehlert/goom/internal/game"

// Status is a snapshot of the game for an embedding program.
type Status struct {
	Playing bool         // the player is in a level
	Menu    bool         // a menu or prompt is open
	Player  *game.Player // set while Playing, read only
}

// Status must be called from the goroutine that runs the game, such as from
// platform.Host.Present.
func (g *Game) Status() Status {
	s := Status{Menu: g.menu.visible()}
	if g.state == stateLevel && g.player != nil {
		s.Playing, s.Player = true, g.player
	}
	return s
}
