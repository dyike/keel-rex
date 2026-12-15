package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dyike/keel-rex/internal/agents"
	"github.com/dyike/keel-rex/internal/backend"
	"github.com/dyike/keel/ui/el"
)

func (p *pane) record() *backend.Resume {
	if p.term != nil {
		if r := p.term.session.State().Resume; r != nil {
			return r
		}
	}
	return p.pending
}

func (a *app) nameTask(tab *workspace, f backend.Frame) {
	if f.Task == "" || a.prefs.DisableTaskNames {
		return
	}
	if !tab.customTitle && tab.taskTitle == "" {
		tab.taskTitle = f.Task
	}
	for i, g := range a.groups() {
		if g.named {
			continue
		}
		for _, t := range g.tabs {
			if t != tab {
				continue
			}
			name := f.Task
			for n := 2; a.hasSession(name); n++ {
				name = fmt.Sprintf("%s %d", f.Task, n)
			}
			if i == 0 {
				a.sessionName = name
				a.named = true
			} else {
				a.inactive[i-1].name = name
				a.inactive[i-1].named = true
			}
			return
		}
	}
}
func (a *app) commandTab(dir string, args []string, profile *agents.SSH, record *backend.Resume) error {
	svc, ok := a.backendService().(interface {
		OpenCommand(string, ...string) (backend.Session, error)
	})
	if !ok {
		return errors.New("backend cannot launch programs")
	}
	if err := a.backendService().Ensure(); err != nil {
		return err
	}
	s, err := svc.OpenCommand(dir, args...)
	if err != nil {
		return err
	}
	nextID++
	p := &pane{id: nextID, ratio: .5, ssh: profile, pending: record}
	p.term = a.terminalView(s, p, true)
	tab := &workspace{root: p, focus: p, title: filepath.Base(dir)}
	if profile != nil {
		tab.title = "SSH · " + profile.Host
		tab.customTitle = true
	}
	a.tabs = append(a.tabs, tab)
	a.active = len(a.tabs) - 1
	a.focusPane(p)
	return nil
}
func (a *app) recoverPane(p *pane, ssh bool) error {
	if p == nil || p.term == nil {
		return errors.New("select a terminal")
	}
	f := p.term.session.State()
	if !f.Exited && (!backend.IsShellProgram(f.Program) || ssh && !p.orphan) {
		return errors.New("this pane is still running")
	}
	dir := p.term.session.Directory()
	var args []string
	r := p.record()
	if ssh {
		if p.ssh == nil {
			return errors.New("no SSH profile")
		}
		var err error
		args, err = p.ssh.Command()
		if err != nil {
			return err
		}
		r = nil
	} else {
		if r == nil || r.Command() == nil {
			return errors.New("no supported agent to resume")
		}
		dir = r.Dir
		args = r.Command()
		// Use the user's login PATH for tools installed outside the GUI PATH.
		// Only fixed program names, fixed switches and validated IDs reach the shell.
		if shell := os.Getenv("SHELL"); filepath.IsAbs(shell) {
			args = []string{shell, "-lc", "exec " + strings.Join(args, " ")}
		}
	}
	oldTab := a.tabs[a.active]
	if err := a.commandTab(dir, args, p.ssh, r); err != nil {
		return err
	}
	if f.Exited {
		// Replace only an ended pane. Never dispose of a live fallback shell.
		fresh := a.focused
		a.tabs = a.tabs[:len(a.tabs)-1]
		for i, t := range a.tabs {
			if t == oldTab {
				a.active = i
			}
		}
		p.term.releasePaint()
		p.term.session.Close()
		*p = pane{id: p.id, term: fresh.term, ssh: fresh.ssh, pending: r, ratio: p.ratio}
		p.term.pane = p
		a.focusPane(p)
	} else {
		p.orphan = false
		p.pending = nil
		p.ssh = nil
	}
	return nil
}
func (a *app) recoveryButton(p *pane) *el.DivEl {
	label := ""
	if p.ssh != nil {
		label = "Reconnect " + p.ssh.Host
	} else if r := p.record(); r != nil && r.Command() != nil {
		label = "Resume " + r.Agent
	}
	if label == "" {
		return nil
	}
	return el.Div().Role("button").Name(label).OnClick(func() {
		a.focusPane(p)
		if err := a.recoverPane(p, p.ssh != nil); err != nil {
			a.notice = err.Error()
		}
	}).Px(8).Py(3).Bg(a.colors().hover).Rounded(4).Child(el.Text(label).TextSize(11))
}
