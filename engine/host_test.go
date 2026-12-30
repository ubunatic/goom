package engine

import (
	"encoding/binary"
	"testing"

	"github.com/veandco/go-sdl2/sdl"

	"github.com/ubunatic/goom/internal/doom"
	"github.com/ubunatic/goom/internal/game"
	"github.com/ubunatic/goom/internal/platform"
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

func TestPutStatsFaceAndFlags(t *testing.T) {
	var face [doom.FaceWidth * doom.FaceHeight * 4]byte
	face[0], face[1], face[2], face[3] = 200, 150, 100, 255
	p := &game.Player{Health: 85, ArmorPoints: 40}

	h := &host{
		status: func() doom.Status {
			return doom.Status{
				Playing:  true,
				FullView: true,
				HasFace:  true,
				FaceRGBA: &face,
				Player:   p,
			}
		},
	}
	buf := make([]byte, statsSize+faceSize)
	h.putStats(buf)

	flags := binary.LittleEndian.Uint32(buf[0:4])
	wantFlags := uint32(statsKnown | statsPlaying | statsFullView | statsFace)
	if flags != wantFlags {
		t.Fatalf("flags = %#x, want %#x", flags, wantFlags)
	}
	if got := [4]byte{buf[statsSize], buf[statsSize+1], buf[statsSize+2], buf[statsSize+3]}; got != [4]byte{200, 150, 100, 255} {
		t.Fatalf("face pixel 0 = %v, want [200 150 100 255]", got)
	}
}
