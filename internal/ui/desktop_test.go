package ui

import (
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/dyike/keel-rex/internal/backend"
	"testing"
)

func TestDesktopActions(t *testing.T) {
	if got := quotePaths([]string{"/tmp/a b", "/tmp/it's", "bad\npath"}); got != "'/tmp/a b' '/tmp/it'\\''s'" {
		t.Fatal(got)
	}
	cells := []uv.Cell{}
	for _, r := range "see https://example.org/a. " {
		cells = append(cells, uv.Cell{Content: string(r), Width: 1})
	}
	if linkAt(cells, len(cells), 9) != "https://example.org/a" {
		t.Fatal("plain URL")
	}
	cells[9].Link.URL = "file:///tmp/a"
	if linkAt(cells, len(cells), 9) != "" {
		t.Fatal("unsafe OSC 8 link")
	}
	cells[9].Link.URL = "https://example.net"
	if linkAt(cells, len(cells), 9) != cells[9].Link.URL {
		t.Fatal("OSC 8 link")
	}
	a := &app{}
	if a.bindShortcut("new-tab", "mod+d") == nil || a.bindShortcut("new-tab", "mod+q") == nil || a.bindShortcut("new-tab", "x") == nil {
		t.Fatal("accepted invalid shortcut")
	}
	if err := a.bindShortcut("new-tab", "mod+shift+y"); err != nil {
		t.Fatal(err)
	}
	if a.commandHint("new-tab") == "⌘T" {
		t.Fatal("stale binding")
	}
}

func TestWindowSessionOwnership(t *testing.T) {
	a, b := &app{dataDir: "primary"}, &app{}
	d := &desktop{windows: []*app{a, b}, active: b}
	a.desktop = d
	b.desktop = d
	p := &pane{id: 1, term: &terminal{owner: b, session: &modelSession{}}}
	b.tabs = []*workspace{{root: p, focus: p}}
	a.tabs = []*workspace{{root: &pane{id: 2}}}
	if len(a.workspaceState().Tabs) != 2 {
		t.Fatal("missing secondary tab")
	}
	if !b.foldWindow() || d.active != a || p.term.owner != a || len(a.tabs) != 2 || len(b.tabs) != 0 {
		t.Fatal("session not transferred")
	}
}

func TestAgentStatus(t *testing.T) {
	for _, tc := range []struct{ program, prev, screen, want string }{
		{"codex", "", "Working (esc to interrupt)", "Running"},
		{"claude", "", "Do you want to proceed?", "Waiting for input"},
		{"zsh", "codex", "", "Completed"},
		{"zsh", "", "❯", ""},
	} {
		if got := agentStatus(backend.Frame{Program: tc.program}, tc.prev, tc.screen); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.program, got, tc.want)
		}
	}
}

func TestReportWinsOverHeuristicsAndAttention(t *testing.T) {
	model := &modelSession{state: backend.Frame{Program: "codex", Plain: "would you like to", Revision: 1}}
	p := &pane{term: &terminal{session: model}, attention: true}
	a := &app{tabs: []*workspace{{root: p}}}
	for _, state := range []string{"idle", "working", "blocked", "done", "error"} {
		model.state.Reports = []backend.ProgramStatus{{State: state, Progress: -1, Message: "Verification"}}
		model.state.Revision++
		a.checkActivity()
		if p.agent != labels[state] || p.liveReport().State != state {
			t.Fatal(state, p.agent)
		}
	}
	if topReport([]backend.ProgramStatus{{State: "blocked"}, {State: "working"}}).State != "blocked" {
		t.Fatal("approval hidden")
	}
	if reportText(backend.ProgramStatus{State: "working", Progress: 42, Message: "Build"}) != "Working 42% · Build" {
		t.Fatal("missing details")
	}
}
