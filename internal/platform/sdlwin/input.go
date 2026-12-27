package sdlwin

import (
	"github.com/veandco/go-sdl2/sdl"

	"github.com/ubunatic/goom/internal/platform"
)

func (p *Platform) PollEvents(fn func(platform.Event)) {
	for e := sdl.PollEvent(); e != nil; e = sdl.PollEvent() {
		switch e := e.(type) {
		case *sdl.QuitEvent:
			fn(platform.Event{Type: platform.EvQuit})
		case *sdl.KeyboardEvent:
			ev, ok := platform.KeyEvent(uint32(e.Keysym.Sym), e.Keysym.Mod, e.Type == sdl.KEYDOWN)
			if !ok {
				continue
			}
			if ev.Type == platform.EvKeyDown && ev.Key == platform.KeyEnter && e.Keysym.Mod&sdl.KMOD_ALT != 0 {
				p.ToggleFullscreen()
				continue
			}
			fn(ev)
		case *sdl.MouseButtonEvent:
			var k platform.Key
			switch e.Button {
			case sdl.BUTTON_LEFT:
				k = platform.KeyMouse1
			case sdl.BUTTON_RIGHT:
				k = platform.KeyMouse2
			case sdl.BUTTON_MIDDLE:
				k = platform.KeyMouse3
			default:
				continue
			}
			t := platform.EvKeyUp
			if e.Type == sdl.MOUSEBUTTONDOWN {
				t = platform.EvKeyDown
			}
			fn(platform.Event{Type: t, Key: k})
		case *sdl.MouseWheelEvent:
			k := platform.KeyWheelUp
			if e.Y < 0 {
				k = platform.KeyWheelDown
			} else if e.Y == 0 {
				continue
			}
			fn(platform.Event{Type: platform.EvKeyDown, Key: k})
		case *sdl.MouseMotionEvent:
			if p.grab {
				fn(platform.Event{Type: platform.EvMouseMove, DX: int(e.XRel), DY: int(e.YRel)})
			}
		case *sdl.ControllerDeviceEvent:
			switch e.Type {
			case sdl.CONTROLLERDEVICEADDED:
				p.pads.add(int(e.Which))
			case sdl.CONTROLLERDEVICEREMOVED:
				p.pads.remove(e.Which)
			}
		case *sdl.ControllerButtonEvent:
			k, ok := padButtons[e.Button]
			if !ok {
				continue
			}
			t := platform.EvKeyUp
			if e.Type == sdl.CONTROLLERBUTTONDOWN {
				t = platform.EvKeyDown
			}
			fn(platform.Event{Type: t, Key: k})
		case *sdl.ControllerAxisEvent:
			p.pads.axis(e, fn)
		case *sdl.WindowEvent:
			if e.Event == sdl.WINDOWEVENT_FOCUS_LOST {
				fn(platform.Event{Type: platform.EvFocusLost})
			}
		}
	}
}
