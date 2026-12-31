package doom

import (
	"image"
	"strings"

	"github.com/ubunatic/goom/internal/game"
	"github.com/ubunatic/goom/internal/platform"
)

const lineHeight = 16

type menuItem struct {
	patch  string
	label  string // drawn with the HUD font when there is no patch
	hotkey rune
	choose func()
	slider *int // left/right adjust this value
	max    int
	after  func() // called after a slider changed
	slot   bool   // a save game slot, drawn as a text box
}

type menuPage struct {
	title      string
	titleX     int
	titleY     int
	x, y       int
	items      []menuItem
	parent     *menuPage
	last       int
	drawExtras func(m *menuSystem)
}

type menuSystem struct {
	g         *Game
	active    bool
	page      *menuPage
	item      int
	skullTime int

	prompt    string
	promptYes func()
	promptYN  bool

	helpPages []string
	helpIndex int // -1 when no help page is shown

	main, episode, skill, options, sound *menuPage
	load, save                           *menuPage
	episodes                             []episode
	chosen                               mapRef

	slots    [saveSlots]string // descriptions of the save slots
	editSlot int               // slot whose description is being typed, -1 none
	editText string

	menuImages   map[string]*image.RGBA
	logo, cursor *image.RGBA // set only when omitted from this frame
}

func newMenu(g *Game) *menuSystem {
	m := &menuSystem{g: g, helpIndex: -1, editSlot: -1}
	m.main = &menuPage{title: "M_DOOM", titleX: 94, titleY: 2, x: 97, y: 64, items: []menuItem{
		{patch: "M_NGAME", hotkey: 'n', choose: m.chooseNewGame},
		{patch: "M_OPTION", hotkey: 'o', choose: func() { m.setPage(m.options) }},
		{patch: "M_LOADG", hotkey: 'l', choose: m.openLoad},
		{patch: "M_SAVEG", hotkey: 's', choose: m.openSave},
		{patch: "M_RDTHIS", hotkey: 'r', choose: m.readThis},
		{patch: "M_QUITG", hotkey: 'q', choose: m.quit},
	}}
	if g.mode == game.Commercial {
		// Doom II has no "read this"
		m.main.items = append(m.main.items[:4], m.main.items[5])
	}

	m.episode = &menuPage{title: "M_EPISOD", titleX: 54, titleY: 38, x: 48, y: 63, parent: m.main}
	m.episodes = g.episodes()
	for i, e := range m.episodes {
		it := menuItem{patch: e.patch, hotkey: e.key, choose: func() { m.chooseEpisode(i) }}
		if g.gfx.Patch(e.patch) == nil {
			it.patch, it.label = "", strings.ToUpper(e.name)
		}
		m.episode.items = append(m.episode.items, it)
	}

	m.skill = &menuPage{title: "M_NEWG", titleX: 96, titleY: 14, x: 48, y: 63, last: 2,
		drawExtras: func(m *menuSystem) { m.g.v.named(54, 38, "M_SKILL") }}
	for i, name := range []string{"M_JKILL", "M_ROUGH", "M_HURT", "M_ULTRA", "M_NMARE"} {
		sk := i
		m.skill.items = append(m.skill.items, menuItem{patch: name, choose: func() { m.chooseSkill(sk) }})
	}

	s := &g.settings
	m.options = &menuPage{title: "M_OPTTTL", titleX: 108, titleY: 15, x: 60, y: 37, parent: m.main, items: []menuItem{
		{patch: "M_ENDGAM", hotkey: 'e', choose: m.endGame},
		{patch: "M_MESSG", hotkey: 'm', choose: func() {
			s.Messages = !s.Messages
			g.stbar.showMsg = s.Messages
			if s.Messages {
				g.stbar.msg, g.stbar.msgTics = "Messages ON", messageTics
			}
		}},
		{label: "FULLSCREEN:", hotkey: 'f', choose: g.plat.ToggleFullscreen},
		{patch: "M_MSENS", hotkey: 'm', slider: &s.MouseSens, max: 9},
		{},
		{patch: "M_SVOL", hotkey: 's', choose: func() { m.setPage(m.sound) }},
	}, drawExtras: func(m *menuSystem) {
		p := m.options
		m.onOff(p.x+120, p.y+lineHeight*1, m.g.settings.Messages)
		m.onOff(p.x+2*m.g.v.textWidth("FULLSCREEN:")+6, p.y+lineHeight*2, m.g.plat.Fullscreen())
		m.slider(p.x, p.y+lineHeight*4, 10, m.g.settings.MouseSens)
	}}
	m.sound = &menuPage{title: "M_SVOL", titleX: 60, titleY: 38, x: 80, y: 64, parent: m.options, items: []menuItem{
		{patch: "M_SFXVOL", hotkey: 's', slider: &s.SfxVolume, max: 15, after: g.applyVolume},
		{},
		{patch: "M_MUSVOL", hotkey: 'm', slider: &s.MusicVolume, max: 15, after: g.applyVolume},
		{},
	}, drawExtras: func(m *menuSystem) {
		p := m.sound
		m.slider(p.x, p.y+lineHeight, 16, m.g.settings.SfxVolume)
		m.slider(p.x, p.y+lineHeight*3, 16, m.g.settings.MusicVolume)
	}}

	m.load = &menuPage{title: "M_LOADG", titleX: 72, titleY: 28, x: 80, y: 54, parent: m.main}
	m.save = &menuPage{title: "M_SAVEG", titleX: 72, titleY: 28, x: 80, y: 54, parent: m.main}
	for i := 0; i < saveSlots; i++ {
		slot := i
		m.load.items = append(m.load.items, menuItem{patch: "slot", slot: true, hotkey: rune('1' + i), choose: func() { m.loadSlot(slot) }})
		m.save.items = append(m.save.items, menuItem{patch: "slot", slot: true, hotkey: rune('1' + i), choose: func() { m.saveSlot(slot) }})
	}

	switch g.mode {
	case game.Commercial:
		m.helpPages = []string{"HELP"}
	case game.Retail:
		m.helpPages = []string{"HELP1", "CREDIT"}
	default:
		m.helpPages = []string{"HELP2", "HELP1"}
	}
	return m
}

