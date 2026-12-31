package engine

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ubunatic/goom/internal/doom"
	"github.com/ubunatic/goom/internal/game"
	"github.com/ubunatic/goom/internal/platform"
	"github.com/ubunatic/goom/internal/platform/headless"
)

// menuCaptureHost opens the menu in the first frame and captures that frame
// through the real SHM encoder without needing a terminal or a live mapping.
type menuCaptureHost struct {
	*host
	captured bool
	keys     []platform.Key
	waitFor  func(doom.Status) bool
	attempts int
}

func (h *menuCaptureHost) Events(fn func(platform.Event)) {
	if h.captured || h.attempts >= 120 {
		fn(platform.Event{Type: platform.EvQuit})
		return
	}
	h.attempts++
	if h.attempts != 1 {
		// Skip the crawl once the game has entered its finale. No input skips
		// the story screen itself: stop sending keys as soon as the text is full.
		if h.waitFor != nil && h.attempts == 5 && !h.status().Playing {
			fn(platform.Event{Type: platform.EvKeyDown, Key: platform.KeyEnter})
		}
		return
	}
	for _, key := range h.keys {
		fn(platform.Event{Type: platform.EvKeyDown, Key: key, Char: rune(key)})
	}
}

func (h *menuCaptureHost) Present(rgba []byte, _, _ int) {
	if !h.captured && (h.waitFor == nil || h.waitFor(h.status())) {
		h.publish(rgba)
		h.captured = true
	}
	if !h.captured {
		h.host.Present(nil, 0, 0)
	}
}

// A world extension triggers the real finale transition without playing a map.
type exitForPreview struct{}

func (exitForPreview) Attach(w *game.World)    { w.ExitLevel = true }
func (exitForPreview) Tic(*game.World)         {}
func (exitForPreview) Label(*game.Mobj) string { return "" }
func (exitForPreview) Close()                  {}

