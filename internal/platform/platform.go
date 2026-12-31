// Package platform is what the game needs from a window, input and audio
// backend. It is pure Go: package sdlwin draws in an SDL2 window, package
// headless hands the frames to an embedding program.
package platform

import "image"

// Host replaces the window and input devices for an embedding program, which
// gets the frames and supplies the events. It is used by package headless.
type Host interface {
	// Events passes on the input that arrived since the last call.
	Events(fn func(Event))
	// Present receives a w x h RGBA frame, valid until it returns. It must
	// block until the next frame is due, as there is no vsync to do that.
	Present(rgba []byte, w, h int)
}

// ResizableHost is optionally implemented by Hosts whose target pixel size
// can change at runtime (for example, when a terminal is resized).
type ResizableHost interface {
	TargetSize() (w, h int)
	Resize(w, h int) error
}

type Config struct {
	Host Host // used by headless only

	Title      string
	Width      int // size of the frame buffer
	Height     int
	Scale      int // initial window scale
	Fullscreen bool
	NoSound    bool
	NoMusic    bool
	SoundFont  string // SoundFont for MIDI music, empty to search
}

const NumChannels = 16

// Platform is an open backend.
type Platform interface {
	Close()

	Resize(w, h int) error
	OutputSize() (int, int)
	Present(screen []byte, pal *[256][3]byte)
	Fullscreen() bool
	ToggleFullscreen()
	SetIcon(img *image.NRGBA)

	PollEvents(fn func(Event))
	SetMouseGrab(on bool)
	Pad() Pad

	HasAudio() bool
	LoadSound(name string, lump []byte) error
	PlaySound(name string, channel, vol, sep int)
	UpdateSound(channel, vol, sep int)
	StopSound(channel int)
	SoundPlaying(channel int) bool
	PlayMusic(mid []byte, loop bool) error
	StopMusic()
	SetVolumes(sfx, music int)
}

// Open creates a backend, such as sdlwin.New or headless.New.
type Open func(Config) (Platform, error)
