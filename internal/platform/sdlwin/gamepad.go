package sdlwin

import (
	"github.com/veandco/go-sdl2/sdl"

	"github.com/ubunatic/goom/internal/platform"
)

const (
	padDeadZone      = 0.18
	padTriggerThresh = 16384
)

var padButtons = map[uint8]platform.Key{
	sdl.CONTROLLER_BUTTON_A: platform.KeyPadA, sdl.CONTROLLER_BUTTON_B: platform.KeyPadB,
	sdl.CONTROLLER_BUTTON_X: platform.KeyPadX, sdl.CONTROLLER_BUTTON_Y: platform.KeyPadY,
	sdl.CONTROLLER_BUTTON_BACK: platform.KeyPadBack, sdl.CONTROLLER_BUTTON_START: platform.KeyPadStart,
	sdl.CONTROLLER_BUTTON_LEFTSHOULDER: platform.KeyPadLB, sdl.CONTROLLER_BUTTON_RIGHTSHOULDER: platform.KeyPadRB,
	sdl.CONTROLLER_BUTTON_LEFTSTICK: platform.KeyPadLStick, sdl.CONTROLLER_BUTTON_RIGHTSTICK: platform.KeyPadRStick,
	sdl.CONTROLLER_BUTTON_DPAD_UP: platform.KeyPadUp, sdl.CONTROLLER_BUTTON_DPAD_DOWN: platform.KeyPadDown,
	sdl.CONTROLLER_BUTTON_DPAD_LEFT: platform.KeyPadLeft, sdl.CONTROLLER_BUTTON_DPAD_RIGHT: platform.KeyPadRight,
}

type gamepads struct {
	open     map[sdl.JoystickID]*sdl.GameController
	axes     map[sdl.JoystickID]*[6]int16
	triggers map[sdl.JoystickID]*[2]bool
}

func (g *gamepads) init() {
	g.open = map[sdl.JoystickID]*sdl.GameController{}
	g.axes = map[sdl.JoystickID]*[6]int16{}
	g.triggers = map[sdl.JoystickID]*[2]bool{}
}

func (g *gamepads) add(index int) {
	if !sdl.IsGameController(index) {
		return
	}
	c := sdl.GameControllerOpen(index)
	if c == nil {
		return
	}
	id := c.Joystick().InstanceID()
	g.open[id] = c
	g.axes[id] = &[6]int16{}
	g.triggers[id] = &[2]bool{}
}

func (g *gamepads) remove(id sdl.JoystickID) {
	if c, ok := g.open[id]; ok {
		c.Close()
		delete(g.open, id)
		delete(g.axes, id)
		delete(g.triggers, id)
	}
}

func (g *gamepads) closeAll() {
	for id := range g.open {
		g.remove(id)
	}
}

// axis turns trigger motion into key events.
func (g *gamepads) axis(e *sdl.ControllerAxisEvent, fn func(platform.Event)) {
	a := g.axes[e.Which]
	if a == nil || int(e.Axis) >= len(a) {
		return
	}
	a[e.Axis] = e.Value
	if e.Axis == sdl.CONTROLLER_AXIS_TRIGGERLEFT || e.Axis == sdl.CONTROLLER_AXIS_TRIGGERRIGHT {
		i, k := 0, platform.KeyPadLT
		if e.Axis == sdl.CONTROLLER_AXIS_TRIGGERRIGHT {
			i, k = 1, platform.KeyPadRT
		}
		down := e.Value > padTriggerThresh
		t := g.triggers[e.Which]
		if down != t[i] {
			t[i] = down
			if down {
				fn(platform.Event{Type: platform.EvKeyDown, Key: k})
			} else {
				fn(platform.Event{Type: platform.EvKeyUp, Key: k})
			}
		}
	}
}

func deadZone(v int16) float64 {
	f := float64(v) / 32767
	switch {
	case f > padDeadZone:
		return min((f-padDeadZone)/(1-padDeadZone), 1)
	case f < -padDeadZone:
		return max((f+padDeadZone)/(1-padDeadZone), -1)
	}
	return 0
}

// platform.Pad combines all gamepads.
func (p *Platform) Pad() platform.Pad {
	var pad platform.Pad
	for _, a := range p.pads.axes {
		pad.LX += deadZone(a[sdl.CONTROLLER_AXIS_LEFTX])
		pad.LY += deadZone(a[sdl.CONTROLLER_AXIS_LEFTY])
		pad.RX += deadZone(a[sdl.CONTROLLER_AXIS_RIGHTX])
		pad.RY += deadZone(a[sdl.CONTROLLER_AXIS_RIGHTY])
	}
	pad.LX, pad.LY = max(min(pad.LX, 1), -1), max(min(pad.LY, 1), -1)
	pad.RX, pad.RY = max(min(pad.RX, 1), -1), max(min(pad.RY, 1), -1)
	return pad
}
