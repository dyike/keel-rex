package ui

import (
	"fmt"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"image"
	"os"
	"strings"
	"time"
)

func (a *app) shortcutHint(hint string) el.Element {
	if !desktopChrome.trafficLights && hint == "↩" {
		hint = "Enter"
	}
	c := a.colors()
	// Paint symbols and letters on one baseline. All key symbols use the
	// same optical bounds and stroke weight, including font fallback glyphs.
	return el.Widget(core.Func(func(gtx core.C) core.D {
		p := painter{gtx, gtx.Metric.PxPerDp}
		const size, baseline, height, gap = float32(12), float32(13), float32(17), float32(1.5)
		var x float32
		var text strings.Builder
		lastWasSymbol := false
		flush := func() {
			if text.Len() > 0 {
				x += p.label(text.String(), x, baseline, size, c.muted, false, true)
				text.Reset()
			}
		}
		for _, key := range hint {
			glyph := shortcutGlyph(key)
			lastWasSymbol = glyph != ""
			if glyph == "" {
				text.WriteRune(key)
				continue
			}
			flush()
			p.shortcutSymbol(glyph, x, 2, size, c.muted)
			x += size + gap
		}
		flush()
		if lastWasSymbol {
			x -= gap
		}
		return core.D{Size: image.Pt(gtx.Dp(unit.Dp(x)), gtx.Dp(unit.Dp(height)))}
	})).NoShrink().Name(hint)
}

func shortcutGlyph(key rune) string {
	switch key {
	case '⇧':
		return "shift"
	case '⌘':
		return "command"
	case '⌃':
		return "control"
	case '⌥':
		return "option"
	case '↩':
		return "return"
	case '←':
		return "arrow-left"
	case '→':
		return "arrow-right"
	case '↑':
		return "arrow-up"
	case '↓':
		return "arrow-down"
	}
	return ""
}

