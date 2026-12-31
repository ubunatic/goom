package engine

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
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
	keys     []platform.Key
}

func (h *menuCaptureHost) Events(fn func(platform.Event)) {
	if h.captured {
		fn(platform.Event{Type: platform.EvQuit})
	} else {
		for _, key := range h.keys {
			fn(platform.Event{Type: platform.EvKeyDown, Key: key})
		}
	}
}

func (h *menuCaptureHost) Present(rgba []byte, _, _ int) {
	if !h.captured {
		h.publish(rgba)
		h.captured = true
	}
}

func TestNativeMenuFrames(t *testing.T) {
	wad := os.Getenv("LOOM_DOOM_MENU_WAD")
	if wad == "" {
		wad = filepath.Join("..", "data", "DOOM1.WAD")
	}
	capture := func(w, height int, fullView, native bool, keys ...platform.Key) []byte {
		t.Helper()
		h := &menuCaptureHost{host: &host{w: w, h: height, frame: make([]byte, frameSizeFor(w, height))}, keys: keys}
		g, err := doom.New(doom.Options{Platform: headless.New, Host: h, NoSound: true, Files: []string{wad}, Width: w, Height: height, FullView: fullView, NativeMenu: native, Map: 1, ShotPath: "unused", ShotTics: 1000})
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
	esc, enter, down := platform.KeyEscape, platform.KeyEnter, platform.KeyDown
	for _, tc := range []struct {
		name, page string
		w, h       int
		keys       []platform.Key
		count      int
	}{
		{"main", "main", 240, 156, []platform.Key{esc}, 6},
		{"episode", "episode", 264, 108, []platform.Key{esc, enter}, 3},
		{"episode-narrow", "episode", 160, 144, []platform.Key{esc, enter}, 3},
		{"skill", "skill", 264, 144, []platform.Key{esc, enter, enter}, 5},
		{"options", "options", 264, 132, []platform.Key{esc, 'o', enter, down, down, down}, 5},
		{"sound", "sound", 264, 108, []platform.Key{esc, 'o', enter, 's', enter}, 2},
		{"prompt", "prompt", 264, 132, []platform.Key{esc, 'q', enter}, 0},
		{"load", "load", 320, 200, []platform.Key{esc, 'l', enter}, 6},
		{"save", "save", 320, 200, []platform.Key{esc, 's', enter}, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := capture(tc.w, tc.h, true, true, tc.keys...)
			start := headerSize + tc.w*tc.h*4 + statsSize + faceSize
			ov, tail := f[start:start+overlaySize], f[start+overlaySize:]
			if ov[menuOverlayTag] != menuOverlayVersion {
				t.Fatal("missing v1 tag")
			}
			n := int(binary.LittleEndian.Uint16(tail))
			var data doom.MenuOverlay
			if err := json.Unmarshal(tail[2:2+n], &data); err != nil {
				t.Fatal(err)
			}
			if data.Page != tc.page || len(data.Items) != tc.count || data.LevelTitle == "" {
				t.Fatalf("bad overlay: %+v", data)
			}
			if tc.page == "main" {
				patch := tail[2+n:]
				le := binary.LittleEndian
				w, h := int(le.Uint16(patch)), int(le.Uint16(patch[2:]))
				if w != 123 || h != 60 {
					t.Fatalf("logo=%dx%d", w, h)
				}
				skull := patch[4+w*h*4:]
				if le.Uint16(skull) != 20 || le.Uint16(skull[2:]) != 19 {
					t.Fatal("bad skull patch")
				}
			}
			if tc.page == "options" && (data.Items[1].Toggle != "ON" || data.Items[2].Toggle != "OFF" || data.Items[3].Max != 9 || data.Selected != 3) {
				t.Fatalf("bad options controls: %+v", data)
			}
			if tc.page == "sound" && (data.Items[0].Max != 15 || data.Items[1].Max != 15) {
				t.Fatalf("bad sound controls: %+v", data)
			}
			if tc.page == "prompt" && data.Prompt == "" {
				t.Fatal("missing prompt")
			}
			legacy := capture(tc.w, tc.h, true, false, tc.keys...)
			if legacy[start+menuOverlayTag] != 0 {
				t.Fatal("extension without capability")
			}
			same := bytes.Equal(legacy[headerSize:headerSize+tc.w*tc.h*4], f[headerSize:headerSize+tc.w*tc.h*4])
			if same != (tc.page == "load" || tc.page == "save") {
				t.Fatal("baked contents did not follow replacement policy")
			}
			if dir := os.Getenv("LOOM_DOOM_MENU_CAPTURE_DIR"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, tc.name+".frame"), f, 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	plain := capture(240, 156, false, true, esc)
	if plain[headerSize+240*156*4+statsSize+faceSize+menuOverlayTag] != 0 {
		t.Fatal("extension without FullView")
	}
}