func (m *menuSystem) open() {
	m.active = true
	m.setPage(m.main)
	m.g.snd.local("swtchn")
}

func (m *menuSystem) close() {
	m.active = false
	m.helpIndex = -1
}

func (m *menuSystem) setPage(p *menuPage) {
	if m.page != nil {
		m.page.last = m.item
	}
	m.page = p
	m.item = p.last
}

func (m *menuSystem) message(text string) {
	m.prompt, m.promptYN, m.promptYes = text, false, nil
}

func (m *menuSystem) ask(text string, yes func()) {
	m.prompt, m.promptYN, m.promptYes = text, true, yes
}

func (m *menuSystem) chooseNewGame() {
	if m.g.netGame() {
		m.message("You can't start a new game\nwhile in a network game.\n\npress a key.")
		return
	}
	if len(m.episodes) > 1 {
		m.skill.parent = m.episode
		m.setPage(m.episode)
		return
	}
	m.chosen = mapRef{1, 1}
	if len(m.episodes) == 1 {
		m.chosen = m.episodes[0].start
	}
	m.skill.parent = m.main
	m.setPage(m.skill)
}

func (m *menuSystem) chooseEpisode(i int) {
	start := m.episodes[i].start
	if m.g.mode == game.Shareware && start.ep > 1 {
		m.message("This is the shareware version.\nGet the full game to play\nthe other episodes.\n\npress a key.")
		return
	}
	m.chosen = start
	m.setPage(m.skill)
}

func (m *menuSystem) chooseSkill(skill int) {
	start := func() {
		m.close()
		m.g.newGame(m.chosen.ep, m.chosen.m, skill)
	}
	if skill == game.SkillNightmare {
		m.ask("Are you sure? This skill level\nisn't even remotely fair.\n\npress y or n.", start)
		return
	}
	start()
}

func (m *menuSystem) endGame() {
	if m.g.state != stateLevel {
		m.message("You are not playing a game.\n\npress a key.")
		return
	}
	m.ask("Are you sure you want to end\nthe game?\n\npress y or n.", func() {
		m.close()
		if m.g.netGame() {
			m.g.net.s.Close()
			m.g.net = nil
		}
		m.g.startTitle()
	})
}

func (m *menuSystem) readThis() {
	m.helpIndex = 0
}

