package doom

import (
	"github.com/ubunatic/goom/internal/game"
	"image"
)

// FaceWidth and FaceHeight are the dimensions of the exposed status-bar face RGBA buffer.
const (
	FaceWidth  = 32
	FaceHeight = 32
)

// Status is a snapshot of the game for an embedding program.
type Status struct {
	Playing              bool                              // the player is in a level
	Menu                 bool                              // a menu or prompt is open
	Automap              bool                              // automap overlay is active
	FullView             bool                              // full 200px view rendered without STBAR
	HasFace              bool                              // FaceRGBA holds the current frame's face patch
	FaceName             string                            // current status-bar face patch name
	FaceRGBA             *[FaceWidth * FaceHeight * 4]byte // RGBA face pixels (A=0 transparent)
	Message              string                            // active STCFN HUD message (FullView)
	MenuX                int                               // virtual 320x200 X origin of active menu items
	MenuY                int                               // virtual 320x200 Y origin of active menu items
	MenuItem             int                               // active selected item index (-1 if none)
	MenuSkull            int                               // skull blink frame (0 or 1)
	MenuLabels           []string                          // title-case labels for native menu font rendering
	MenuLogo, MenuCursor *image.RGBA                       // v1 clean-scene main menu, when both are present
	Player               *game.Player                      // set while Playing, read only
}

func (g *Game) barHeight(scale int) int {
	if g.opts.FullView {
		return 0
	}
	return 32 * scale
}

func (g *Game) updateFaceCapture(pal *[256][3]byte) {
	g.hasFace = false
	g.faceName = ""
	if g.state != stateLevel || g.stbar == nil || g.stbar.face == "" || pal == nil {
		return
	}
	p := g.gfx.Patch(g.stbar.face)
	if p == nil {
		return
	}
	clear(g.faceRGBA[:])
	// Draw into the standard 32x32 face box anchored at (143, 168), matching stbar.draw.
	ox := -p.LeftOff
	oy := -p.TopOff
	for col := 0; col < p.Width; col++ {
		dx := ox + col
		if dx < 0 || dx >= FaceWidth {
			continue
		}
		for _, post := range p.Columns[col] {
			for i, idx := range post.Pixels {
				dy := oy + post.Top + i
				if dy < 0 || dy >= FaceHeight {
					continue
				}
				rgb := pal[idx]
				off := (dy*FaceWidth + dx) * 4
				g.faceRGBA[off] = rgb[0]
				g.faceRGBA[off+1] = rgb[1]
				g.faceRGBA[off+2] = rgb[2]
				g.faceRGBA[off+3] = 255
			}
		}
	}
	g.hasFace = true
	g.faceName = g.stbar.face
}

// Status must be called from the goroutine that runs the game, such as from
// platform.Host.Present.
func (g *Game) Status() Status {
	s := Status{
		Menu:     g.menu.visible(),
		Automap:  g.am != nil && g.am.active,
		FullView: g.opts.FullView,
		HasFace:  g.hasFace,
		FaceName: g.faceName,
	}
	if g.hasFace {
		s.FaceRGBA = &g.faceRGBA
	}
	if g.state == stateLevel && g.player != nil {
		s.Playing, s.Player = true, g.player
		if g.opts.FullView && g.stbar != nil && g.stbar.msgTics > 0 {
			s.Message = g.stbar.msg
		}
	}
	if g.opts.FullView && g.menu != nil && g.menu.active && g.menu.prompt == "" && g.menu.helpIndex < 0 {
		s.MenuX, s.MenuY, s.MenuItem, s.MenuSkull, s.MenuLabels = g.menu.nativeOverlay()
		s.MenuLogo, s.MenuCursor = g.menu.logo, g.menu.cursor
	} else {
		s.MenuItem = -1
	}
	return s
}
