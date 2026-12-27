package headless

import (
	"encoding/binary"
	"testing"
)

func TestMixSound(t *testing.T) {
	lump := make([]byte, 8+32+100)
	binary.LittleEndian.PutUint16(lump, 3)
	binary.LittleEndian.PutUint16(lump[2:], 11025)
	binary.LittleEndian.PutUint32(lump[4:], 132)
	for i := 8; i < len(lump); i++ {
		lump[i] = 255
	}
	var m mixer
	m.init()
	m.audio = true
	if err := m.LoadSound("x", lump); err != nil {
		t.Fatal(err)
	}
	m.PlaySound("x", 0, 127, 0) // hard left
	out := make([]float32, 2*1000)
	if n, err := m.read(out); n != len(out) || err != nil {
		t.Fatal(n, err)
	}
	if out[0] <= 0.9 || out[1] != 0 {
		t.Errorf("first frame %v %v, want left only", out[0], out[1])
	}
	// 100 samples at 11025 Hz are 400 at the output rate
	if out[2*399] == 0 || out[2*400] != 0 || m.SoundPlaying(0) {
		t.Error("wrong sound length")
	}
}
