package engine

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ubunatic/goom/internal/doom"
	"github.com/ubunatic/goom/internal/game"
	"github.com/ubunatic/goom/internal/platform"
)

// Layout shared with loom-doom (loom-games internal/doom/shm.go).
const (
	framePath = "/dev/shm/loom_doom_shm"

	width, height      = 320, 200
	headerSize         = 64
	pixelSize          = width * height * 4
	statsSize          = 64
	faceSize           = doom.FaceWidth * doom.FaceHeight * 4
	overlaySize        = 512
	menuOverlayVersion = 1
	menuOverlayTag     = 472 // v1 envelope starts in the reserved end of the legacy overlay

	ringCapacity  = 256
	ringEventSize = 56
	ringSize      = 64 + ringCapacity*ringEventSize + 64

	statsKnown, statsPlaying, statsMenu, statsBar = 1, 2, 4, 8
	statsFullView, statsFace                      = 16, 32
	statsAutomap, statsOverlay                    = 64, 128
)

func frameSizeFor(w, h int) int {
	return headerSize + w*h*4 + statsSize + faceSize + overlaySize + doom.MenuPayloadMax
}

// host connects the game to loom-doom's shared memory.
type host struct {
	w, h     int
	targetW  int
	targetH  int
	capacity int
	path     string
	frame    []byte
	ring     []byte // nil without input
	status   func() doom.Status
	quit     <-chan os.Signal
	period   time.Duration
	next     time.Time
	seq      uint64
}

func mapFile(path string, flags, size int) ([]byte, error) {
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if flags&os.O_CREATE != 0 {
		if err := f.Truncate(int64(size)); err != nil {
			return nil, err
		}
	} else if info, err := f.Stat(); err != nil || info.Size() < int64(size) {
		return nil, fmt.Errorf("%s: shorter than %d bytes", path, size)
	}
	return syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
}

func newHost(frame, ring string, fps int, quit <-chan os.Signal) (*host, error) {
	return newHostSize(frame, ring, fps, width, height, quit)
}

func newHostSize(frame, ring string, fps, w, ht int, quit <-chan os.Signal) (*host, error) {
	if w <= 0 || ht <= 0 {
		w, ht = width, height
	}
	h := &host{w: w, h: ht, targetW: w, targetH: ht, path: frame, quit: quit, period: time.Second / time.Duration(fps)}
	var err error
	h.capacity = frameSizeFor(w, ht)
	if h.frame, err = mapFile(frame, os.O_CREATE|os.O_RDWR, h.capacity); err != nil {
		return nil, fmt.Errorf("frame memory: %w", err)
	}
	h.storeSeq(0)
	if ring != "" {
		if h.ring, err = mapFile(ring, os.O_RDWR, ringSize); err != nil {
			h.close()
			return nil, fmt.Errorf("input ring: %w", err)
		}
	}
	return h, nil
}

func (h *host) TargetSize() (int, int) {
	return h.targetW, h.targetH
}

func (h *host) Resize(w, ht int) error {
	if w == h.w && ht == h.h {
		return nil
	}
	if w <= 0 || ht <= 0 || h.path == "" {
		return nil
	}
	needed := frameSizeFor(w, ht)
	// Never truncate the SHM file smaller: a reader with the old larger
	// mapping would hit SIGBUS if the backing file shrinks underneath it.
	if needed <= h.capacity && h.frame != nil {
		h.w, h.h = w, ht
		h.targetW, h.targetH = w, ht
		return nil
	}
	newFrame, err := mapFile(h.path, os.O_CREATE|os.O_RDWR, needed)
	if err != nil {
		return fmt.Errorf("resize frame memory: %w", err)
	}
	old := h.frame
	h.frame = newFrame
	h.capacity = needed
	h.w, h.h = w, ht
	h.targetW, h.targetH = w, ht
	if old != nil {
		_ = syscall.Munmap(old)
	}
	return nil
}

func (h *host) close() {
	syscall.Munmap(h.frame)
	if h.ring != nil {
		syscall.Munmap(h.ring)
	}
}

func (h *host) storeSeq(v uint64) {
	atomic.StoreUint64((*uint64)(unsafe.Pointer(&h.frame[0])), v)
}

