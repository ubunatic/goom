package platform

// Key is a key or mouse button. Printable keys are lower case ASCII.
type Key int

const (
	KeyNone Key = iota + 0x100
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyEnter
	KeyEscape
	KeyTab
	KeyBackspace
	KeyShift
	KeyCtrl
	KeyAlt
	KeyPause
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyMouse1
	KeyMouse2
	KeyMouse3
	KeyWheelUp
	KeyWheelDown
)

type EventType int

const (
	EvKeyDown EventType = iota
	EvKeyUp
	EvMouseMove
	EvQuit
	EvFocusLost
)

type Event struct {
	Type   EventType
	Key    Key
	Char   rune // text input for key downs, 0 if none
	DX, DY int  // mouse motion
}

// Gamepad buttons are keys; triggers count as pressed half way.
const (
	KeyPadA Key = iota + 0x200
	KeyPadB
	KeyPadX
	KeyPadY
	KeyPadBack
	KeyPadStart
	KeyPadLB
	KeyPadRB
	KeyPadLT
	KeyPadRT
	KeyPadLStick
	KeyPadRStick
	KeyPadUp
	KeyPadDown
	KeyPadLeft
	KeyPadRight
)

// Pad holds the sticks, -1..1 without dead zone. Y points down.
type Pad struct {
	LX, LY, RX, RY float64
}

// SDL2 key codes and modifiers, spelled out to stay free of cgo.
const (
	scancodeMask = 1 << 30
	kmodShift    = 0x0003
)

var keyMap = func() map[uint32]Key {
	m := map[uint32]Key{13: KeyEnter, 27: KeyEscape, 9: KeyTab, 8: KeyBackspace}
	for scancode, k := range map[uint32]Key{
		82: KeyUp, 81: KeyDown, 80: KeyLeft, 79: KeyRight, 88: KeyEnter, // keypad
		225: KeyShift, 229: KeyShift, 224: KeyCtrl, 228: KeyCtrl, 227: KeyCtrl,
		226: KeyAlt, 230: KeyAlt, 72: KeyPause,
	} {
		m[scancode|scancodeMask] = k
	}
	for i := range 12 {
		m[uint32(58+i)|scancodeMask] = KeyF1 + Key(i)
	}
	return m
}()

func translateKey(k uint32) Key {
	if m, ok := keyMap[k]; ok {
		return m
	}
	if k >= 32 && k < 127 {
		return Key(k)
	}
	return KeyNone
}

// KeyEvent translates an SDL2 key press or release, ok is false for keys the
// game does not know.
func KeyEvent(sym uint32, mod uint16, down bool) (ev Event, ok bool) {
	k := translateKey(sym)
	if k == KeyNone {
		return ev, false
	}
	if !down {
		return Event{Type: EvKeyUp, Key: k}, true
	}
	ev = Event{Type: EvKeyDown, Key: k}
	if k < 127 {
		ev.Char = rune(k)
		if mod&kmodShift != 0 && k >= 'a' && k <= 'z' {
			ev.Char -= 32
		}
	}
	return ev, true
}
