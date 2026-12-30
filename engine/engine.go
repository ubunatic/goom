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
	"syscall"

	"github.com/ubunatic/goom/internal/doom"
	"github.com/ubunatic/goom/internal/platform/headless"
)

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
	if err := flags.Parse(args); err != nil {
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
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	h, err := newHost(framePath, os.Getenv("LOOM_DOOM_INPUT_SHM"), fps, sig)
	if err != nil {
		return err
	}
	defer h.close()
	g, err := doom.New(doom.Options{Platform: headless.New, Files: []string{*iwad}, Scale: 1, Host: h, NoSound: *noSound, SoundFont: *soundFont,
		FullView: os.Getenv("LOOM_DOOM_NATIVE_HUD") == "1",
		Episode: 1, Map: *mapNum, Skill: min(max(*skill, 1), 5) - 1})
	if err != nil {
		return err
	}
	defer g.Close()
	h.status = g.Status
	return g.Run()
}