// Events drains the input ring.
func (h *host) Events(fn func(platform.Event)) {
	select {
	case <-h.quit:
		fn(platform.Event{Type: platform.EvQuit})
	default:
	}
	if h.ring == nil {
		return
	}
	head := atomic.LoadUint32((*uint32)(unsafe.Pointer(&h.ring[0])))
	tailPtr := (*uint32)(unsafe.Pointer(&h.ring[4]))
	tail := atomic.LoadUint32(tailPtr)
	for ; tail != head; tail++ {
		off := 64 + int(tail%ringCapacity)*ringEventSize
		b := h.ring[off : off+ringEventSize]
		if rw, rh, ok := parseResizeEvent(b); ok {
			h.targetW, h.targetH = rw, rh
			continue
		}
		if ev, ok := translate(b); ok {
			fn(ev)
		}
	}
	atomic.StoreUint32(tailPtr, tail)
}

// SDL2 event types and mouse buttons of the input ring.
const (
	sdlWindowEvent                                                 = 0x200
	sdlWindowEventResized                                          = 5
	sdlKeyDown, sdlKeyUp                                           = 0x300, 0x301
	sdlMouseMotion, sdlMouseButtonDown, sdlMouseButtonUp, sdlWheel = 0x400, 0x401, 0x402, 0x403
	sdlButtonLeft, sdlButtonMiddle, sdlButtonRight                 = 1, 2, 3
)

func parseResizeEvent(b []byte) (int, int, bool) {
	le := binary.LittleEndian
	if le.Uint32(b) != sdlWindowEvent || b[12] != sdlWindowEventResized {
		return 0, 0, false
	}
	w := int(int32(le.Uint32(b[16:20])))
	h := int(int32(le.Uint32(b[20:24])))
	if w < 64 || h < 48 || w > 2048 || h > 2048 {
		return 0, 0, false
	}
	return w, h, true
}

// translate reads an SDL2 event. Text input events are not needed, the game
// takes characters from the key presses.
func translate(b []byte) (platform.Event, bool) {
	le := binary.LittleEndian
	switch t := le.Uint32(b); t {
	case sdlKeyDown, sdlKeyUp:
		return platform.KeyEvent(le.Uint32(b[20:]), le.Uint16(b[24:]), t == sdlKeyDown)
	case sdlMouseMotion:
		return platform.Event{Type: platform.EvMouseMove, DX: int(int32(le.Uint32(b[28:]))), DY: int(int32(le.Uint32(b[32:])))}, true
	case sdlMouseButtonDown, sdlMouseButtonUp:
		key, ok := map[byte]platform.Key{sdlButtonLeft: platform.KeyMouse1,
			sdlButtonRight: platform.KeyMouse2, sdlButtonMiddle: platform.KeyMouse3}[b[16]]
		ev := platform.Event{Type: platform.EvKeyUp, Key: key}
		if t == sdlMouseButtonDown {
			ev.Type = platform.EvKeyDown
		}
		return ev, ok
	case sdlWheel:
		y := int32(le.Uint32(b[20:]))
		key := platform.KeyWheelUp
		if y < 0 {
			key = platform.KeyWheelDown
		}
		return platform.Event{Type: platform.EvKeyDown, Key: key}, y != 0
	}
	return platform.Event{}, false
}

func monotonic() uint64 {
	var ts syscall.Timespec
	syscall.Syscall(syscall.SYS_CLOCK_GETTIME, 1 /* CLOCK_MONOTONIC */, uintptr(unsafe.Pointer(&ts)), 0)
	return uint64(ts.Nano())
}

// Present publishes a frame and waits for the next one to be due.
func (h *host) Present(rgba []byte, w, ht int) {
	if w == h.w && ht == h.h {
		h.publish(rgba)
	}
	h.next = h.next.Add(h.period)
	if d := time.Until(h.next); d > 0 {
		time.Sleep(d)
	} else {
		h.next = time.Now()
	}
}

func (h *host) publish(rgba []byte) {
	le := binary.LittleEndian
	uw, uh := uint32(h.w), uint32(h.h)
	pixLen := h.w * h.h * 4
	h.storeSeq(h.seq + 1) // odd: being written
	for i, v := range []uint32{uw, uh, uw * 4, 2 /* RGBA */} {
		le.PutUint32(h.frame[8+4*i:], v)
	}
	le.PutUint64(h.frame[24:], monotonic())
	for i, v := range []uint32{uw, uh, uw, uh, 3 /* headless */} {
		le.PutUint32(h.frame[32+4*i:], v)
	}
	copy(h.frame[headerSize:headerSize+pixLen], rgba)
	h.putStats(h.frame[headerSize+pixLen:])
	h.seq += 2
	h.storeSeq(h.seq)
}

