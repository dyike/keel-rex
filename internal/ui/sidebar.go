package ui

import (
	"fmt"
	"github.com/dyike/keel-rex/internal/backend"
	"github.com/dyike/keel/gio/io/system"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"path/filepath"
	"strings"
)

func agentStatus(f backend.Frame, previous, screen string) string {
	agent := func(s string) bool {
		return strings.EqualFold(s, "opencode") || strings.EqualFold(s, "pi") || strings.EqualFold(s, "codex") || strings.EqualFold(s, "claude") || strings.EqualFold(s, "claude-code")
	}
	if agent(previous) && (f.Exited || backend.IsShellProgram(f.Program)) {
		return "Completed"
	}
	if !agent(f.Program) {
		return ""
	}
	if f.Exited {
		return "Completed"
	}
	screen = strings.ToLower(screen)
	for _, prompt := range []string{"would you like to", "do you want to", "esc to cancel", "enter to confirm", "waiting for input", "需要确认", "是否允许"} {
		if strings.Contains(screen, prompt) {
			return "Waiting for input"
		}
	}
	for _, prompt := range []string{"esc to interrupt", "ctrl+c to interrupt", "working (", "thinking…"} {
		if strings.Contains(screen, prompt) {
			return "Running"
		}
	}
	if strings.Contains(screen, "❯") || strings.Contains(screen, "›") {
		return "Waiting for input"
	}
	return "Running"
}

const sidebarWidth = float32(244)

func (a *app) sessionWindows() []*app {
	if a.desktop != nil {
		return a.desktop.windows
	}
	return []*app{a}
}

func workspaceName(t *workspace) string {
	if !t.customTitle && t.taskTitle != "" {
		return t.taskTitle
	}
	if t.customTitle {
		return t.title
	}
	if t.focus != nil {
		if t.focus.term != nil {
			return filepath.Base(t.focus.term.session.Directory())
		}
		if t.focus.git != nil {
			return filepath.Base(t.focus.git.dir)
		}
	}
	return t.title
}

func (a *app) railButton(label, icon string, x float32, fn func()) *el.DivEl {
	return el.Div().Absolute().Left(x).Top(7).Size(el.Dp(30)).Rounded(8).Items(el.Center).Py(7).Role("button").Name(label).OnClick(fn).Hover(func(s *el.Style) { s.Bg(a.colors().hover) }).Child(iconElement(icon, 16))
}

func (a *app) sidebarToolbar(root *el.DivEl) {
	root.Child(a.railButton("Hide sidebar", "columns-2", 84, func() { a.runCommand("sidebar") }),
		a.railButton("Agent activity", "activity", 115, a.openActivity), a.railButton("Switch session", "search", 146, a.openSessions).ID("host-chip"),
		a.railButton("Command palette", "command", 178, a.openPalette),
		a.railButton("New terminal tab", "plus", 210, a.newTab))
	if win := core.CurrentWindow(); win != nil {
		win.TitleBarArea(114, 0, 32, 44)
	}
	root.Child(el.Div().Absolute().Left(114).Top(0).W(el.Dp(32)).H(el.Dp(44)).Decorate(func(gtx core.C, draw func()) {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
		draw()
	}))
}