func (m *menuSystem) quit() {
	m.ask("Are you sure you want to\nquit this great game?\n\npress y to quit.", func() {
		m.g.snd.local("posit1")
		m.g.quit = true
	})
}

// key reports whether the key was used.
func (m *menuSystem) key(e platform.Event) bool {
	k := e.Key
	if m.editSlot >= 0 {
		m.editKey(k, e.Char)
		return true
	}
	if m.prompt != "" {
		if m.promptYN {
			if k == 'y' {
				yes := m.promptYes
				m.prompt = ""
				if yes != nil {
					yes()
				}
			} else if k == 'n' || k == platform.KeyEscape {
				m.prompt = ""
			} else {
				return true
			}
		} else {
			m.prompt = ""
		}
		m.g.snd.local("swtchx")
		return true
	}
	if m.helpIndex >= 0 {
		m.helpIndex++
		if m.helpIndex >= len(m.helpPages) || k == platform.KeyEscape {
			m.helpIndex = -1
			if !m.active {
				return true
			}
		}
		m.g.snd.local("swtchx")
		return true
	}
	if !m.active {
		switch k {
		case platform.KeyEscape:
			m.open()
			return true
		case platform.KeyF1:
			m.helpIndex = 0
			m.g.snd.local("swtchn")
			return true
		case platform.KeyF2:
			m.openSave()
			return true
		case platform.KeyF3:
			m.openLoad()
			return true
		case platform.KeyF6:
			m.quickSave()
			return true
		case platform.KeyF9:
			m.quickLoad()
			return true
		}
		return false
	}

	p := m.page
	switch k {
	case platform.KeyEscape:
		m.close()
		m.g.snd.local("swtchx")
	case platform.KeyBackspace:
		if p.parent != nil {
			m.setPage(p.parent)
			m.g.snd.local("swtchn")
		}
	case platform.KeyDown:
		m.moveCursor(1)
	case platform.KeyUp:
		m.moveCursor(-1)
	case platform.KeyLeft, platform.KeyRight:
		it := &p.items[m.item]
		if it.slider != nil {
			d := 1
			if k == platform.KeyLeft {
				d = -1
			}
			*it.slider = min(max(*it.slider+d, 0), it.max)
			if it.after != nil {
				it.after()
			}
			m.g.snd.local("stnmov")
		}
	case platform.KeyEnter:
		it := &p.items[m.item]
		if it.choose != nil {
			m.g.snd.local("pistol")
			it.choose()
		}
	default:
		for i, it := range p.items {
			if it.hotkey != 0 && platform.Key(it.hotkey) == k {
				m.item = i
				m.g.snd.local("pstop")
				return true
			}
		}
	}
	return true
}

func (m *menuSystem) moveCursor(d int) {
	n := len(m.page.items)
	for {
		m.item = (m.item + d + n) % n
		if it := m.page.items[m.item]; it.patch != "" || it.label != "" {
			break
		}
	}
	m.g.snd.local("pstop")
}

func (m *menuSystem) tick() {
	m.skullTime++
}

func (m *menuSystem) onOff(x, y int, on bool) {
	if on {
		m.g.v.named(x, y, "M_MSGON")
	} else {
		m.g.v.named(x, y, "M_MSGOFF")
	}
}

func (m *menuSystem) slider(x, y, width, value int) {
	v := m.g.v
	v.named(x, y, "M_THERML")
	for i := 0; i < width; i++ {
		v.named(x+8+i*8, y, "M_THERMM")
	}
	v.named(x+8+width*8, y, "M_THERMR")
	v.named(x+8+value*8, y, "M_THERMO")
}

// menuPatchLabels maps Doom's pre-rendered M_* menu item patches to title-case
// text for loom-doom's native beveled menu font when FullView is active.
var menuPatchLabels = map[string]string{
	"M_NGAME":  "New Game",
	"M_OPTION": "Options",
	"M_LOADG":  "Load Game",
	"M_SAVEG":  "Save Game",
	"M_RDTHIS": "Read This!",
	"M_QUITG":  "Quit Game",
	"M_ENDGAM": "End Game",
	"M_MESSG":  "Messages",
	"M_MSENS":  "Mouse Sensitivity",
	"M_SVOL":   "Sound Volume",
	"M_SFXVOL": "Sfx Volume",
	"M_MUSVOL": "Music Volume",
	"M_JKILL":  "Young To Die",
	"M_ROUGH":  "Not Too Rough",
	"M_HURT":   "Hurt Me Plenty",
	"M_ULTRA":  "Ultra-Violence",
	"M_NMARE":  "Nightmare!",
}