func (h *host) putStats(b []byte) {
	clear(b[:statsSize+faceSize+overlaySize])
	if h.status == nil {
		return
	}
	s := h.status()
	flags := uint32(statsKnown)
	if s.Menu {
		flags |= statsMenu
	}
	if s.Automap {
		flags |= statsAutomap
	}
	if s.FullView {
		flags |= statsFullView
	}
	if s.HasFace && s.FaceRGBA != nil {
		flags |= statsFace
		copy(b[statsSize:], s.FaceRGBA[:])
	}
	le := binary.LittleEndian
	if p := s.Player; s.Playing && p != nil {
		flags |= statsPlaying
		if !s.FullView || s.Automap {
			flags |= statsBar
		}
		values := []int{p.Health, p.ArmorPoints, int(p.ReadyWeapon)}
		for i := range game.NumAmmo {
			values = append(values, p.Ammo[i])
		}
		for i := range game.NumAmmo {
			values = append(values, p.MaxAmmo[i])
		}
		for i, v := range values {
			le.PutUint32(b[4+4*i:], uint32(int32(v)))
		}
		var weapons, keys uint32
		for i, owned := range p.WeaponOwned {
			if owned {
				weapons |= 1 << i
			}
		}
		for i, owned := range p.Cards {
			if owned {
				keys |= 1 << i
			}
		}
		le.PutUint32(b[48:], weapons)
		le.PutUint32(b[52:], keys)
	}
	if s.Message != "" || len(s.MenuLabels) > 0 || s.Overlay != nil {
		flags |= statsOverlay
		ov := b[statsSize+faceSize : statsSize+faceSize+overlaySize]
		msg := s.Message
		if len(msg) > 80 {
			msg = msg[:80]
		}
		ov[0] = uint8(len(msg))
		copy(ov[8:88], msg)
		if len(s.MenuLabels) > 0 {
			ov[1] = 0xff
			if s.MenuItem >= 0 && s.MenuItem < len(s.MenuLabels) {
				ov[1] = uint8(s.MenuItem)
			}
			n := len(s.MenuLabels)
			if n > 16 {
				n = 16
			}
			ov[2] = uint8(n)
			ov[3] = uint8(s.MenuSkull & 1)
			le.PutUint16(ov[4:6], uint16(s.MenuX))
			le.PutUint16(ov[6:8], uint16(s.MenuY))
			joined := ""
			for i := 0; i < n; i++ {
				if i > 0 {
					joined += "\n"
				}
				joined += s.MenuLabels[i]
			}
			if len(joined) > 384 {
				joined = joined[:384]
			}
			copy(ov[88:menuOverlayTag], joined)
		}
		if s.Overlay != nil {
			tail := b[statsSize+faceSize+overlaySize:]
			if size := putMenuOverlay(tail, s.Overlay); size != 0 {
				ov[menuOverlayTag] = menuOverlayVersion
				le.PutUint16(ov[menuOverlayTag+2:], uint16(size))
			}
		}
	}
	le.PutUint32(b, flags)
}

// v1: length-prefixed JSON metadata followed by two optional RGBA patches.
func putMenuOverlay(b []byte, o *doom.OverlayFrame) int {
	size := 2 + len(o.Metadata) + 8
	for _, p := range []*image.RGBA{o.Logo, o.Cursor} {
		if p != nil {
			size += len(p.Pix)
		}
	}
	if size > len(b) || size > doom.MenuPayloadMax || len(o.Metadata) == 0 {
		return 0
	}
	le := binary.LittleEndian
	le.PutUint16(b, uint16(len(o.Metadata)))
	pos := 2 + copy(b[2:], o.Metadata)
	for _, p := range []*image.RGBA{o.Logo, o.Cursor} {
		clear(b[pos : pos+4])
		if p != nil {
			le.PutUint16(b[pos:], uint16(p.Rect.Dx()))
			le.PutUint16(b[pos+2:], uint16(p.Rect.Dy()))
			pos += copy(b[pos+4:], p.Pix)
		}
		pos += 4
	}
	return size
}
