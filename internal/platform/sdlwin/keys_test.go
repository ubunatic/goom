package sdlwin

import (
	"testing"

	"github.com/veandco/go-sdl2/sdl"

	"github.com/ubunatic/goom/internal/platform"
)

// The pure Go key table must match SDL's key codes.
func TestKeyCodes(t *testing.T) {
	for sym, want := range map[sdl.Keycode]platform.Key{
		sdl.K_UP: platform.KeyUp, sdl.K_DOWN: platform.KeyDown, sdl.K_LEFT: platform.KeyLeft, sdl.K_RIGHT: platform.KeyRight,
		sdl.K_RETURN: platform.KeyEnter, sdl.K_KP_ENTER: platform.KeyEnter, sdl.K_ESCAPE: platform.KeyEscape,
		sdl.K_TAB: platform.KeyTab, sdl.K_BACKSPACE: platform.KeyBackspace, sdl.K_LSHIFT: platform.KeyShift,
		sdl.K_RSHIFT: platform.KeyShift, sdl.K_LCTRL: platform.KeyCtrl, sdl.K_RCTRL: platform.KeyCtrl,
		sdl.K_LALT: platform.KeyAlt, sdl.K_RALT: platform.KeyAlt,
		sdl.K_PAUSE: platform.KeyPause, sdl.K_F1: platform.KeyF1, sdl.K_F2: platform.KeyF2, sdl.K_F9: platform.KeyF9,
		sdl.K_F10: platform.KeyF10, sdl.K_F11: platform.KeyF11, sdl.K_F12: platform.KeyF12, sdl.K_a: 'a',
	} {
		ev, ok := platform.KeyEvent(uint32(sym), 0, true)
		if !ok || ev.Key != want {
			t.Errorf("sdl key %#x: got %v %v, want %v", sym, ev.Key, ok, want)
		}
	}
	if ev, ok := platform.KeyEvent(uint32(sdl.K_LGUI), 0, true); ok {
		t.Errorf("LGUI/Super should not be bound, got %+v", ev)
	}
	if ev, ok := platform.KeyEvent(uint32(sdl.K_RGUI), 0, true); ok {
		t.Errorf("RGUI/Super should not be bound, got %+v", ev)
	}
	if ev, _ := platform.KeyEvent(uint32(sdl.K_a), uint16(sdl.KMOD_RSHIFT), true); ev.Char != 'A' {
		t.Errorf("shift: got %q", ev.Char)
	}
}
