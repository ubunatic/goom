// Package engine runs goom without a window as the engine of loom-doom. It
// speaks the shared memory protocol of loom-doom's Chocolate Doom shim: it
// publishes 320x200 frames and game values, and reads SDL2 input events from
// the ring named by LOOM_DOOM_INPUT_SHM.
package engine

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/ubunatic/goom/internal/doom"
	"github.com/ubunatic/goom/internal/platform/headless"
)

func parseAspect(s string) ([2]int, error) {
	if s == "" {
		return [2]int{}, nil
	}
	wStr, hStr, ok := strings.Cut(s, ":")
	if !ok {
		return [2]int{}, fmt.Errorf("invalid -aspect %q: expected W:H", s)
	}
	w, errW := strconv.Atoi(wStr)
	h, errH := strconv.Atoi(hStr)
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return [2]int{}, fmt.Errorf("invalid -aspect %q: expected positive W:H", s)
	}
	return [2]int{w, h}, nil
}

func findIWAD() (string, error) {
	home, _ := os.UserHomeDir()
	for _, dir := range []string{filepath.Join(home, ".local/share/games/doom"), "/usr/share/games/doom", "data", "."} {
		for _, name := range []string{"doom2.wad", "doom.wad", "doom1.wad", "DOOM2.WAD", "DOOM.WAD", "DOOM1.WAD"} {
			p := filepath.Join(dir, name)
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("no IWAD found, use -iwad")
}

// Run plays until the game is quit. args are the command line flags.
func Run(args []string) error {
	flags := flag.NewFlagSet("goom", flag.ContinueOnError)
	iwad := flags.String("iwad", "", "IWAD file")
	skill := flags.Int("skill", 3, "skill level 1-5")
	mapNum := flags.Int("map", 0, "start a map of episode 1 directly instead of the title screen")
	noSound := flags.Bool("nosound", false, "disable all audio")
	soundFont := flags.String("soundfont", "", "SoundFont (.sf2/.sf3/.dls) for MIDI music (default: common locations)")
	scale := flags.Int("scale", 1, "render scale multiplier (height = 200*scale)")
	aspectFlag := flags.String("aspect", "", "target aspect ratio W:H (e.g. 16:9); widens viewport up to 21:9")
	exactW := flags.Int("width", 0, "exact render width in pixels (with -height, overrides -scale/-aspect)")
	exactH := flags.Int("height", 0, "exact render height in pixels (with -width, overrides -scale/-aspect)")
	fullView := flags.Bool("fullview", os.Getenv("LOOM_DOOM_NATIVE_HUD") == "1", "render full height without STBAR and export face patch")
	if err := flags.Parse(args); err != nil {
		return err
	}
	aspect, err := parseAspect(*aspectFlag)
	if err != nil {
		return err
	}
	if *iwad == "" {
		var err error
		if *iwad, err = findIWAD(); err != nil {
			return err
		}
	}
	fps, err := strconv.Atoi(os.Getenv("LOOM_DOOM_FPS"))
	if err != nil || fps <= 0 {
		fps = 35
	}
	frameW, frameH := doom.FrameSize(*scale, aspect)
	if *exactW > 0 && *exactH > 0 {
		frameW, frameH = *exactW, *exactH
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	h, err := newHostSize(framePath, os.Getenv("LOOM_DOOM_INPUT_SHM"), fps, frameW, frameH, sig)
	if err != nil {
		return err
	}
	defer h.close()
	g, err := doom.New(doom.Options{Platform: headless.New, Files: []string{*iwad}, Scale: max(*scale, 1), Aspect: aspect, Width: *exactW, Height: *exactH, Host: h, NoSound: *noSound, SoundFont: *soundFont,
		FullView: *fullView, NativeMenu: *fullView && os.Getenv("LOOM_DOOM_MENU_OVERLAY") == "1",
		Episode: 1, Map: *mapNum, Skill: min(max(*skill, 1), 5) - 1})
	if err != nil {
		return err
	}
	defer g.Close()
	h.status = g.Status
	return g.Run()
}
