package doom

import (
	"encoding/json"
	"image"
	"unicode/utf8"
)

// MenuPayloadMax bounds the optional v1 SHM tail, independent of WAD sizes.
const MenuPayloadMax = 32 * 1024

// MenuOverlay carries semantic data, not terminal geometry. Intermission
// metadata is informational; that screen remains baked.
type MenuOverlay struct {
	Page              string            `json:"page,omitempty"`
	Titles            []string          `json:"titles,omitempty"`
	Items             []MenuOverlayItem `json:"items,omitempty"`
	Selected          int               `json:"selected"`
	Prompt            string            `json:"prompt,omitempty"`
	AutomapTitle      string            `json:"automap_title,omitempty"`
	IntermissionTitle string            `json:"intermission_title,omitempty"`
	FinaleStory       string            `json:"finale_story,omitempty"`
	Finale            string            `json:"finale,omitempty"`
}

type MenuOverlayItem struct {
	Label   string `json:"label"`
	Toggle  string `json:"toggle,omitempty"`
	Value   int    `json:"value,omitempty"`
	Max     int    `json:"max,omitempty"`
	Cursor  bool   `json:"cursor,omitempty"`
	Editing bool   `json:"editing,omitempty"`
}

// OverlayFrame is serialized before drawing so an oversized payload always
// falls back atomically, rather than suppressing UI the reader cannot receive.
type OverlayFrame struct {
	Metadata                                        []byte
	Logo, Cursor                                    *image.RGBA
	SlotTiles                                       [3]*image.RGBA
	ReplaceMenu, ReplaceAutomapTitle, ReplaceFinale bool
}

func (g *Game) captureMenuOverlay() *OverlayFrame {
	if !g.opts.FullView || !g.opts.NativeMenu {
		return nil
	}
	m := g.menu
	data := MenuOverlay{Selected: -1}
	var out OverlayFrame
	switch g.state {
	case stateLevel:
		if g.am != nil && g.am.active {
			data.AutomapTitle = g.levelTitle()
			out.ReplaceAutomapTitle = data.AutomapTitle != ""
		}
	case stateIntermission:
		if g.inter.stage != 2 {
			data.IntermissionTitle = g.inter.st.lastTitle
		} else if g.inter.st.hasNext {
			data.IntermissionTitle = g.inter.st.nextTitle
		}
	case stateFinale:
		data.Finale = g.fin.visibleText()
		if data.Finale != "" {
			data.FinaleStory = g.fin.text
			out.ReplaceFinale = true
		}
	}
	switch {
	case m.helpIndex >= 0:
		data.Page = "help"
	case m.prompt != "":
		data.Page, data.Prompt = "prompt", m.prompt
		out.ReplaceMenu = true
	case m.active:
		p := m.page
		switch p {
		case m.main:
			data.Page = "main"
		case m.episode:
			data.Page, data.Titles = "episode", []string{"Which Episode"}
		case m.skill:
			data.Page, data.Titles = "skill", []string{"New Game", "Choose Skill Level"}
		case m.options:
			data.Page, data.Titles = "options", []string{"OPTIONS"}
		case m.sound:
			data.Page, data.Titles = "sound", []string{"Sound Volume"}
		case m.load:
			data.Page, data.Titles = "load", []string{"Load game"}
		case m.save:
			data.Page, data.Titles = "save", []string{"Save game"}
		}
		if p == m.load || p == m.save {
			data.Selected = m.item
			for i := range p.items {
				text, editing, cursor := m.slotDescription(i)
				data.Items = append(data.Items, MenuOverlayItem{Label: text, Editing: editing, Cursor: cursor})
			}
			for i, name := range slotTileNames {
				tile, ok := m.overlayPatch(name)
				if !ok {
					return nil
				}
				out.SlotTiles[i] = tile
			}
			if out.SlotTiles[0].Rect.Dy() != out.SlotTiles[1].Rect.Dy() || out.SlotTiles[2].Rect.Dy() != out.SlotTiles[1].Rect.Dy() {
				return nil
			}
			var ok bool
			if out.Cursor, ok = m.overlayPatch(m.skullPatch()); !ok {
				return nil
			}
			out.ReplaceMenu = true
		} else {
			for i, it := range p.items {
				label := m.nativePageLabel(i, it)
				if label == "" {
					if it.patch != "" || it.label != "" {
						return nil
					} // unknown artwork: keep legacy page
					continue // slider placeholder row
				}
				if i == m.item {
					data.Selected = len(data.Items)
				}
				item := MenuOverlayItem{Label: label}
				if it.slider != nil {
					item.Value, item.Max = *it.slider, it.max
				}
				if p == m.options {
					switch it.label {
					case "FULLSCREEN:":
						item.Toggle = onOffLabel(g.plat.Fullscreen())
					}
					if it.patch == "M_MESSG" {
						item.Toggle = onOffLabel(g.settings.Messages)
					}
				}
				data.Items = append(data.Items, item)
			}
			skull := m.skullPatch()
			var ok bool
			if out.Cursor, ok = m.overlayPatch(skull); !ok {
				return nil
			}
			if p == m.main {
				if out.Logo, ok = m.overlayPatch(p.title); !ok {
					return nil
				}
			}
			out.ReplaceMenu = true
		}
	}
	if data.Page == "" && data.AutomapTitle == "" && data.Finale == "" && data.IntermissionTitle == "" {
		return nil
	}
	meta, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	out.Metadata = meta
	if out.WireSize() > MenuPayloadMax {
		return nil
	}
	return &out
}

// WirePatches preserves the original two entries; only load/save add tiles.
func (o *OverlayFrame) WirePatches() []*image.RGBA {
	p := []*image.RGBA{o.Logo, o.Cursor}
	if o.SlotTiles[0] != nil {
		p = append(p, o.SlotTiles[:]...)
	}
	return p
}

func (o *OverlayFrame) WireSize() int {
	size := 2 + len(o.Metadata)
	for _, p := range o.WirePatches() {
		size += 4
		if p != nil {
			size += len(p.Pix)
		}
	}
	return size
}

func onOffLabel(on bool) string {
	if on {
		return "ON"
	}
	return "OFF"
}

func (m *menuSystem) nativePageLabel(i int, it menuItem) string {
	if m.page == m.episode && i < len(m.episodes) {
		e := m.episodes[i]
		switch e.patch {
		case "M_EPI1":
			return "Knee-Deep in the Dead"
		case "M_EPI2":
			return "The Shores of Hell"
		case "M_EPI3":
			return "Inferno"
		case "M_EPI4":
			return "Thy Flesh Consumed"
		}
		return e.name
	}
	switch it.label {
	case "FULLSCREEN:":
		return "Fullscreen:"
	case "DETAIL:":
		return "Detail:"
	}
	if it.patch == "M_MESSG" {
		return "Messages:"
	}
	return m.itemNativeLabel(it)
}

func (m *menuSystem) skullPatch() string {
	if m.skullTime&8 != 0 {
		return "M_SKULL2"
	}
	return "M_SKULL1"
}

func (m *menuSystem) overlayPatch(name string) (*image.RGBA, bool) {
	p := m.g.gfx.Patch(name)
	if p == nil || p.Height <= 0 || p.Width*p.Height > MenuPayloadMax/4 {
		return nil, false
	}
	return m.menuPatchImage(name), true
}

func (f *finale) visibleText() string {
	if f == nil || f.stage != 0 {
		return ""
	}
	n := min(f.count/textSpeed, len(f.text))
	for n > 0 && n < len(f.text) && !utf8.RuneStart(f.text[n]) {
		n--
	}
	return f.text[:n]
}
