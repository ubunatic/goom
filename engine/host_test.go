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
				Playing:    true,
				FullView:   true,
				HasFace:    true,
				FaceRGBA:   &face,
				Message:    "Picked up a medikit.",
				MenuX:      97,
				MenuY:      64,
				MenuItem:   1,
				MenuSkull:  1,
				MenuLabels: []string{"New Game", "Options"},
				Player:     p,
			}
		},
	}
	buf := make([]byte, statsSize+faceSize+overlaySize)
	h.putStats(buf)

	flags := binary.LittleEndian.Uint32(buf[0:4])
	wantFlags := uint32(statsKnown | statsPlaying | statsFullView | statsFace | statsOverlay)
	if flags != wantFlags {
		t.Fatalf("flags = %#x, want %#x", flags, wantFlags)
	}
	if got := [4]byte{buf[statsSize], buf[statsSize+1], buf[statsSize+2], buf[statsSize+3]}; got != [4]byte{200, 150, 100, 255} {
		t.Fatalf("face pixel 0 = %v, want [200 150 100 255]", got)
	}
	ov := buf[statsSize+faceSize:]
	if got := string(ov[8 : 8+ov[0]]); got != "Picked up a medikit." {
		t.Fatalf("overlay message = %q, want %q", got, "Picked up a medikit.")
	}
	if ov[1] != 1 || ov[2] != 2 || ov[3] != 1 {
		t.Fatalf("overlay menu meta = (%d,%d,%d), want (1,2,1)", ov[1], ov[2], ov[3])
	}
	if mx := binary.LittleEndian.Uint16(ov[4:6]); mx != 97 {
		t.Fatalf("overlay menuX = %d, want 97", mx)
	}
	if my := binary.LittleEndian.Uint16(ov[6:8]); my != 64 {
		t.Fatalf("overlay menuY = %d, want 64", my)
	}
}

func TestDynamicHostSizeAndPublish(t *testing.T) {
	w, ht := doom.FrameSize(1, [2]int{16, 9})
	if w <= 320 || ht != 200 {
		t.Fatalf("FrameSize(1, 16:9) = %dx%d, want w>320 h=200", w, ht)
	}
	frame := make([]byte, frameSizeFor(w, ht))
	rgba := make([]byte, w*ht*4)
	rgba[0], rgba[1], rgba[2], rgba[3] = 12, 34, 56, 255
	var face [doom.FaceWidth * doom.FaceHeight * 4]byte
	face[0] = 99
	h := &host{
		w:     w,
		h:     ht,
		frame: frame,
		status: func() doom.Status {
			return doom.Status{Playing: true, FullView: true, HasFace: true, FaceRGBA: &face, Player: &game.Player{Health: 77}}
		},
	}
	h.publish(rgba)
	le := binary.LittleEndian
	if got := le.Uint32(frame[8:12]); got != uint32(w) {
		t.Fatalf("header width = %d, want %d", got, w)
	}
	if got := le.Uint32(frame[12:16]); got != uint32(ht) {
		t.Fatalf("header height = %d, want %d", got, ht)
	}
	if got := le.Uint32(frame[16:20]); got != uint32(w*4) {
		t.Fatalf("header pitch = %d, want %d", got, w*4)
	}
	statsOff := headerSize + w*ht*4
	if got := le.Uint32(frame[statsOff+4 : statsOff+8]); got != 77 {
		t.Fatalf("health = %d, want 77", got)
	}
	if got := frame[statsOff+statsSize]; got != 99 {
		t.Fatalf("face[0] = %d, want 99", got)
	}
}

func TestParseAspect(t *testing.T) {
	if a, err := parseAspect(""); err != nil || a != ([2]int{}) {
		t.Fatalf("empty: got %v %v", a, err)
	}
	if a, err := parseAspect("16:9"); err != nil || a != ([2]int{16, 9}) {
		t.Fatalf("16:9: got %v %v", a, err)
	}
	if _, err := parseAspect("bad"); err == nil {
		t.Fatal("expected error for invalid aspect")
	}
	if _, err := parseAspect("0:9"); err == nil {
		t.Fatal("expected error for zero aspect")
	}
}

func TestParseResizeEventAndResize(t *testing.T) {
	raw := make([]byte, ringEventSize)
	binary.LittleEndian.PutUint32(raw[0:4], sdlWindowEvent)
	raw[12] = sdlWindowEventResized
	binary.LittleEndian.PutUint32(raw[16:20], 320)
	binary.LittleEndian.PutUint32(raw[20:24], 144)
	w, ht, ok := parseResizeEvent(raw)
	if !ok || w != 320 || ht != 144 {
		t.Fatalf("got %dx%d ok=%v, want 320x144 true", w, ht, ok)
	}
	// Reject out-of-bounds dimensions.
	binary.LittleEndian.PutUint32(raw[16:20], 10)
	if _, _, ok := parseResizeEvent(raw); ok {
		t.Fatal("accepted tiny resize")
	}
	binary.LittleEndian.PutUint32(raw[16:20], 9999)
	if _, _, ok := parseResizeEvent(raw); ok {
		t.Fatal("accepted huge resize")
	}

	dir := t.TempDir()
	h, err := newHostSize(dir+"/frame", "", 35, 320, 200, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	if err := h.Resize(360, 220); err != nil {
		t.Fatal(err)
	}
	if tw, th := h.TargetSize(); tw != 360 || th != 220 {
		t.Fatalf("TargetSize = %dx%d, want 360x220", tw, th)
	}
	if len(h.frame) != frameSizeFor(360, 220) {
		t.Fatalf("frame len = %d, want %d", len(h.frame), frameSizeFor(360, 220))
	}
	// Shrinking must NOT shrink/truncate the backing mapping (prevents reader SIGBUS).
	prevCap := len(h.frame)
	if err := h.Resize(320, 120); err != nil {
		t.Fatal(err)
	}
	if tw, th := h.TargetSize(); tw != 320 || th != 120 {
		t.Fatalf("shrink TargetSize = %dx%d, want 320x120", tw, th)
	}
	if len(h.frame) != prevCap {
		t.Fatalf("frame shrunk from %d to %d bytes; must keep high-water capacity", prevCap, len(h.frame))
	}
}