func (a *app) sidebar(cx *el.Context, root *el.DivEl, h float32) float32 {
	c := a.colors()
	list := el.Div().Absolute().Left(9).Top(47).W(el.Dp(sidebarWidth - 18)).H(el.Dp(h - 56)).Gap(8)
	control := func(name, icon string, action func()) *el.DivEl {
		return el.Div().Role("button").Name(name).Row().Items(el.Center).Gap(7).Px(8).H(el.Dp(30)).Rounded(8).Hover(func(s *el.Style) { s.Bg(c.hover) }).OnClick(action).Child(iconElement(icon, 15), el.Text(name).TextSize(12).TextColor(c.text).MaxLines(1))
	}
	count := 0
	rows := el.Div().Grow().H(el.Dp(0)).ScrollY().Pr(5).Gap(2)
	for _, b := range a.sessionWindows() {
		if len(a.sessionWindows()) > 1 {
			rows.Child(el.Div().Px(8).Py(6).Child(el.Text(b.windowTitle).TextSize(12).Bold().TextColor(c.text).MaxLines(1)))
		}
		for _, g := range b.groups() {
			count++
			selected := g.name == b.currentSession().name
			session := el.Div().Row().Items(el.Center).Gap(7).NoShrink().H(el.Dp(32)).Px(8).Rounded(8).Role("button").Name("Session " + g.name).Hover(func(s *el.Style) { s.Bg(c.hover) }).OnClick(func() {
				b.switchSession(g.name)
				if b != a {
					b.window.Raise()
				}
			})
			if selected {
				session.Bg(c.track)
			}
			session.Child(iconElement("server", 14), el.Div().Grow().W(el.Dp(0)).Child(el.Text(g.name).Bold().TextSize(13).TextColor(c.text).MaxLines(1)), el.Text(fmt.Sprint(len(g.tabs))).TextSize(11).TextColor(c.muted))
			rows.Child(session)
			if !selected {
				continue
			}
			for i, tab := range g.tabs {
				show := func() {
					b.activate(i)
					if a != b {
						b.window.Raise()
					}
				}
				groupID := fmt.Sprintf("group-%p", tab)
				group := el.Div().ID(groupID).NoShrink().Row().Items(el.Center).H(el.Dp(30)).Px(8).Gap(6).Rounded(7).Role("button").Name("Workspace " + workspaceName(tab)).OnClick(show).OnDoubleClick(func() { show(); b.startRename() }).OnContextMenu(a.contextClick(func() { b.tabMenu(tab) })).Hover(func(s *el.Style) { s.Bg(c.hover) })
				group.Child(el.Div().Grow().W(el.Dp(0)).Child(el.Text(workspaceName(tab)).TextSize(11.5).Bold().TextColor(c.muted).MaxLines(1)))
				if cx.Hovered(groupID) {
					group.Child(el.Div().Px(6).Py(3).Rounded(5).Bg(c.active).Role("button").Name("Move workspace to new window").OnClick(func() { b.detachTab(tab) }).Child(el.Text("Move out ↗").TextSize(11).TextColor(c.text)))
				}
				rows.Child(group)
				tab.root.each(func(p *pane) {
					title, icon, dir := "Git Changes", "git", ""
					report := p.liveReport()
					if p.term != nil {
						s := p.term.session
						title, icon = programPresentation(s.State())
						dir = shortPath(s.Directory())
						if report.App != "" && backend.IsShellProgram(s.State().Program) {
							title = report.App
						}
					} else if p.git != nil {
						dir = shortPath(p.git.dir)
					}
					active := a == b && a.focused == p
					row := el.Div().NoShrink().Role("button").Name("Select " + title).Row().Items(el.Center).Gap(8).H(el.Dp(32)).Px(9).Rounded(9).OnClick(func() { show(); b.focusPane(p) }).OnContextMenu(a.contextClick(func() { show(); b.paneMenu(p) })).Hover(func(s *el.Style) { s.Bg(c.hover) })
					if active {
						row.Bg(c.active).Border(1, c.border)
					}
					if path := []rune(dir); len(path) > 18 {
						dir = "…" + string(path[len(path)-17:])
					}
					if p.term != nil {
						title = fmt.Sprintf("%s #%d", title, p.id)
					}
					label := el.Text(title).TextSize(12.5).TextColor(c.text).MaxLines(1)
					if active {
						label.Bold()
					}
					if report.State != "" {
						detail := reportText(report)
						row.H(el.Dp(46)).Name("Select " + title + " · " + detail)
						row.Child(sessionTile(icon), el.Div().Grow().W(el.Dp(0)).Gap(2).Child(label, el.Div().Row().Gap(6).Items(el.Center).Child(reportDot(report.State), el.Text(detail).Grow().W(el.Dp(0)).TextColor(c.text).TextSize(11.5).MaxLines(1))))
						rows.Child(row)
						return
					}
					row.Child(sessionTile(icon), label, el.Div().Grow().W(el.Dp(0)).Child(el.Text(dir).MaxLines(1).TextColor(c.muted).TextSize(11.5)))
					if p.agent != "" && len(p.reports) == 0 || p.attention || b.busy(p) {
						dot := rgb(0x4689f7)
						if p.agent == "Completed" {
							dot = green
						}
						if p.attention || p.agent == "Waiting for input" {
							dot = rgb(0xe29731)
						}
						if p.agent == "Failed" {
							dot = rgb(0xe85959)
						}
						row.Child(el.Div().Size(el.Dp(7)).NoShrink().Rounded(4).Bg(dot))
					}
					rows.Child(row)
				})
			}
		}
	}
	list.Child(el.Div().Row().Items(el.Center).Child(control("Sessions", "search", a.openSessions).Grow(), el.Text(fmt.Sprint(count)).TextColor(c.muted).TextSize(12), el.Div().P(6).Role("button").Name("New session").OnClick(func() { a.createSession("") }).Child(iconElement("plus", 15)), el.Div().P(7).Role("button").Name("Host information").OnClick(a.toggleHostInfo).Child(iconElement("device", 15))), rows,
		el.Div().Row().Items(el.Center).Child(control("Settings", "settings-2", a.openSettings), el.Div().Grow(), control("New window", "copy", a.newWindow)))
	root.Child(list)
	return sidebarWidth - 8
}

func sessionTile(icon string) el.Element {
	return el.Widget(core.Func(func(gtx core.C) core.D {
		painter{gtx, gtx.Metric.PxPerDp}.programTile(icon, 1, 1, 17, 16)
		return core.D{Size: gtx.Constraints.Max}
	})).Size(el.Dp(19)).NoShrink()
}