func (a *app) menuButton(name, hint string, run func()) el.Element {
	c := a.colors()
	glyph := actionGlyph(name)
	if glyph == "expand" && len(a.tabs) > 0 && a.tabs[a.active].zoom {
		glyph = "restore"
	}
	return el.Div().Row().H(el.Dp(32)).NoShrink().Px(10).Items(el.Center).Gap(9).Rounded(5).Role("button").Name(name).OnClick(run).Hover(func(s *el.Style) { s.Bg(c.hover) }).Child(iconElement(glyph, 15), el.Text(name).TextSize(12).Bold().TextColor(c.text).MaxLines(1).Grow().W(el.Dp(0)), a.shortcutHint(hint))
}
func (a *app) overlays(cx *el.Context, w, h float32) {
	c := a.colors()
	contextWidth := float32(240)
	if !desktopChrome.trafficLights {
		contextWidth = 320
	}
	panel := func(width float32) *el.DivEl {
		return el.Div().W(el.Dp(min(width, max(float32(100), w-32)))).Bg(c.panel).TextColor(c.text).Border(1, c.border).Rounded(12).P(14).Gap(8)
	}
	modal := func(id string, content el.Element) { cx.Overlay(id, el.Modal(content).OnDismiss(a.closeOverlay)) }
	if a.sessionPicker {
		a.sessionPopover(cx, w, h)
	} else if a.palette {
		if a.paletteFocus {
			cx.Focus("command-query")
			a.paletteFocus = false
		}
		if a.lastQuery != a.query {
			a.paletteIndex = 0
			a.lastQuery = a.query
			cx.ScrollTo("command-results", 0)
		}
		rows := a.paletteResults()
		a.paletteIndex = max(0, min(a.paletteIndex, len(rows)-1))
		listHeight := min(float32(320), max(float32(64), h-200))
		// Keep the 10dp scrollbar track and 2dp clearance outside the buttons.
		if a.activityOpen {
			listHeight = min(listHeight, max(64, float32(len(rows))*34))
		}
		list := el.Div().ID("command-results").H(el.Dp(listHeight)).ScrollY().Pr(12).Gap(2)
		for i, row := range rows {
			i, row := i, row
			run := func() { a.closeOverlay(); row.Run() }
			var button *el.DivEl
			if a.activityOpen {
				button = a.activityButton(row, run)
			} else {
				button = a.menuButton(row.Title, row.Hint, run).(*el.DivEl)
			}
			if i == a.paletteIndex {
				button.Bg(c.hover)
			}
			list.Child(button)
		}
		if len(rows) == 0 {
			empty := "No matching commands or panes"
			if a.activityOpen {
				empty = "No matching tasks · Set up agents in Settings → Integrations"
			}
			list.Child(el.Text(empty).TextSize(12).TextColor(c.muted))
		}
		if a.paletteReveal != a.paletteIndex {
			cx.ScrollIntoView("command-results", float32(a.paletteIndex)*34, float32(a.paletteIndex+1)*34)
			a.paletteReveal = a.paletteIndex
		}
		name, prompt, help := "Command search", "Search commands or panes…", "↑↓ select · Enter run · Esc close"
		if a.activityOpen {
			name, prompt, help = "Agent activity", "Filter tasks by session, agent or status…", "↑↓ select · Enter focus pane · Esc close"
		}
		footer := a.shortcutHint(help)
		content := panel(540)
		if a.activityOpen {
			count := fmt.Sprintf("%d tasks", len(rows))
			if len(rows) == 1 {
				count = "1 task"
			}
			content.Child(el.Div().Row().Items(el.Center).Gap(8).Child(iconElement("activity", 17), el.Text("Activity").TextSize(15).TextColor(c.text).Bold(), el.Div().Grow(), el.Text(count).TextSize(12).TextColor(c.muted)))
		}
		content.Child(el.Div().Row().Items(el.Center).Gap(9).Child(iconElement("search", 17), el.Input().ID("command-query").Bind(&a.query).Name(name).Placeholder(prompt).OnSubmit(func(string) { a.runPaletteSelection() }).Grow().W(el.Dp(0))), list, footer)
		modal("command-palette", content)
	}
	if a.directoryOpen {
		if a.editFocus {
			cx.Focus("working-directory")
			a.editFocus = false
		}
		open := func() {
			dir, e := a.validateDirectory(a.path)
			if e != nil {
				a.notice = e.Error()
				return
			}
			a.closeOverlay()
			a.cwd = dir
			a.newTabAt(dir)
		}
		content := panel(460).Child(el.Div().Row().Items(el.Center).Gap(9).Child(iconElement("folder-open", 18), el.Text("Open directory").Bold().TextSize(17)), el.Input().ID("working-directory").Bind(&a.path).SelectOnFocus(true).Name("Working directory").OnSubmit(func(string) { open() }), a.menuButton("Open in new tab", "↩", open))
		if a.notice != "" {
			content.Child(el.Text(a.notice).TextSize(11).TextColor(red).MaxLines(2))
		}
		modal("open-directory", content)
	}
	if a.renameOpen && a.sessionEdit != "" {
		if a.editFocus {
			cx.Focus("session-name")
			a.editFocus = false
		}
		content := panel(400).Child(el.Text(a.sessionEdit).Bold().TextSize(17), el.Input().ID("session-name").Name("Session name").Bind(&a.renameText).SelectOnFocus(true).Placeholder("Session name").OnSubmit(func(string) { a.saveSessionName() }), a.menuButton("Save session", "↩", a.saveSessionName))
		if a.notice != "" {
			content.Child(el.Text(a.notice).TextSize(12).TextColor(red))
		}
		modal("edit-session", content)
	} else if a.renameOpen {
		if a.editFocus {
			cx.Focus("rename-tab")
			a.editFocus = false
		}
		modal("rename-tab", panel(400).Child(el.Text("Rename tab").Bold().TextSize(17), el.Input().ID("rename-tab").Bind(&a.renameText).SelectOnFocus(true).Name("Tab name").Placeholder("Leave empty to follow the active program").OnSubmit(func(string) { a.commitRename() }), a.menuButton("Save name", "↩", a.commitRename)))
	}
	if a.confirmAction != nil {
		modal("confirm-action", panel(430).Child(el.Text(a.confirmTitle).TextSize(15).Bold(), el.Text("Closing a pane ends its session. Closing the window keeps sessions running.").TextSize(12).TextColor(c.muted), a.menuButton("Cancel", "Esc", a.closeOverlay), a.menuButton("End session", "", func() { run := a.confirmAction; a.closeOverlay(); run() })))
	}
	if a.menuTab != nil {
		tab := a.menuTab
		menu := panel(contextWidth).P(6).Child(a.menuButton("Rename tab", a.commandHint("rename"), func() {
			a.closeOverlay()
			for i, t := range a.tabs {
				if t == tab {
					a.activate(i)
				}
			}
			a.startRename()
		}), a.menuButton("Move to new window", "", func() { a.closeOverlay(); a.detachTab(tab) }), a.menuButton("Move tab left", "", func() {
			a.closeOverlay()
			for i, t := range a.tabs {
				if t == tab {
					a.moveTab(tab, i-1)
					break
				}
			}
		}), a.menuButton("Move tab right", "", func() {
			a.closeOverlay()
			for i, t := range a.tabs {
				if t == tab {
					a.moveTab(tab, i+1)
					break
				}
			}
		}), a.menuButton("Close tab", a.commandHint("close-tab"), func() { a.closeOverlay(); a.closeSpecificTab(tab) }))
		cx.Overlay("tab-context", el.Anchored(fmt.Sprintf("tab-%p", tab), menu).OnDismiss(a.closeOverlay))
	}
	if a.contextPane != nil {
		p := a.contextPane
		menu := panel(contextWidth).P(6).Child(a.menuButton("Split right", a.commandHint("split-right"), func() { a.closeOverlay(); a.focusPane(p); a.split(true) }), a.menuButton("Split down", a.commandHint("split-down"), func() { a.closeOverlay(); a.focusPane(p); a.split(false) }), a.menuButton("Zoom / restore", a.commandHint("zoom"), func() { a.closeOverlay(); a.focusPane(p); a.tabs[a.active].zoom = !a.tabs[a.active].zoom }), a.menuButton("Close pane", a.commandHint("close-pane"), func() { a.closeOverlay(); a.requestClosePane(p) }))
		cx.Overlay("pane-context", el.Anchored(fmt.Sprintf("pane-head-%d", p.id), menu).OnDismiss(a.closeOverlay))
	}
	if a.hostOpen {
		cx.After(struct{ HostPoll int }{a.hostPoll}, time.Second, func() {
			a.hostPoll++
			a.refreshHostStatus()
		})
		hostWidth := float32(300)
		if !desktopChrome.trafficLights {
			hostWidth = 340
		}
		content := a.hostPanel(min(hostWidth, max(float32(100), w-32)))
		cx.Overlay("host-information", el.Anchored("host-chip", content).Placement(el.Bottom, el.Start).OnDismiss(a.closeOverlay))
	}
	if a.searchOpen {
		if a.editFocus {
			cx.Focus("terminal-search")
			a.editFocus = false
		}
		search := func() {
			if a.focused != nil && a.focused.term != nil {
				a.focused.term.find(a.searchQuery)
			}
		}
		modal("terminal-search", panel(400).Child(el.Div().Row().Items(el.Center).Gap(9).Child(iconElement("search", 18), el.Text("Find in terminal").Bold().TextSize(17)), el.Input().ID("terminal-search").Bind(&a.searchQuery).Name("Find text").OnSubmit(func(string) { search() }), a.menuButton("Find next", "↩", search), el.Text(a.notice).TextSize(11).TextColor(red).MaxLines(2)))
	}
}
func hostname() string { host, _ := os.Hostname(); return strings.TrimSuffix(host, ".local") }
