package doom

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/ubunatic/goom/internal/game"
	"github.com/ubunatic/goom/internal/gfx"
	"github.com/ubunatic/goom/internal/wad"
)

func TestNativeMainMenuSkullFrames(t *testing.T) {
	a, err := wad.Open(filepath.Join("..", "..", "data", "DOOM1.WAD"))
	if err != nil {
		t.Fatal(err)
	}
	assets, err := gfx.Load(a)
	if err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, 320*200)
	g := &Game{opts: Options{FullView: true, NativeMenu: true}, gfx: assets, mode: game.Shareware, v: newVideo(pixels, 320, 200, assets)}
	// Use only the main page (the other pages need live platform/settings).
	page := &menuPage{title: "M_DOOM", items: []menuItem{{patch: "M_NGAME"}}}
	g.menu = &menuSystem{g: g, active: true, main: page, page: page, helpIndex: -1}
	m := g.menu
	m.draw()
	first := g.Status()
	m.skullTime = 8
	m.draw()
	second := g.Status()
	if first.MenuCursor == nil || second.MenuCursor == nil || bytes.Equal(first.MenuCursor.Pix, second.MenuCursor.Pix) {
		t.Fatal("expected distinct WAD skull frames")
	}
	if first.MenuLogo == nil || first.MenuLogo != second.MenuLogo || !bytes.Equal(pixels, make([]byte, len(pixels))) {
		t.Fatal("sprites must be cached and not baked into the clean scene")
	}
	m.active = false
	m.draw()
	if closed := g.Status(); closed.MenuCursor != nil || len(closed.MenuLabels) != 0 {
		t.Fatal("closed menu leaked stale overlay data")
	}
}