func finalePreviewWAD(t *testing.T) string {
	t.Helper()
	data := []byte(`map E1M8 { nointermission = true }`)
	b := []byte("PWAD")
	le := binary.LittleEndian
	b = le.AppendUint32(b, 1)
	b = le.AppendUint32(b, uint32(12+len(data)))
	b = append(b, data...)
	b = le.AppendUint32(b, 12)
	b = le.AppendUint32(b, uint32(len(data)))
	b = append(b, "UMAPINFO"...)
	p := filepath.Join(t.TempDir(), "finale.wad")
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNativeMenuFrames(t *testing.T) {
	wad := os.Getenv("LOOM_DOOM_MENU_WAD")
	if wad == "" {
		wad = filepath.Join("..", "data", "DOOM1.WAD")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	finale := finalePreviewWAD(t)
	capture := func(name string, w, height int, fullView, native bool, keys ...platform.Key) []byte {
		t.Helper()
		h := &menuCaptureHost{host: &host{w: w, h: height, period: time.Second / 35, next: time.Now(), frame: make([]byte, frameSizeFor(w, height))}, keys: keys}
		opts := doom.Options{Platform: headless.New, Host: h, NoSound: true, Files: []string{wad}, Width: w, Height: height, FullView: fullView, NativeMenu: native, Map: 1, ShotPath: "unused", ShotTics: 1000}
		if strings.HasPrefix(name, "finale") {
			opts.Files = append(opts.Files, finale)
			opts.Map = 8
			opts.Extensions = []doom.Extension{exitForPreview{}}
			h.waitFor = func(s doom.Status) bool {
				return s.Overlay != nil && func() bool {
					var m doom.MenuOverlay
					return json.Unmarshal(s.Overlay.Metadata, &m) == nil && m.Finale != "" && m.Finale == m.FinaleStory
				}()
			}
		}
		if strings.HasPrefix(name, "save-edit") {
			h.waitFor = func(s doom.Status) bool {
				return s.Overlay != nil && bytes.Contains(s.Overlay.Metadata, []byte(`"cursor":true`))
			}
		}
		g, err := doom.New(opts)
		if err != nil {
			t.Fatal(err)
		}
		defer g.Close()
		h.status = g.Status
		if err := g.Run(); err != nil {
			t.Fatal(err)
		}
		if !h.captured {
			t.Fatalf("did not capture %s", name)
		}
		return h.frame
	}
	esc, enter, down := platform.KeyEscape, platform.KeyEnter, platform.KeyDown
	for _, seed := range []struct {
		slot platform.Key
		desc string
	}{{'1', "HANGAR START"}, {'3', "TOXIC REFINERY"}} {
		keys := []platform.Key{esc, 's', enter, seed.slot, enter}
		for _, r := range seed.desc {
			keys = append(keys, platform.Key(r))
		}
		capture("seed", 264, 150, true, true, append(keys, enter)...)
	}
	type preview struct {
		name, page string
		w, h       int
		keys       []platform.Key
		count      int
	}
	cases := []preview{
		{"main", "main", 240, 156, []platform.Key{esc}, 6},
		{"episode", "episode", 264, 108, []platform.Key{esc, enter}, 3},
		{"episode-narrow", "episode", 160, 144, []platform.Key{esc, enter}, 3},
		{"skill", "skill", 264, 144, []platform.Key{esc, enter, enter}, 5},
		{"options", "options", 264, 132, []platform.Key{esc, 'o', enter, down, down, down}, 5},
		{"sound", "sound", 264, 108, []platform.Key{esc, 'o', enter, 's', enter}, 2},
		{"prompt", "prompt", 264, 132, []platform.Key{esc, 'q', enter}, 0},
		{"load", "load", 264, 150, []platform.Key{esc, 'l', enter}, 6},
		{"save", "save", 264, 150, []platform.Key{esc, 's', enter}, 6},
		{"save-edit", "save", 264, 150, []platform.Key{esc, 's', enter, down, enter, 't', 'o', 'x', 'i', 'c', ' ', '2', ',', ' ', 'a', '-', 'b', '.'}, 6},
		{"load-narrow", "load", 160, 150, []platform.Key{esc, 'l', enter}, 6},
		{"save-narrow", "save", 160, 96, []platform.Key{esc, 's', enter}, 6},
		{"hud-message", "", 280, 150, []platform.Key{platform.KeyF11}, 0},
		{"automap", "", 320, 198, []platform.Key{platform.KeyTab}, 0},
		{"finale", "", 264, 150, nil, 0},
	}
	for _, tc := range cases[:9] {
		if tc.name == "episode-narrow" {
			continue
		}
		for _, rows := range []int{24, 32} {
			small := tc
			small.name = fmt.Sprintf("%s-80x%d", tc.name, rows)
			small.w, small.h = 160, (rows-1)*3
			cases = append(cases, small)
		}
	}
	edit := []platform.Key{esc, 's', enter, '6', enter, 'l', 'a', 's', 't', ' ', 's', 'l', 'o', 't', '.'}
	cases = append(cases, preview{"save-edit-80x24", "save", 160, 69, edit, 6}, preview{"finale-80x24", "", 160, 69, nil, 0})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := capture(tc.name, tc.w, tc.h, true, true, tc.keys...)
			start := headerSize + tc.w*tc.h*4 + statsSize + faceSize
			ov, tail := f[start:start+overlaySize], f[start+overlaySize:]
			if tc.name != "hud-message" && ov[menuOverlayTag] != menuOverlayVersion {
				t.Fatal("missing v1 tag")
			}
			n := int(binary.LittleEndian.Uint16(tail))
			var data doom.MenuOverlay
			if n > 0 {
				if err := json.Unmarshal(tail[2:2+n], &data); err != nil {
					t.Fatal(err)
				}
			}
			if data.Page != tc.page || len(data.Items) != tc.count {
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
			if tc.page == "skill" && (data.Items[0].Label != "I'm Too Young To Die" || data.Items[1].Label != "Hey, Not Too Rough") {
				t.Fatalf("unexpected skill names: %+v", data.Items)
			}
			if tc.name == "save-edit" && (data.Selected != 1 || !data.Items[1].Cursor || data.Items[1].Label != "TOXIC 2, A-B.") {
				t.Fatalf("bad edit data: %+v", data)
			}
			if tc.name == "save-edit-80x24" && (data.Selected != 5 || !data.Items[5].Cursor || data.Items[5].Label != "LAST SLOT.") {
				t.Fatalf("bad last slot: %+v", data)
			}
			if tc.name == "automap" && data.AutomapTitle == "" {
				t.Fatal("missing automap title")
			}
			if tc.name == "hud-message" && (ov[0] == 0 || ov[menuOverlayTag] != 0) {
				t.Fatal("missing HUD message")
			}
			if strings.HasPrefix(tc.name, "finale") && (len(data.Finale) < 200 || data.Finale != data.FinaleStory) {
				t.Fatal("missing finale text")
			}
			if !strings.HasPrefix(tc.name, "finale") && !strings.HasPrefix(tc.name, "save-edit") {
				legacy := capture("legacy", tc.w, tc.h, true, false, tc.keys...)
				if legacy[start+menuOverlayTag] != 0 {
					t.Fatal("extension without capability")
				}
				same := bytes.Equal(legacy[headerSize:headerSize+tc.w*tc.h*4], f[headerSize:headerSize+tc.w*tc.h*4])
				if (tc.name == "hud-message" && !same) || (!strings.Contains(tc.name, "-80x") && tc.name != "hud-message" && same) {
					t.Fatal("baked contents did not follow replacement policy")
				}
			}
			if dir := os.Getenv("LOOM_DOOM_MENU_CAPTURE_DIR"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, tc.name+".frame"), f, 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	plain := capture("plain", 240, 156, false, true, esc)
	if plain[headerSize+240*156*4+statsSize+faceSize+menuOverlayTag] != 0 {
		t.Fatal("extension without FullView")
	}
}
