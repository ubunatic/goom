package main

import (
	"encoding/binary"
	"testing"

	"github.com/veandco/go-sdl2/sdl"

	"github.com/tinogoehlert/goom/internal/platform"
)

func event(typ uint32, fields map[int]uint32) []byte {
	b := make([]byte, ringEventSize)
	binary.LittleEndian.PutUint32(b, typ)
	for off, v := range fields {
		binary.LittleEndian.PutUint32(b[off:], v)
	}
	return b
}

func TestTranslate(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  []byte
		want platform.Event
		ok   bool
	}{
		{"letter", event(sdl.KEYDOWN, map[int]uint32{20: 'w'}), platform.Event{Type: platform.EvKeyDown, Key: 'w', Char: 'w'}, true},
		{"arrow up", event(sdl.KEYUP, map[int]uint32{20: uint32(sdl.K_UP)}), platform.Event{Type: platform.EvKeyUp, Key: platform.KeyUp}, true},
		{"motion", event(sdl.MOUSEMOTION, map[int]uint32{28: ^uint32(4)}), platform.Event{Type: platform.EvMouseMove, DX: -5}, true},
		{"left button", event(sdl.MOUSEBUTTONDOWN, map[int]uint32{16: 1}), platform.Event{Type: platform.EvKeyDown, Key: platform.KeyMouse1}, true},
		{"wheel down", event(sdl.MOUSEWHEEL, map[int]uint32{20: ^uint32(0)}), platform.Event{Type: platform.EvKeyDown, Key: platform.KeyWheelDown}, true},
		{"text input", event(sdl.TEXTINPUT, nil), platform.Event{}, false},
	} {
		if got, ok := translate(tc.raw); ok != tc.ok || ok && got != tc.want {
			t.Errorf("%s: got %+v %v, want %+v %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}
