package ui

import (
	"fmt"
	"github.com/dyike/keel/gio/font"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/theme"
)

// The active session lives in app.tabs and app.active. Switching parks those
// exact tab trees, including their PTYs, focus, scroll position and zoom.
type tabSession struct {
	named  bool
	name   string
	tabs   []*workspace
	active int
}

func (a *app) currentSession() tabSession {
	name := a.sessionName
	if name == "" {
		name = filepath.Base(a.cwd)
		if name == "." || name == "/" || name == "" {
			name = "Local"
		}
	}
	return tabSession{a.named, name, a.tabs, a.active}
}
func (a *app) groups() []tabSession {
	return append([]tabSession{a.currentSession()}, a.inactive...)
}
func (a *app) allTabs() []*workspace {
	if len(a.inactive) == 0 {
		return a.tabs
	}
	out := slices.Clone(a.tabs)
	for _, g := range a.inactive {
		out = append(out, g.tabs...)
	}
	return out
}
func (a *app) park() tabSession {
	g := a.currentSession()
	for _, tab := range g.tabs {
		tab.root.each(func(p *pane) {
			if p.term != nil {
				p.term.setVisible(false)
				p.term.initialFocus = false
			}
		})
	}
	a.draggingTab = nil
	a.detachReady = false
	return g
}
func (a *app) resume(g tabSession) {
	a.named = g.named
	a.sessionName = g.name
	a.tabs = g.tabs
	a.activate(g.active)
}
func (a *app) switchSession(name string) {
	for i, g := range a.inactive {
		if g.name == name {
			a.inactive[i] = a.park()
			a.resume(g)
			return
		}
	}
}
func (a *app) hasSession(name string) bool {
	for _, b := range a.sessionWindows() {
		for _, g := range b.groups() {
			if strings.EqualFold(g.name, name) {
				return true
			}
		}
	}
	return false
}
func (a *app) createSession(name string) {
	named := strings.TrimSpace(name) != ""
	name = strings.TrimSpace(name)
	if name == "" {
		for i := 1; ; i++ {
			name = fmt.Sprintf("Session %d", i)
			if !a.hasSession(name) {
				break
			}
		}
	}
	if a.hasSession(name) {
		a.notice = "Session name already in use"
		return
	}
	dir := a.currentDir()
	a.inactive = append(a.inactive, a.park())
	a.named = named
	a.sessionName = name
	a.tabs = nil
	a.newTabAt(dir)
}
func (a *app) renameSession() {
	a.closeOverlay()
	a.renameOpen = true
	a.editFocus = true
	a.sessionEdit = "Rename session"
	a.renameText = a.currentSession().name
}
func (a *app) saveSessionName() {
	name := strings.TrimSpace(a.renameText)
	if name == "" {
		a.notice = "Enter a session name"
		return
	}
	if name == a.currentSession().name {
		a.closeOverlay()
		return
	}
	if a.hasSession(name) {
		a.notice = "Session name already in use"
		return
	}
	a.closeOverlay()
	a.named = true
	a.sessionName = name
}
func (a *app) requestCloseSession() {
	a.closeOverlay()
	current := a.currentSession()
	a.confirmTitle = fmt.Sprintf("Close %q and end every program in this session?", current.name)
	a.confirmAction = func() {
		if a.currentSession().name != current.name {
			return
		}
		dir := a.currentDir()
		for _, tab := range current.tabs {
			tab.root.close()
		}
		if len(a.inactive) > 0 {
			next := a.inactive[0]
			a.inactive = slices.Delete(a.inactive, 0, 1)
			a.resume(next)
		} else {
			a.named = false
			a.sessionName = "Local"
			a.tabs = nil
			a.newTabAt(dir)
		}
	}
}

func (a *app) sessionResults() []appCommand {
	if a.sessionOptions {
		return []appCommand{{ID: "pencil", Title: "Rename Session…", Run: a.renameSession}, {ID: "trash-2", Title: "Close Session…", Run: a.requestCloseSession}}
	}
	var rows []appCommand
	query := strings.TrimSpace(a.query)
	windows := a.sessionWindows()
	for i, b := range windows {
		for _, g := range b.groups() {
			if _, ok := fuzzyScore(query, g.name); query != "" && !ok {
				continue
			}
			id, hint := "", ""
			if a == b && g.name == a.currentSession().name {
				id = "check"
			}
			if len(windows) > 1 && a != b {
				hint = fmt.Sprintf("Window %d", i+1)
			}
			rows = append(rows, appCommand{ID: id, Title: g.name, Hint: hint, Run: func() {
				b.switchSession(g.name)
				if a != b {
					b.window.Raise()
				}
			}})
		}
	}
	if query != "" {
		for i, row := range rows {
			if strings.EqualFold(query, row.Title) {
				rows[0], rows[i] = rows[i], rows[0]
				break
			}
		}
	}
	if query == "" || !a.hasSession(query) {
		title := "New Session"
		if query != "" {
			title = fmt.Sprintf("New Session “%s”", query)
		}
		rows = append(rows, appCommand{ID: "plus", Title: title, Hint: a.commandHint("new-session"), Run: func() { a.createSession(query) }})
	}
	return rows
}

