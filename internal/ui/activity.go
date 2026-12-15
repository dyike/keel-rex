package ui

import (
	"fmt"
	"image/color"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/dyike/keel-rex/internal/backend"
	"github.com/dyike/keel/ui/el"
)

type paneRef struct {
	win   *app
	group string
	index int
	p     *pane
}

func (a *app) terminals(fn func(paneRef)) {
	for _, b := range a.sessionWindows() {
		for _, g := range b.groups() {
			for i, t := range g.tabs {
				t.root.each(func(p *pane) {
					if p.term != nil {
						fn(paneRef{b, g.name, i, p})
					}
				})
			}
		}
	}
}
func (r paneRef) reveal() {
	b := r.win
	b.switchSession(r.group)
	b.activate(r.index)
	b.focusPane(r.p)
	if b.window != nil {
		b.window.Raise()
	}
}

var priority = map[string]int{"blocked": 5, "error": 4, "working": 3, "done": 2, "idle": 1}

var labels = map[string]string{"blocked": "Waiting for input", "error": "Failed", "working": "Running", "done": "Completed", "idle": "Idle"}

func statusLabel(s backend.ProgramStatus) string {
	label := labels[s.State]
	switch s.Kind {
	case "permission":
		label = "Needs approval"
	case "question":
		label = "Question"
	case "auth":
		label = "Sign in"
	}
	if s.Progress >= 0 {
		label += fmt.Sprintf(" · %d%%", s.Progress)
	}
	return label
}
func reportApp(s backend.ProgramStatus, all []backend.ProgramStatus) string {
	if s.App != "" {
		return s.App
	}
	best := -1
	name := ""
	for _, v := range all {
		if v.App != "" && len(v.ID) > best && (v.ID == "" || strings.HasPrefix(s.ID, v.ID+"/")) {
			best = len(v.ID)
			name = v.App
		}
	}
	return name
}
func (a *app) trackReports(tab *workspace, p *pane, all []backend.ProgramStatus, visible bool) string {
	top := topReport(all)
	var alert backend.ProgramStatus
	for _, v := range all {
		if visible || v.State == "idle" || v.State == "working" {
			continue
		}
		seen := false
		for _, old := range p.reports {
			if old.ID == v.ID && old.State == v.State && old.Kind == v.Kind {
				seen = true
				break
			}
		}
		if !seen && priority[v.State] > priority[alert.State] {
			alert = v
		}
	}
	p.reports = all
	if alert.State != "" {
		p.attention = true
		if time.Since(p.lastAlert) > 2*time.Second {
			a.notifyAttention(tab, p, statusLabel(alert))
			if a.prefs.AgentSound && a.window != nil && os.Getenv("KEEL_HEADLESS") != "1" {
				agentChime()
			}
			p.lastAlert = time.Now()
		}
	}
	return statusLabel(top)
}
func (a *app) updateBadge() {
	if a.desktop == nil || a.window == nil || os.Getenv("KEEL_HEADLESS") == "1" {
		return
	}
	count := 0
	a.terminals(func(r paneRef) {
		if r.p.attention {
			count++
		}
	})
	if count != a.desktop.badge {
		a.desktop.badge = count
		agentBadge(count)
	}
}
func (a *app) openActivity() { a.openPalette(); a.activityOpen = true }
func (a *app) activityResults() []appCommand {
	var rows []appCommand
	a.terminals(func(r paneRef) {
		f := r.p.term.session.State()
		reports := f.Reports
		inferred := len(reports) == 0
		if inferred && r.p.agent != "" {
			state := map[string]string{"Running": "working", "Completed": "done", "Waiting for input": "blocked"}[r.p.agent]
			if state != "" {
				reports = []backend.ProgramStatus{{State: state, Progress: -1, Title: "Detected"}}
			}
		}
		for _, v := range reports {
			app := reportApp(v, reports)
			if app == "" {
				app = f.Program
			}
			parts := []string{fmt.Sprintf("%s #%d", r.group, r.p.id)}
			for _, part := range []string{app, v.ID, v.Title, v.Message} {
				if part != "" {
					parts = append(parts, part)
				}
			}
			name := strings.Join(parts, " · ")
			hint := statusLabel(v)
			if strings.Contains(strings.ToLower(name+" "+hint+" "+v.State+" "+v.Kind), strings.ToLower(strings.TrimSpace(a.query))) {
				rows = append(rows, appCommand{ID: v.State, Title: name, Hint: hint, Run: r.reveal})
			}
		}
	})
	sort.SliceStable(rows, func(i, j int) bool { return priority[rows[i].ID] > priority[rows[j].ID] })
	return rows
}
func (a *app) activityButton(row appCommand, run func()) *el.DivEl {
	c := a.colors()
	return el.Div().Row().H(el.Dp(32)).NoShrink().Px(10).Items(el.Center).Gap(9).Rounded(6).Role("button").Name(row.Title+" "+row.Hint).OnClick(run).Hover(func(s *el.Style) { s.Bg(c.hover) }).Child(reportDot(row.ID), el.Text(row.Title).TextSize(12).TextColor(c.text).MaxLines(1).Grow().W(el.Dp(0)), a.shortcutHint(row.Hint))
}

// The terminal model publishes immutable reports. Render directly from the
// latest frame, independently of the slower notification/heuristic poll.
func topReport(all []backend.ProgramStatus) backend.ProgramStatus {
	var top backend.ProgramStatus
	for _, r := range all {
		if priority[r.State] >= priority[top.State] {
			top = r
		}
	}
	return top
}
func (p *pane) liveReport() backend.ProgramStatus {
	if p == nil || p.term == nil {
		return backend.ProgramStatus{}
	}
	return topReport(p.term.session.State().Reports)
}
func reportColor(state string) color.NRGBA {
	switch state {
	case "blocked":
		return rgb(0xef982c)
	case "error":
		return rgb(0xe85959)
	case "working":
		return rgb(0x3986ff)
	case "done":
		return green
	default:
		return rgb(0x9da5b1)
	}
}
func reportDot(state string) *el.DivEl {
	return el.Div().Size(el.Dp(8)).NoShrink().Rounded(4).Bg(reportColor(state))
}
func reportText(r backend.ProgramStatus) string {
	label := map[string]string{"idle": "Idle", "working": "Working", "blocked": "Blocked", "done": "Done", "error": "Error"}[r.State]
	if r.Progress >= 0 {
		label += fmt.Sprintf(" %d%%", r.Progress)
	}
	detail := r.Message
	if detail == "" {
		detail = r.Title
	}
	if detail == "" && r.Kind != "" {
		detail = map[string]string{"permission": "Needs approval", "question": "Question", "auth": "Sign in"}[r.Kind]
	}
	if detail != "" {
		label += " · " + detail
	}
	return label
}
