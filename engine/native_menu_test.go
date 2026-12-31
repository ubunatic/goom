package engine

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/ubunatic/goom/internal/doom"
	"github.com/ubunatic/goom/internal/platform"
	"github.com/ubunatic/goom/internal/platform/headless"
)

// menuCaptureHost opens the menu in the first frame and captures that frame
// through the real SHM encoder without needing a terminal or a live mapping.
type menuCaptureHost struct {
	*host
	captured bool
}

func (h *menuCaptureHost) Events(fn func(platform.Event)) {
	if h.captured {
		fn(platform.Event{Type: platform.EvQuit})
	} else {
		fn(platform.Event{Type: platform.EvKeyDown, Key: platform.KeyEscape})
	}
}

func (h *menuCaptureHost) Present(rgba []byte, _, _ int) {
	if !h.captured {
		h.publish(rgba)
		h.captured = true
	}
}

func TestNativeMainMenuFrame(t *testing.T) {
	wad := os.Getenv("LOOM_DOOM_MENU_WAD")
	if wad == "" {
		wad = filepath.Join("..", "data", "DOOM1.WAD")
	}
	const w, height = 240, 156 // reference preview viewport
	capture := func(fullView, nativeMenu bool, openOnMap int) []byte {
		t.Helper()
		h := &menuCaptureHost{host: &host{w: w, h: height, frame: make([]byte, frameSizeFor(w, height))}}
		g, err := doom.New(doom.Options{
			Platform: headless.New, Host: h, NoSound: true, Files: []string{wad},
			Width: w, Height: height, FullView: fullView, NativeMenu: nativeMenu,
			Map: openOnMap, ShotPath: "unused", ShotTics: 1000, // keep user settings untouched
		})
		if err != nil {
			t.Fatal(err)
		}
		defer g.Close()
		h.status = g.Status
		if err := g.Run(); err != nil {
			t.Fatal(err)
		}
		return h.frame
	}
	frame := capture(true, true, 1)
	offset := headerSize + w*height*4 + statsSize + faceSize
	ov, tail := frame[offset:offset+overlaySize], frame[offset+overlaySize:]
	if ov[2] != 6 || ov[mainMenuTag] != mainMenuVersion {
		t.Fatalf("no main overlay: labels=%d version=%d", ov[2], ov[mainMenuTag])
	}
	le := binary.LittleEndian
	lw, lh := int(le.Uint16(tail)), int(le.Uint16(tail[2:]))
	skull := tail[4+lw*lh*4:]
	if lw != 123 || lh != 60 || le.Uint16(skull) != 20 || le.Uint16(skull[2:]) != 19 {
		t.Fatalf("unexpected WAD patch dimensions: %dx%d and %dx%d", lw, lh, le.Uint16(skull), le.Uint16(skull[2:]))
	}
	legacy := capture(true, false, 1)
	if legacy[offset+mainMenuTag] != 0 || legacy[offset+2] != 6 {
		t.Fatal("old reader should still get legacy menu labels and baked sprites")
	}
	if string(legacy[headerSize:headerSize+w*height*4]) == string(frame[headerSize:headerSize+w*height*4]) {
		t.Fatal("clean scene still contains baked-in menu sprites")
	}
	if plain := capture(false, true, 1); plain[offset+mainMenuTag] != 0 || plain[offset+2] != 0 {
		t.Fatal("non-FullView frame unexpectedly exported menu metadata")
	}
	if path := os.Getenv("LOOM_DOOM_MENU_FRAME_OUT"); path != "" {
		if err := os.WriteFile(path, frame, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