// Clicking the title opens a short menu. The keyboard shortcut always offers
// filtering, as does the title when the list would otherwise require scrolling.
func (a *app) openSessions() {
	if a.sessionPicker {
		a.closeOverlay()
		return
	}
	a.openPalette()
	a.sessionPicker = true
}
func (a *app) showSessionList() {
	a.openSessions()
	if a.sessionPicker {
		a.sessionCompact = len(a.sessionResults()) <= 9
	}
}
func (a *app) showSessionOptions() {
	if a.sessionPicker {
		a.closeOverlay()
	}
	if a.window != nil && os.Getenv("KEEL_HEADLESS") != "1" {
		name := a.currentSession().name
		if nativeMenu([]string{"Rename Session…", "Close Session…"}, func(index int) {
			if a.closed || a.currentSession().name != name {
				return
			}
			switch index {
			case 0:
				a.renameSession()
			case 1:
				a.requestCloseSession()
			}
		}) {
			return
		}
	}
	a.openPalette()
	a.sessionPicker, a.sessionCompact, a.sessionOptions = true, true, true
}
func (a *app) newFromPicker() {
	name := strings.TrimSpace(a.query)
	if a.sessionOptions {
		name = ""
	}
	if name != "" && a.hasSession(name) {
		a.paletteIndex = 0
		a.runPaletteSelection()
		return
	}
	a.closeOverlay()
	a.createSession(name)
}
func (a *app) sessionPopover(cx *el.Context, w, h float32) {
	c := a.colors()
	surface, line := rgb(0xfdfdfd), rgb(0xdedee2)
	if a.appearanceDark {
		surface, line = c.panel, c.hover
	}
	rows := a.sessionResults()
	// Keep search stable while filtering. Compact menus fit their longest row.
	width := float32(252)
	if a.sessionCompact {
		width = 150
		for _, row := range rows {
			text, _ := cx.MeasureText(row.Title, 13, font.Normal)
			hint := float32(0)
			if row.Hint != "" {
				hint, _ = cx.MeasureText(row.Hint, 12, font.Normal)
				hint += 12
			}
			width = max(width, min(288, text+hint+60))
		}
	}
	menu := el.Div().W(el.Dp(min(width, w-16))).P(4).Bg(surface).Border(1, line).Rounded(10).Shadow(theme.ElevationMd).TextColor(c.text)
	if !a.sessionCompact {
		if a.paletteFocus {
			cx.Focus("session-query")
			a.paletteFocus = false
		}
		if a.lastQuery != a.query {
			a.paletteIndex = 0
			a.lastQuery = a.query
			cx.ScrollTo("session-list", 0)
		}
		menu.Child(el.Div().P(4).Child(el.Input().ID("session-query").Name("Session search").Bind(&a.query).Placeholder("Find a session…").OnSubmit(func(string) { a.runPaletteSelection() }).WFull()))
	}
	a.paletteIndex = max(0, min(a.paletteIndex, len(rows)-1))
	n := len(rows)
	if n > 0 && rows[n-1].ID == "plus" {
		n--
	}
	const rowHeight = 27
	height := min(float32(n*rowHeight), min(300, max(60, h-156)))
	list := el.Div().ID("session-list").H(el.Dp(height))
	if height < float32(n*rowHeight) {
		list.ScrollY().Pr(11)
	}
	if n > 0 {
		menu.Child(list)
	}
	for i, row := range rows {
		button := el.Div().Row().H(el.Dp(rowHeight)).NoShrink().Px(9).Items(el.Center).Gap(9).Rounded(6).Role("button").Name(row.Title).OnClick(func() { a.closeOverlay(); row.Run() }).Hover(func(s *el.Style) { s.Bg(c.hover) })
		if i == a.paletteIndex && (!a.sessionCompact || i != 0) {
			button.Bg(c.hover)
		}
		if row.ID == "" {
			button.Child(el.Div().W(el.Dp(15)))
		} else {
			button.Child(iconElement(row.ID, 15))
		}
		label := el.Text(row.Title).TextSize(13).TextColor(c.text).MaxLines(1)
		if row.ID == "trash-2" {
			label.TextColor(red)
		}
		button.Child(el.Div().Grow().W(el.Dp(0)).Child(label))
		if row.ID == "plus" {
			button.Child(a.shortcutHint(row.Hint))
			if n > 0 {
				menu.Child(el.Div().Px(6).Py(4).Child(el.Div().H(el.Dp(1)).Bg(line)))
			}
			menu.Child(button)
		} else {
			if row.Hint != "" {
				button.Child(el.Text(row.Hint).TextSize(11).TextColor(c.muted))
			}
			if row.ID == "check" {
				button.OnContextMenu(a.contextClick(a.showSessionOptions))
			}
			list.Child(button)
		}
	}
	if a.paletteReveal != a.paletteIndex && a.paletteIndex < n {
		cx.ScrollIntoView("session-list", float32(a.paletteIndex)*rowHeight, float32(a.paletteIndex+1)*rowHeight)
		a.paletteReveal = a.paletteIndex
	}
	cx.Overlay("session-picker", el.Anchored("host-chip", menu).Placement(el.Bottom, el.Start).Modal().TrapFocus().Scrim(false).OnDismiss(a.closeOverlay))
}
