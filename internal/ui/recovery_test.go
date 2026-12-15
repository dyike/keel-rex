//go:build !windows

package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dyike/keel-rex/internal/agents"
	"github.com/dyike/keel-rex/internal/backend"
)

func TestNamesAndRestore(t *testing.T) {
	dir := t.TempDir()
	record := &backend.Resume{Agent: "codex", ID: "a123", Dir: dir}
	model := &modelSession{state: backend.Frame{Exited: true, Resume: record, Dir: dir, Task: "Compile project", Revision: 1}}
	p := &pane{id: 11, term: &terminal{session: model}}
	tab := &workspace{focus: p, root: p}
	a := &app{cwd: dir, tabs: []*workspace{tab}, focused: p, service: backend.NewService("")}
	a.checkActivity()
	if a.sessionName != "Compile project" || a.tabLabel(tab) != "Compile project" {
		t.Fatal(a.sessionName)
	}
	a.sessionName = "Manual"
	tab.title = "Pinned"
	tab.customTitle = true
	model.state.Task = "Later"
	model.state.Revision++
	a.checkActivity()
	if a.sessionName != "Manual" || a.tabLabel(tab) != "Pinned" {
		t.Fatal("lost custom name")
	}
	data, e := json.Marshal(a.workspaceState())
	if e != nil {
		t.Fatal(e)
	}
	var layout savedWorkspace
	if e = json.Unmarshal(data, &layout); e != nil || layout.Tabs[0].Root.Resume.ID != "a123" {
		t.Fatal(string(data))
	}
	shell := filepath.Join(dir, "login")
	if e = os.WriteFile(shell, []byte("#!/bin/sh\nprintf '%s' \"$2\" > resumed\n"), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("SHELL", shell)
	if e = a.recoverPane(p, false); e != nil {
		t.Fatal(e)
	}
	defer p.close()
	select {
	case <-p.term.session.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("process did not exit")
	}
	out, e := os.ReadFile(filepath.Join(dir, "resumed"))
	if e != nil || string(out) != "exec codex resume a123" || a.focused != p || len(a.tabs) != 1 {
		t.Fatal(string(out), e)
	}
}
func TestReconnectSSHProfile(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\necho \"$@\" >> connections\n"), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	profile := &agents.SSH{Host: "test-user@qa", Session: "project", Forward: "8080:3000", Agent: "claude"}
	args, e := profile.Command()
	if e != nil {
		t.Fatal(e)
	}
	a := &app{service: backend.NewService("")}
	if e = a.commandTab(dir, args, profile, nil); e != nil {
		t.Fatal(e)
	}
	p := a.focused
	defer p.close()
	for i := 0; i < 2; i++ {
		if i == 1 {
			if e = a.recoverPane(p, true); e != nil {
				t.Fatal(e)
			}
		}
		select {
		case <-p.term.session.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("process did not exit")
		}
	}
	b, e := os.ReadFile(filepath.Join(dir, "connections"))
	if e != nil || strings.Count(string(b), "tmux new-session -A -s project claude") != 2 || !strings.Contains(string(b), "127.0.0.1:8080:127.0.0.1:3000") {
		t.Fatal(string(b), e)
	}
}
func TestLuaCallbacks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "init.lua")
	write := func(v string) {
		if err := os.WriteFile(path, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`rex.on("status",function(e) rex.notify(e.session.." "..e.state) end)`)
	a := &app{dataDir: dir, sessionName: "Test"}
	a.desktop = &desktop{windows: []*app{a}}
	a.reloadLua()
	if a.desktop.ext == nil {
		t.Fatal(a.notice)
	}
	defer a.desktop.ext.vm.Close()
	a.event("status", nil, "Completed")
	if a.notice != "Test Completed" {
		t.Fatal(a.notice)
	}
	write("while true do end")
	a.reloadLua()
	if !strings.Contains(a.notice, "deadline") {
		t.Fatal(a.notice)
	}
	a.event("status", nil, "Running")
	if a.notice != "Test Running" {
		t.Fatal("lost working config")
	}
}
