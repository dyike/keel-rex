package ui

import (
	"fmt"
	"github.com/dyike/keel-rex/internal/agents"
	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/io/system"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/window"
	"strings"
)

func (a *app) glass() bool {
	return a.window != nil && desktopChrome.trafficLights && window.GlassSupported() && a.prefs.Opacity > 0 && a.prefs.Opacity < 255
}

const (
	settingsWidth       = 584
	settingsHeight      = 524
	settingsTitleHeight = 40
)

func (a *app) openSettings() {
	d := a.desktop
	if d == nil {
		return
	}
	if d.settings != nil {
		d.settings.Raise()
		return
	}
	values := map[string]*string{}
	for _, cmd := range a.commands() {
		v := cmd.Shortcut
		values[cmd.ID] = &v
	}
	message := "Use mod for Command, e.g. mod+shift+y. Press Return to save."
	section := "Appearance"
	info := "Codex requires approval in /hooks. Restart agents after setup."
	states := map[string]string{}
	refresh := func() {
		for _, name := range agents.Names {
			state, e := agents.Configure(name, "status")
			if e != nil {
				state = "Conflict"
			}
			states[name] = state
		}
	}
	first := true
	view := el.Root(el.ViewFunc(func(cx *el.Context) el.Element {
		a := d.active
		if first {
			if desktopChrome.trafficLights {
				fixSettingsSize(settingsWidth, settingsHeight)
			}
			nativeAppearance(a.prefs.Appearance)
			first = false
		}
		c := a.colors()
		surface, canvas, stroke, accent := rgb(0xffffff), rgb(0xf5f5f7), rgb(0xe3e4e8), rgb(0x2469de)
		if a.appearanceDark {
			surface, canvas, stroke, accent = rgb(0x2d2f34), rgb(0x202125), rgb(0x41444a), rgb(0x397ee8)
		}
		root := el.Div().WFull().HFull().Bg(canvas).TextColor(c.text)
		navHeight := float32(56)
		if desktopChrome.trafficLights {
			// Keep the native buttons above the full-width drag region. The title
			// stays centered independently of the space occupied by the buttons.
			root.Child(el.Div().WFull().H(el.Dp(settingsTitleHeight)).NoShrink().Bg(surface).Center().Decorate(func(gtx core.C, draw func()) {
				defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
				system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
				draw()
			}).Child(el.Text("Rex Settings").Bold().TextSize(13).TextColor(c.text)))
			navHeight = 48
		}
		nav := el.Div().Row().H(el.Dp(navHeight)).Items(el.Center).Justify(el.Center).Gap(5).Bg(surface)
		for _, tab := range []struct{ name, icon string }{{"Appearance", "layout-grid"}, {"Terminal", "square-terminal"}, {"Shortcuts", "keyboard"}, {"Integrations", "activity"}} {
			b := el.Div().Role("button").Name(tab.name).Row().Items(el.Center).Gap(6).Px(9).H(el.Dp(34)).Rounded(9).OnClick(func() {
				section = tab.name
				if section == "Integrations" {
					refresh()
				}
			}).Hover(func(s *el.Style) { s.Bg(c.hover) })
			label := el.Text(tab.name).TextSize(13).TextColor(c.muted)
			if section == tab.name {
				b.Bg(c.hover)
				label.Bold().TextColor(c.text)
			}
			nav.Child(b.Child(iconElement(tab.icon, 16), label))
		}
		body := el.Div().Grow().H(el.Dp(0)).Px(30).Py(22).Gap(14)
		root.Child(nav, el.Div().H(el.Dp(1)).Bg(stroke), body)
		heading := func(s string) el.Element { return el.Text(s).Bold().TextSize(19).TextColor(c.text) }
		button := func(label string, selected bool, run func()) *el.DivEl {
			b := el.Div().Role("button").Name(label).H(el.Dp(28)).Px(13).Center().Rounded(7).Bg(c.hover).OnClick(run)
			ink := c.text
			if selected {
				b.Bg(accent)
				ink = rgb(0xffffff)
			}
			return b.Child(el.Text(label).TextColor(ink).TextSize(12.5))
		}
		group := func() *el.DivEl { return el.Div().Bg(surface).Border(1, stroke).Rounded(13).Px(15).Py(4) }
		row := func(title string) *el.DivEl {
			return el.Div().Row().Items(el.Center).H(el.Dp(49)).Gap(5).Child(el.Div().Grow().Child(el.Text(title).TextSize(13).TextColor(c.text)))
		}
		line := func() *el.DivEl { return el.Div().H(el.Dp(1)).Bg(stroke) }
		body.Child(heading(section))
		switch section {
		case "Appearance":
			cards := el.Div().Row().Gap(14)
			for _, style := range []string{"System", "Light", "Dark"} {
				choice := strings.ToLower(style)
				selected := a.prefs.Appearance == choice
				edge := stroke
				if selected {
					edge = accent
				}
				card := el.Div().Grow().W(el.Dp(0)).Gap(8).Items(el.Center).Role("button").Name(style).OnClick(func() { a.setAppearance(choice) })
				miniature := el.Div().WFull().H(el.Dp(94)).Rounded(12).Border(2, edge).P(10).Bg(c.top)
				if style == "Dark" {
					miniature.Bg(rgb(0x424b63))
				} else if style == "Light" {
					miniature.Bg(rgb(0xd5e5ff))
				}
				win := el.Div().Row().Grow().Rounded(7).Gap(2)
				for i := range 2 {
					bg, fg := rgb(0xfdfdff), rgb(0xa8b3ca)
					if style == "Dark" || style == "System" && i == 1 {
						bg, fg = rgb(0x242733), rgb(0x7585a6)
					}
					pane := el.Div().Grow().W(el.Dp(0)).Bg(bg).Rounded(6).P(7).Gap(6)
					dots := el.Div().Row().Gap(3).H(el.Dp(5))
					if i == 0 {
						for _, v := range []int{0xf97972, 0xf8bb49, 0x49c375} {
							dots.Child(el.Div().Size(el.Dp(5)).Rounded(3).Bg(rgb(uint32(v))))
						}
					}
					pane.Child(dots)
					for j, width := range []float32{24, 39, 30, 18} {
						ink := fg
						if j == 0 {
							ink = rgb(0x4cae8c)
						}
						pane.Child(el.Div().W(el.Dp(width)).H(el.Dp(3)).Bg(ink).Rounded(2))
					}
					win.Child(pane)
				}
				label := el.Text(style).TextSize(12.5).TextColor(c.text)
				if selected {
					label.Bold()
				}
				cards.Child(card.Child(miniature.Child(win), label))
			}
			body.Child(cards)
			themes := row("Color theme")
			for _, v := range []string{"Default", "Ocean", "Forest"} {
				b := button(v, a.prefs.Scheme == v || a.prefs.Scheme == "" && v == "Default", func() { a.prefs.Scheme = v; a.savePreferences() })
				themes.Child(b)
			}
			g := group().Child(themes)
			if desktopChrome.trafficLights {
				opacity := row("Glass")
				for _, opt := range []struct {
					name  string
					alpha uint8
				}{{"Clear", 112}, {"Soft", 174}, {"Frosted", 220}, {"Solid", 255}} {
					opacity.Child(button(opt.name, a.prefs.Opacity == opt.alpha, func() { a.prefs.Opacity = opt.alpha; a.savePreferences() }))
				}
				g.Child(line(), opacity)
			}
			layout := row("Navigation").Child(button("Tabs", !a.prefs.Sidebar, func() { a.prefs.Sidebar = false; a.savePreferences() }), button("Sidebar", a.prefs.Sidebar, func() { a.prefs.Sidebar = true; a.savePreferences() }))
			body.Child(g.Child(line(), layout), el.Text("Switch between tabs and the session sidebar with "+a.commandHint("sidebar")+".").TextColor(c.muted).TextSize(12))
		case "Terminal":
			preview := el.Div().H(el.Dp(106)).Rounded(12).Bg(c.panel).Border(1, stroke).P(17).Child(el.Widget(core.Func(func(gtx core.C) core.D {
				p := painter{gtx, gtx.Metric.PxPerDp}
				size := a.prefs.FontSize
				face := terminalFontFace
				if a.prefs.Font != "" {
					face = font.Typeface(a.prefs.Font+", ") + terminalFontFace
				}
				p.faceLabel("❯  echo Hello", 0, size, size, green, face, false)
				p.faceLabel("Hello  0123456789", 0, size*2.2, size, c.text, face, false)
				return core.D{Size: gtx.Constraints.Max}
			})).Grow())
			body.Child(preview)
			g := group()
			if desktopChrome.trafficLights {
				family := row("Font")
				for _, v := range []string{"Menlo", "Monaco", "Courier"} {
					family.Child(button(v, a.prefs.Font == v || v == "Menlo" && a.prefs.Font == "", func() { a.prefs.Font = v; a.savePreferences() }))
				}
				g.Child(family, line())
			}
			g.Child(row("Text size").Child(button("−", false, func() { a.setFontSize(a.prefs.FontSize - 1) }), el.Text(fmt.Sprintf("  %g pt  ", a.prefs.FontSize)).TextSize(13), button("+", false, func() { a.setFontSize(a.prefs.FontSize + 1) })))
			if nativeAvailable {
				g.Child(line(), row("Quick Terminal").Child(button("Global ⌃⌥Space", a.prefs.Hotkey, func() { a.prefs.Hotkey = !a.prefs.Hotkey; a.savePreferences(); setHotkey(a.prefs.Hotkey) })))
			}
			body.Child(g)
			if nativeAvailable {
				body.Child(el.Text("Enable the global shortcut to show or hide Quick Terminal from any app.").TextSize(12).TextColor(c.muted))
			}
		case "Integrations":
			g := group()
			for i, name := range agents.Names {
				if i > 0 {
					g.Child(line())
				}
				title := []string{"Codex", "Claude Code", "OpenCode", "Pi"}[i]
				detail := "Shared skill"
				if i < 2 {
					detail = "Skill + status hooks"
				}
				state := states[name]
				label, action := "Set up", "setup"
				if state == "On" {
					label, action = "Remove", "remove"
				} else if state == "Repair" {
					label = "Repair"
				}
				r := row(title).Child(el.Text(detail).TextSize(11.5).TextColor(c.muted), el.Div().W(el.Dp(8)), button(label, action == "setup", func() {
					_, err := agents.Configure(name, action)
					if err != nil {
						info = err.Error()
					} else if action == "remove" {
						info = title + " integration removed."
					} else {
						info = "Restart " + title + " to load changes."
						if name == "codex" {
							info += " Approve Rex in /hooks."
						}
					}
					refresh()
				}))
				g.Child(r)
			}
			body.Child(g, group().Child(row("Agent activity").Child(button("Auto-name", !a.prefs.DisableTaskNames, func() {
				a.prefs.DisableTaskNames = !a.prefs.DisableTaskNames
				a.savePreferences()
				if a.prefs.DisableTaskNames {
					info = "New prompts will not name sessions."
				} else {
					info = "Use the first 28 characters of a prompt for unnamed sessions."
				}
			}), button("Notifications", a.prefs.Notifications, func() {
				if a.prefs.Notifications {
					a.prefs.Notifications = false
					a.savePreferences()
				} else {
					a.enableNotifications()
				}
			}), button("Sound", a.prefs.AgentSound, func() { a.prefs.AgentSound = !a.prefs.AgentSound; a.savePreferences() }))), el.Text(info).TextSize(11.5).TextColor(c.muted).MaxLines(2))
		case "Shortcuts":
			body.Child(el.Text(message).TextSize(12).TextColor(c.muted))
			list := el.Div().ID("key-list").Grow().H(el.Dp(0)).ScrollY().Gap(5).Pr(12)
			for _, cmd := range a.commands() {
				if cmd.Shortcut == "" {
					continue
				}
				v := values[cmd.ID]
				list.Child(el.Div().Row().Items(el.Center).NoShrink().Gap(10).Child(el.Div().Grow().Child(el.Text(cmd.Title).TextSize(13)), el.Input().ID("binding-"+cmd.ID).Name(cmd.Title).Bind(v).W(el.Dp(184)).OnSubmit(func(s string) {
					if err := a.bindShortcut(cmd.ID, s); err != nil {
						message = err.Error()
						return
					}
					a.savePreferences()
					message = "Saved " + cmd.Title
					installApplicationMenu(d.windows[0])
				})))
			}
			body.Child(list, button("Reset shortcuts", false, func() {
				a.prefs.Keys = nil
				a.savePreferences()
				for _, cmd := range a.commands() {
					*values[cmd.ID] = cmd.Shortcut
				}
				message = "Restored default shortcuts"
				installApplicationMenu(d.windows[0])
			}))
		}
		return root
	}))
	opts := window.Options{Title: "Rex Settings", Width: settingsWidth, Height: settingsHeight, MinWidth: 540, MinHeight: 480, Content: view, OnClose: func() { d.settings = nil }}
	if desktopChrome.trafficLights {
		opts.Frameless = true
		opts.NativeTrafficLights = true
		opts.TrafficLightLayout = &window.TrafficLightLayout{Height: settingsTitleHeight, Left: 15, Spacing: 23}
		opts.MinWidth, opts.MinHeight = settingsWidth, settingsHeight
	}
	d.settings = window.Open(opts)
	d.settings.Raise()
}

func (a *app) bindShortcut(id, s string) error {
	s = strings.ToLower(strings.TrimSpace(s))
	name, mods, err := core.ParseShortcut(desktopChrome.shortcut(s))
	if err != nil || mods == 0 {
		return fmt.Errorf("Enter a valid shortcut with a modifier")
	}
	conflicts := func(spec string) bool { n, m, e := core.ParseShortcut(spec); return e == nil && name == n && mods == m }
	for _, cmd := range a.commands() {
		if cmd.ID != id && conflicts(cmd.Shortcut) {
			return fmt.Errorf("Already used by %s", cmd.Title)
		}
	}
	for _, spec := range []string{"mod+p", "mod+shift+p", "mod+q", "mod+c", "mod+v", "mod+a", "mod+enter", "ctrl+tab", "ctrl+shift+tab", "mod+shift+o", "mod+1", "mod+2", "mod+3", "mod+4", "mod+5", "mod+6", "mod+7", "mod+8", "mod+9"} {
		if conflicts(desktopChrome.shortcut(spec)) {
			return fmt.Errorf("Reserved shortcut")
		}
	}
	if a.prefs.Keys == nil {
		a.prefs.Keys = map[string]string{}
	}
	a.prefs.Keys[id] = s
	return nil
}
