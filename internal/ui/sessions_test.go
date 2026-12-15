package ui

import (
	"encoding/json"
	"testing"
)

func TestSessionOwnsTabsAndFocus(t *testing.T) {
	a := newApp(t.TempDir())
	defer a.close()
	original := a.currentSession().name
	a.newTab()
	a.split(true)
	focus := a.focused
	a.tabs[1].zoom = true
	a.createSession("Studio")
	if len(a.groups()) != 2 || len(a.tabs) != 1 || a.focused == focus {
		t.Fatal("expected a separate workspace")
	}
	a.newTab()
	a.switchSession(original)
	if len(a.tabs) != 2 || a.active != 1 || a.focused != focus || !a.tabs[1].zoom {
		t.Fatal("lost original focus or zoom")
	}
	a.renameSession()
	a.renameText = "studio"
	a.saveSessionName()
	if !a.renameOpen || a.notice == "" {
		t.Fatal("duplicate accepted")
	}
	a.renameText = "Renamed"
	a.saveSessionName()
	if a.currentSession().name != "Renamed" {
		t.Fatal("rename failed")
	}
	a.switchSession("Studio")
	a.requestCloseSession()
	if len(a.allTabs()) != 4 {
		t.Fatal("closed without confirmation")
	}
	run := a.confirmAction
	a.closeOverlay()
	run()
	if len(a.allTabs()) != 2 || a.focused != focus || a.sessionName != "Renamed" {
		t.Fatal("closing another session affected original")
	}
}

type layoutModel struct {
	modelSession
	done chan struct{}
}

func (m *layoutModel) Done() <-chan struct{} { return m.done }

func TestSessionLayoutMigration(t *testing.T) {
	dir := t.TempDir()
	m := &layoutModel{done: make(chan struct{})}
	defer close(m.done)
	stub := &workspaceServiceStub{model: m}
	stub.layout = json.RawMessage(`{"Version":1,"Active":1,"Tabs":[{"Title":"one","Root":{"id":1,"Kind":"terminal"}},{"Title":"two","Root":{"id":2,"Kind":"terminal"}}]}`)
	a := newAppShellWithService(dir, "", stub)
	if !a.restoreWorkspace() || len(a.groups()) != 1 || len(a.tabs) != 2 || a.active != 1 {
		t.Fatal("legacy tabs should stay together")
	}
	a.createSession("Work")
	a.newTab()
	a.activate(0)
	saved, err := json.Marshal(a.workspaceState())
	if err != nil {
		t.Fatal(err)
	}
	stub.layout = saved
	b := newAppShellWithService(dir, "", stub)
	if !b.restoreWorkspace() || len(b.groups()) != 2 || b.sessionName != "Work" || b.active != 0 || b.inactive[0].active != 1 {
		t.Fatalf("incorrect restore: %s", saved)
	}
	a.close()
	b.close()
}

func TestSessionSearchPrefersExactName(t *testing.T) {
	a := &app{sessionName: "Project staging", inactive: []tabSession{{name: "Project"}}}
	a.openSessions()
	a.query = "project"
	if rows := a.paletteResults(); len(rows) != 2 || rows[0].Title != "Project" {
		t.Fatal("exact session must win over a partial match")
	}
	a.query = "Prod"
	if rows := a.paletteResults(); len(rows) != 1 || rows[0].ID != "plus" {
		t.Fatal("new session not offered")
	}
}

func TestSessionTitleMenu(t *testing.T) {
	a := newApp(t.TempDir())
	defer a.close()
	a.showSessionList()
	rows := a.paletteResults()
	if !a.sessionCompact || len(rows) != 2 || rows[0].ID != "check" || rows[0].Hint != "" || rows[1].Title != "New Session" {
		t.Fatal(rows)
	}
	a.paletteIndex = 1
	a.runPaletteSelection()
	if a.overlayOpen() || a.named || len(a.groups()) != 2 || a.focused.term == nil {
		t.Fatal("expected a new focused terminal without a prompt")
	}
	a.showSessionOptions()
	if options := a.paletteResults(); len(options) != 2 || options[0].ID != "pencil" || options[1].ID != "trash-2" {
		t.Fatal(options)
	}
	a.closeOverlay()
	a.runCommand("new-session")
	if a.overlayOpen() || len(a.groups()) != 3 {
		t.Fatal("new session shortcut should be immediate")
	}
	a.openSessions()
	a.query = "Build"
	a.newFromPicker()
	if a.sessionName != "Build" || a.overlayOpen() {
		t.Fatal("typed name lost")
	}
	a.openSessions()
	a.openSessions()
	if a.overlayOpen() {
		t.Fatal("switch shortcut must toggle")
	}
}
