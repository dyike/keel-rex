package ui

import (
	"encoding/json"
	"github.com/dyike/keel-rex/internal/agents"
	"github.com/dyike/keel-rex/internal/backend"
	"os"
	"path/filepath"
)

type savedPane struct {
	Resume             *backend.Resume `json:",omitempty"`
	SSH                *agents.SSH     `json:",omitempty"`
	Orphan             bool            `json:",omitempty"`
	ID                 int             `json:"id"`
	Session, Dir, Kind string          `json:",omitempty"`
	Vertical           bool            `json:",omitempty"`
	Ratio              float32         `json:",omitempty"`
	First, Second      *savedPane      `json:",omitempty"`
}
type savedTab struct {
	Named        bool   `json:",omitempty"`
	AutoName     bool   `json:",omitempty"`
	TaskTitle    string `json:",omitempty"`
	Group        string `json:",omitempty"`
	Selected     bool   `json:",omitempty"`
	Title        string
	Custom, Zoom bool
	Focus        int
	Root         *savedPane
}
type savedWorkspace struct {
	Version, Active int
	Tabs            []savedTab
}

func snapshotPane(p *pane) *savedPane {
	if p == nil {
		return nil
	}
	out := &savedPane{ID: p.id, Vertical: p.vertical, Ratio: p.ratio, First: snapshotPane(p.first), Second: snapshotPane(p.second)}
	if p.term != nil {
		out.Kind = "terminal"
		out.Resume = p.record()
		out.SSH = p.ssh
		out.Orphan = p.orphan
		out.Dir = p.term.session.Directory()
		out.Session = p.term.session.ID()
	}
	if p.git != nil {
		out.Kind = "git"
		out.Dir = p.git.dir
	}
	return out
}
func (a *app) workspaceState() savedWorkspace {
	state := savedWorkspace{Version: 1, Active: a.active}
	for _, g := range a.groups() {
		for i, t := range g.tabs {
			focus := 0
			if t.focus != nil {
				focus = t.focus.id
			}
			state.Tabs = append(state.Tabs, savedTab{TaskTitle: t.taskTitle, Named: g.named, AutoName: !g.named, Group: g.name, Selected: i == g.active, Title: t.title, Custom: t.customTitle, Zoom: t.zoom, Focus: focus, Root: snapshotPane(t.root)})
		}
	}
	if a.desktop != nil && a.dataDir != "" {
		for _, other := range a.desktop.windows {
			if other != a {
				state.Tabs = append(state.Tabs, other.workspaceState().Tabs...)
			}
		}
	}
	return state
}

type persistJob struct {
	Data []byte
	Done chan error
}

func (a *app) persist(wait bool) {
	if a.dataDir == "" || a.closed {
		return
	}
	b, e := json.Marshal(a.workspaceState())
	if e != nil {
		return
	}
	if !wait && string(b) == a.lastLayout {
		return
	}
	a.lastLayout = string(b)
	if wait {
		done := make(chan error, 1)
		a.persistQueue <- persistJob{b, done}
		if e := <-done; e != nil {
			a.notice = e.Error()
		}
		return
	}
	job := persistJob{Data: b}
	select {
	case a.persistQueue <- job:
	default:
		select {
		case <-a.persistQueue:
		default:
		}
		a.persistQueue <- job
	}
}
func (a *app) persistenceWriter() {
	for job := range a.persistQueue {
		e := a.backendService().SaveLayout(job.Data)
		if job.Done != nil {
			job.Done <- e
		}
	}
}

func (a *app) restoreWorkspace() bool {
	data, e := a.backendService().LoadLayout()
	if e != nil {
		return false
	}
	var saved savedWorkspace
	if json.Unmarshal(data, &saved) != nil || saved.Version != 1 || len(saved.Tabs) == 0 || len(saved.Tabs) > 100 {
		return false
	}
	// Legacy layouts have no Group field. Keep all their tabs together.
	groups := []tabSession{}
	index := map[string]int{}
	for _, t := range saved.Tabs {
		tab := &workspace{taskTitle: t.TaskTitle, title: t.Title, customTitle: t.Custom, zoom: t.Zoom}
		tab.root = a.restorePane(t.Root, 0)
		if tab.root == nil {
			continue
		}
		tab.root.each(func(p *pane) {
			if p.id == t.Focus {
				tab.focus = p
			}
		})
		name := t.Group
		if name == "" {
			name = a.currentSession().name
		}
		i, ok := index[name]
		if !ok {
			i = len(groups)
			index[name] = i
			groups = append(groups, tabSession{name: name, named: t.Named || (!t.AutoName && name != filepath.Base(a.cwd))})
		}
		g := &groups[i]
		if t.Selected {
			g.active = len(g.tabs)
		}
		g.tabs = append(g.tabs, tab)
	}
	if len(groups) == 0 {
		return false
	}
	groups[0].active = max(0, min(saved.Active, len(groups[0].tabs)-1))
	a.inactive = groups[1:]
	a.resume(groups[0])
	return true
}
func (a *app) restorePane(saved *savedPane, depth int) *pane {
	if saved == nil || depth > 20 {
		return nil
	}
	dir := saved.Dir
	if st, e := os.Stat(dir); e != nil || !st.IsDir() {
		dir = a.cwd
	}
	p := &pane{id: saved.ID, vertical: saved.Vertical, ratio: max(.15, min(.85, saved.Ratio))}
	nextID = max(nextID, p.id)
	if saved.First != nil {
		p.first = a.restorePane(saved.First, depth+1)
		p.second = a.restorePane(saved.Second, depth+1)
		if p.first == nil {
			return p.second
		}
		if p.second == nil {
			return p.first
		}
		return p
	}
	if saved.Kind == "git" {
		p.git = &gitState{dir: dir}
		p.git.refresh()
		return p
	}
	p.ssh = saved.SSH
	p.orphan = saved.Orphan
	s, e := a.backendService().Open(saved.Session, dir)
	if (e != nil || p.orphan || s.State().Exited) && (saved.Resume != nil || p.ssh != nil) {
		p.pending = saved.Resume
		p.orphan = p.orphan || e != nil
	}
	if e != nil {
		s, e = a.backendService().Open("", dir)
	}
	if e != nil {
		p.err = e.Error()
	} else {
		p.term = a.terminalView(s, p, false)
	}
	return p
}
func (a *app) validateDirectory(path string) (string, error) {
	if path == "~" || len(path) > 1 && path[:2] == "~/" {
		home, _ := os.UserHomeDir()
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, path[2:])
		}
	}
	path, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	stat, e := os.Stat(path)
	if e != nil {
		return "", e
	}
	if !stat.IsDir() {
		return "", &os.PathError{Op: "open directory", Path: path, Err: os.ErrInvalid}
	}
	return path, nil
}
