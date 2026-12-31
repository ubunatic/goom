// Package headless is the backend without a window: frames go to a
// platform.Host, sound is mixed in Go and played through PulseAudio or
// PipeWire. It needs no C compiler.
package headless

import (
	"errors"
	"fmt"
	"image"
	"os"

	"github.com/ubunatic/goom/internal/platform"
)

// Platform embeds the audio mixer and forwards video and input to the host.
type Platform struct {
	mixer
	host platform.Host
	w, h int
	rgba []byte
}

var _ platform.Platform = (*Platform)(nil)

// New needs cfg.Host. Missing audio is reported, not an error.
func New(cfg platform.Config) (platform.Platform, error) {
	if cfg.Host == nil {
		return nil, errors.New("headless: no host")
	}
	p := &Platform{host: cfg.Host}
	p.mixer.init()
	p.noMusic = cfg.NoMusic
	if !cfg.NoSound {
		if err := p.open(cfg); err != nil {
			fmt.Fprintln(os.Stderr, "goom: no audio:", err)
		}
	}
	return p, p.Resize(cfg.Width, cfg.Height)
}

func (p *Platform) Close() { p.close() }

func (p *Platform) Resize(w, h int) error {
	if rh, ok := p.host.(platform.ResizableHost); ok {
		if err := rh.Resize(w, h); err != nil {
			return err
		}
	}
	p.w, p.h, p.rgba = w, h, make([]byte, w*h*4)
	return nil
}

// ExactSize returns the host's requested exact pixel dimensions when the host
// supports dynamic resizing.
func (p *Platform) ExactSize() (int, int) {
	if rh, ok := p.host.(platform.ResizableHost); ok {
		return rh.TargetSize()
	}
	return 0, 0
}

// OutputSize has square pixels: Doom's are 1.2 times as tall as wide.
func (p *Platform) OutputSize() (int, int) { return p.w, p.h * 6 / 5 }

func (p *Platform) Present(screen []byte, pal *[256][3]byte) {
	for i, c := range screen {
		rgb := &pal[c]
		j := i * 4
		p.rgba[j], p.rgba[j+1], p.rgba[j+2], p.rgba[j+3] = rgb[0], rgb[1], rgb[2], 255
	}
	p.host.Present(p.rgba, p.w, p.h)
}

func (p *Platform) PollEvents(fn func(platform.Event)) { p.host.Events(fn) }

func (p *Platform) Fullscreen() bool     { return false }
func (p *Platform) ToggleFullscreen()    {}
func (p *Platform) SetIcon(*image.NRGBA) {}
func (p *Platform) SetMouseGrab(bool)    {}
func (p *Platform) Pad() platform.Pad    { return platform.Pad{} }
