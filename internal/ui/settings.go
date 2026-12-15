package ui

import (
	"encoding/json"
	"github.com/dyike/keel-rex/internal/backend"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/theme"
	"image/color"
	"strings"
)

type preferences struct {
	DisableTaskNames bool              `json:"disableTaskNames,omitempty"`
	AgentSound       bool              `json:"agentSound"`
	Sidebar          bool              `json:"sidebar"`
	Opacity          uint8             `json:"opacity"`
	Font             string            `json:"font,omitempty"`
	Scheme           string            `json:"scheme,omitempty"`
	Keys             map[string]string `json:"shortcuts,omitempty"`
	Hotkey           bool              `json:"quickTerminalHotkey"`
	WindowWidth      int               `json:"windowWidth,omitempty"`
	WindowHeight     int               `json:"windowHeight,omitempty"`
	Notifications    bool              `json:"notifications"`
	Appearance       string            `json:"appearance"`
	FontSize         float32           `json:"fontSize"`
}
type paletteColors struct{ text, muted, panel, border, hover, active, track, top, bottom color.NRGBA }

func defaultPreferences() preferences {
	return preferences{Opacity: 174, FontSize: 12.5, Appearance: "light", WindowWidth: 1057, WindowHeight: 639}
}
func (a *app) colors() paletteColors {
	c := a.baseColors()
	switch a.prefs.Scheme {
	case "Ocean":
		if a.appearanceDark {
			c.text, c.panel, c.track, c.top, c.bottom = rgb(0xdbeafe), rgb(0x162434), rgb(0x274769), rgb(0x243f5b), rgb(0x123448)
		} else {
			c.text, c.panel, c.track, c.top, c.bottom = rgb(0x192f42), rgb(0xf1f7ff), rgb(0xcfe5f8), rgb(0xd8edff), rgb(0xb4dedf)
		}
	case "Forest":
		if a.appearanceDark {
			c.text, c.panel, c.track, c.top, c.bottom = rgb(0xd6ede1), rgb(0x192c28), rgb(0x304d42), rgb(0x274b40), rgb(0x2a3524)
		} else {
			c.text, c.panel, c.track, c.top, c.bottom = rgb(0x193831), rgb(0xf2f8f3), rgb(0xcce6d9), rgb(0xbfe5d6), rgb(0xe3e3bc)
		}
	}
	return c
}
func (a *app) baseColors() paletteColors {
	if a.prefs.Appearance == "dark" || a.prefs.Appearance == "system" && a.appearanceDark {
		return paletteColors{rgb(0xe0e4e8), rgb(0x929b9c), rgb(0x24272a), rgb(0x414247), rgb(0x373c42), rgb(0x44434b), rgb(0x36303d), rgb(0x382d43), rgb(0x332d27)}
	}
	return paletteColors{ink, gray, rgb(0xf4f4f1), rgb(0xffffff), rgb(0xe8ebed), rgb(0xfdfcfd), rgb(0xe8dce9), rgb(0xefdaf1), rgb(0xe8dab0)}
}
func (a *app) loadPreferences() {
	a.prefs = defaultPreferences()
	if a.dataDir == "" {
		return
	}
	if b, e := backend.NewSettingsStore(a.dataDir).Load(); e == nil {
		json.Unmarshal(b, &a.prefs)
	}
	if a.prefs.WindowWidth <= 0 || a.prefs.WindowWidth > 16384 {
		a.prefs.WindowWidth = 1057
	}
	if a.prefs.WindowHeight <= 0 || a.prefs.WindowHeight > 16384 {
		a.prefs.WindowHeight = 639
	}
	a.prefs.FontSize = max(8, min(32, a.prefs.FontSize))
	switch a.prefs.Opacity {
	case 112, 174, 220, 255:
	case 153:
		a.prefs.Opacity = 112
	default:
		a.prefs.Opacity = 174
	}
	bindings := a.prefs.Keys
	a.prefs.Keys = nil
	for id, v := range bindings {
		if strings.HasPrefix(id, "lua:") {
			if a.prefs.Keys == nil {
				a.prefs.Keys = map[string]string{}
			}
			a.prefs.Keys[id] = v
		}
	}
	for _, cmd := range a.commands() {
		if spec := bindings[cmd.ID]; spec != "" && cmd.Shortcut != "" {
			_ = a.bindShortcut(cmd.ID, spec)
		}
	}
	if a.prefs.Appearance != "dark" && a.prefs.Appearance != "system" {
		a.prefs.Appearance = "light"
	}
}

// refreshAppearance follows the system's appearance, and reports whether it
// changed.
func (a *app) refreshAppearance() bool {
	dark := a.prefs.Appearance == "dark" || a.prefs.Appearance == "system" && systemDark()
	if dark != a.appearanceDark {
		a.applyAppearance()
		return true
	}
	return false
}
func (a *app) applyAppearance() {
	nativeAppearance(a.prefs.Appearance)
	a.appearanceDark = a.prefs.Appearance == "dark" || a.prefs.Appearance == "system" && systemDark()
	if a.prefs.Appearance == "dark" || a.prefs.Appearance == "system" && systemDark() {
		theme.Apply(theme.Dark())
	} else {
		theme.Apply(theme.Light())
	}
}
func (a *app) setAppearance(value string) {
	a.prefs.Appearance = value
	a.applyAppearance()
	a.savePreferences()
}
func (a *app) setFontSize(size float32) {
	a.prefs.FontSize = max(8, min(32, size))
	a.savePreferences()
}
func (a *app) savePreferences() {
	if a.desktop != nil && len(a.desktop.windows) > 0 {
		for _, b := range a.desktop.windows {
			w, h := b.prefs.WindowWidth, b.prefs.WindowHeight
			b.prefs = a.prefs
			b.rememberWindowSize(w, h)
			b.appearanceDark = a.appearanceDark
		}
		a = a.desktop.windows[0]
		go core.Update(func() {})
	}
	if a.dataDir != "" {
		b, _ := json.MarshalIndent(a.prefs, "", "  ")
		if e := backend.NewSettingsStore(a.dataDir).Save(b); e != nil {
			a.notice = e.Error()
		}
	}
}

func (a *app) rememberWindowSize(width, height int) {
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 {
		return
	}
	if a.prefs.WindowWidth == width && a.prefs.WindowHeight == height {
		return
	}
	a.prefs.WindowWidth = width
	a.prefs.WindowHeight = height
}