func (m *menuSystem) itemNativeLabel(it menuItem) string {
	if it.slot {
		return ""
	}
	if it.patch != "" {
		return menuPatchLabels[it.patch]
	}
	return it.label
}

func (m *menuSystem) nativeOverlay() (x, y, item, skull int, labels []string) {
	p := m.page
	if p == nil {
		return 0, 0, -1, 0, nil
	}
	labels = make([]string, len(p.items))
	any := false
	for i, it := range p.items {
		lbl := m.itemNativeLabel(it)
		labels[i] = lbl
		if lbl != "" {
			any = true
		}
	}
	if !any {
		return 0, 0, -1, 0, nil
	}
	if m.skullTime&8 != 0 {
		skull = 1
	}
	return p.x, p.y, m.item, skull, labels
}

// MainMenuPayloadMax is the v1 SHM tail capacity, not a WAD dimension.
const MainMenuPayloadMax = 32 * 1024

// nativeMainMenu captures the logo and current skull from the loaded WAD.
// A missing/oversized replacement patch leaves goom's original sprite path active.
func (m *menuSystem) nativeMainMenu(skull string) (logo, cursor *image.RGBA) {
	if !m.g.opts.FullView || !m.g.opts.NativeMenu || m.page != m.main {
		return nil, nil
	}
	lp, sp := m.g.gfx.Patch(m.main.title), m.g.gfx.Patch(skull)
	if lp == nil || sp == nil || lp.Height <= 0 || sp.Height <= 0 ||
		8+4*(lp.Width*lp.Height+sp.Width*sp.Height) > MainMenuPayloadMax {
		return nil, nil
	}
	return m.menuPatchImage(m.main.title), m.menuPatchImage(skull)
}

func (m *menuSystem) menuPatchImage(name string) *image.RGBA {
	if im := m.menuImages[name]; im != nil {
		return im
	}
	patch := m.g.gfx.Patch(name)
	im := image.NewRGBA(image.Rect(0, 0, patch.Width, patch.Height))
	pal := &m.g.gfx.Palettes[0]
	for x, col := range patch.Columns {
		for _, post := range col {
			for i, index := range post.Pixels {
				y := post.Top + i
				if y < 0 || y >= patch.Height {
					continue
				}
				off := im.PixOffset(x, y)
				rgb := pal[index]
				copy(im.Pix[off:off+3], rgb[:])
				im.Pix[off+3] = 255
			}
		}
	}
	if m.menuImages == nil {
		m.menuImages = make(map[string]*image.RGBA)
	}
	m.menuImages[name] = im
	return im
}

func (m *menuSystem) draw() {
	m.logo, m.cursor = nil, nil
	v := m.g.v
	if m.helpIndex >= 0 {
		v.named(0, 0, m.helpPages[m.helpIndex])
		return
	}
	if m.active && m.prompt == "" {
		p := m.page
		skull := "M_SKULL1"
		if m.skullTime&8 != 0 {
			skull = "M_SKULL2"
		}
		m.logo, m.cursor = m.nativeMainMenu(skull)
		if p.title != "" && m.logo == nil {
			v.named(p.titleX, p.titleY, p.title)
		}
		if p.drawExtras != nil {
			p.drawExtras(m)
		}
		for i, it := range p.items {
			switch {
			case it.slot:
				m.drawSlot(p.x, p.y+i*lineHeight, i)
			case m.g.opts.FullView && m.itemNativeLabel(it) != "":
				// Drawn natively by loom-doom in beveled Big + Small-caps font.
			case it.patch != "":
				v.named(p.x, p.y+i*lineHeight, it.patch)
			case it.label != "":
				v.textLarge(p.x, p.y+i*lineHeight+1, it.label)
			}
		}
		if m.cursor == nil {
			v.named(p.x-32, p.y-5+m.item*lineHeight, skull)
		}
	}
	if m.prompt != "" {
		v.textCentered(m.prompt)
	}
}

func (m *menuSystem) visible() bool {
	return m.active || m.prompt != "" || m.helpIndex >= 0
}
