package headless

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/jfreymuth/pulse"
	"github.com/sinshu/go-meltysynth/meltysynth"

	"github.com/ubunatic/goom/internal/platform"
)

const (
	rate = 44100
	// musicGain balances the synth against the sound effects and avoids clipping.
	musicGain = 0.5
)

type voice struct {
	data        []float32
	pos         int
	left, right float32
}

// mixer mixes the sound effects and the synthesized music.
type mixer struct {
	mu      sync.Mutex
	sounds  map[string][]float32 // mono at the output rate
	voices  [platform.NumChannels]voice
	sfxVol  int
	music   float32
	noMusic bool
	audio   bool
	seq     *meltysynth.MidiFileSequencer // nil without a SoundFont
	l, r    []float32

	client *pulse.Client
	stream *pulse.PlaybackStream
}

func (m *mixer) init() {
	m.sounds = map[string][]float32{}
	m.sfxVol, m.music = 15, musicGain
}

var soundFontCandidates = []string{
	"/usr/share/soundfonts/default.sf2",
	"/usr/share/soundfonts/FluidR3_GM.sf2",
	"/usr/share/sounds/sf2/FluidR3_GM.sf2",
	"/usr/share/sounds/sf2/default-GM.sf2",
}

func findSoundFont(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv("SDL_SOUNDFONTS"); env != "" {
		return env
	}
	candidates := soundFontCandidates
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append([]string{filepath.Join(home, ".local/share/soundfonts/default.sf2")}, candidates...)
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func loadSynth(path string) (*meltysynth.MidiFileSequencer, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sf, err := meltysynth.NewSoundFont(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	synth, err := meltysynth.NewSynthesizer(sf, meltysynth.NewSynthesizerSettings(rate))
	if err != nil {
		return nil, err
	}
	return meltysynth.NewMidiFileSequencer(synth), nil
}

// open connects to the sound server and loads the SoundFont.
func (m *mixer) open(cfg platform.Config) error {
	client, err := pulse.NewClient(pulse.ClientApplicationName(cfg.Title))
	if err != nil {
		return err
	}
	if !cfg.NoMusic {
		if sf := findSoundFont(cfg.SoundFont); sf == "" {
			fmt.Fprintln(os.Stderr, "goom: no SoundFont found, no music (install a General MIDI .sf2 SoundFont, or use -soundfont)")
		} else if m.seq, err = loadSynth(sf); err != nil {
			fmt.Fprintln(os.Stderr, "goom: no music:", err)
		}
	}
	stream, err := client.NewPlayback(pulse.Float32Reader(m.read), pulse.PlaybackStereo,
		pulse.PlaybackSampleRate(rate), pulse.PlaybackLatency(0.05))
	if err != nil {
		client.Close()
		return err
	}
	m.client, m.stream, m.audio = client, stream, true
	stream.Start()
	return nil
}

func (m *mixer) close() {
	if !m.audio {
		return
	}
	m.stream.Stop()
	m.stream.Close()
	m.client.Close()
	m.audio = false
}

// read fills out with interleaved stereo samples.
func (m *mixer) read(out []float32) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	frames := len(out) / 2
	clear(out)
	if m.seq != nil {
		if cap(m.l) < frames {
			m.l, m.r = make([]float32, frames), make([]float32, frames)
		}
		l, r := m.l[:frames], m.r[:frames]
		m.seq.Render(l, r)
		for i := range frames {
			out[2*i], out[2*i+1] = l[i]*m.music, r[i]*m.music
		}
	}
	for c := range m.voices {
		v := &m.voices[c]
		for i := 0; i < frames && v.pos < len(v.data); i, v.pos = i+1, v.pos+1 {
			out[2*i] += v.data[v.pos] * v.left
			out[2*i+1] += v.data[v.pos] * v.right
		}
	}
	for i, s := range out {
		out[i] = max(min(s, 1), -1)
	}
	return frames * 2, nil
}

func (m *mixer) HasAudio() bool { return m.audio }

// decodeDMX converts a DMX sound lump to mono samples at the output rate.
func decodeDMX(lump []byte) ([]float32, error) {
	if len(lump) < 8 || binary.LittleEndian.Uint16(lump) != 3 {
		return nil, errors.New("unknown format")
	}
	from := int(binary.LittleEndian.Uint16(lump[2:]))
	n := int(binary.LittleEndian.Uint32(lump[4:]))
	samples := lump[8:]
	samples = samples[:min(n, len(samples))]
	// DMX pads 16 samples at either end
	if len(samples) > 32 {
		samples = samples[16 : len(samples)-16]
	}
	if from == 0 || len(samples) == 0 {
		return nil, errors.New("empty sound")
	}
	at := func(i int) float32 { return (float32(samples[min(i, len(samples)-1)]) - 128) / 128 }
	out := make([]float32, len(samples)*rate/from)
	for i := range out {
		pos := float64(i) * float64(from) / rate
		j := int(pos)
		out[i] = at(j) + (at(j+1)-at(j))*float32(pos-float64(j))
	}
	return out, nil
}

// LoadSound registers a DMX sound lump.
func (m *mixer) LoadSound(name string, lump []byte) error {
	data, err := decodeDMX(lump)
	if err != nil {
		return fmt.Errorf("sound %s: %w", name, err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sounds[name] = data
	return nil
}

func (m *mixer) valid(channel int) bool { return channel >= 0 && channel < len(m.voices) }

// PlaySound: vol 0..127, sep 0 (left) .. 255 (right).
func (m *mixer) PlaySound(name string, channel, vol, sep int) {
	if !m.valid(channel) {
		return
	}
	m.UpdateSound(channel, vol, sep)
	m.mu.Lock()
	defer m.mu.Unlock()
	if data := m.sounds[name]; data != nil {
		m.voices[channel].data, m.voices[channel].pos = data, 0
	}
}

func (m *mixer) UpdateSound(channel, vol, sep int) {
	if !m.valid(channel) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gain := float32(min(max(vol, 0), 127)*m.sfxVol/15) / 128
	sep = min(max(sep, 0), 255)
	m.voices[channel].left = gain * float32(255-sep) / 255
	m.voices[channel].right = gain * float32(sep) / 255
}

func (m *mixer) StopSound(channel int) {
	if !m.valid(channel) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.voices[channel].data = nil
}

func (m *mixer) SoundPlaying(channel int) bool {
	if !m.audio || !m.valid(channel) {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.voices[channel].pos < len(m.voices[channel].data)
}

func (m *mixer) PlayMusic(mid []byte, loop bool) error {
	if m.seq == nil || m.noMusic {
		return nil
	}
	file, err := meltysynth.NewMidiFile(bytes.NewReader(mid))
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq.Play(file, loop)
	return nil
}

func (m *mixer) StopMusic() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seq != nil {
		m.seq.Stop()
	}
}

// SetVolumes takes 0..15.
func (m *mixer) SetVolumes(sfx, music int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sfxVol = min(max(sfx, 0), 15)
	m.music = float32(min(max(music, 0), 15)) / 15 * musicGain
}
