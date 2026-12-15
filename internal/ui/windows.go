package ui

import (
	"fmt"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/window"
	"slices"
)

type desktop struct {
	ext           *extension
	badge         int
	windows       []*app
	active, quick *app
	settings      *window.Window
	seq           int
	quitting      bool
}

func (a *app) target() *app {
	if a.desktop != nil && a.desktop.active != nil {
		return a.desktop.active
	}
	return a
}

func (a *app) newWindow() { a.spawn(nil, false) }

func (a *app) spawn(tab *workspace, quick bool) {
	d := a.desktop
	if d == nil {
		return
	}
	b := newAppShellWithService(a.currentDir(), "", a.service)
	b.desktop = d
	b.named = a.named
	b.sessionName = a.currentSession().name
	b.prefs = a.prefs
	b.appearanceDark = a.appearanceDark
	if tab == nil {
		b.newTab()
	} else {
		b.accept(tab)
		b.activate(0)
	}
	d.seq++
	b.windowTitle = fmt.Sprintf("Rex · Workspace %d", d.seq)
	if quick {
		d.quick = b
		b.windowTitle = "Rex · Quick Terminal"
		b.prefs.WindowHeight = 360
	}
	d.windows = append(d.windows, b)
	d.active = b
	b.window = window.Open(desktopChrome.windowOptions(window.Options{Title: b.windowTitle, Width: b.prefs.WindowWidth, Height: b.prefs.WindowHeight, MinWidth: 640, MinHeight: 300, Content: &workspaceView{app: b, root: el.Root(b)}, OnResize: b.rememberWindowSize, OnClose: b.close}))
	b.window.Raise()
}

func (a *app) accept(tab *workspace) {
	a.adopt(tab)
	a.tabs = append(a.tabs, tab)
}
func (a *app) adopt(tab *workspace) {
	tab.root.each(func(p *pane) {
		if p.term != nil {
			p.term.setVisible(false)
			p.term.releasePaint()
			p.term.owner = a
		}
	})
}

func (a *app) detachTab(tab *workspace) {
	if a.desktop == nil {
		return
	}
	i := slices.Index(a.tabs, tab)
	if i < 0 {
		return
	}
	a.tabs = slices.Delete(a.tabs, i, i+1)
	if i < a.active {
		a.active--
	}
	if len(a.tabs) == 0 {
		a.newTab()
	} else {
		a.activate(min(a.active, len(a.tabs)-1))
	}
	a.spawn(tab, false)
}

func (a *app) quickTerminal() {
	if d := a.desktop; d != nil {
		if d.quick == nil {
			a.spawn(nil, true)
		} else if !toggleQuick(d.quick.windowTitle) {
			d.quick.window.Raise()
		}
	}
}

func (a *app) quitWindows() {
	if d := a.desktop; d != nil {
		d.quitting = true
		if d.settings != nil {
			d.settings.Close()
		}
		for _, b := range slices.Clone(d.windows) {
			b.window.Close()
		}
	} else if a.window != nil {
		a.window.Close()
	}
}

// Closing a secondary window folds its live sessions into a surviving window.
// The last window owns the persistence queue until it has flushed every tab.
func (a *app) foldWindow() bool {
	d := a.desktop
	if d == nil {
		return false
	}
	d.windows = slices.DeleteFunc(d.windows, func(b *app) bool { return b == a })
	if d.quick == a {
		d.quick = nil
	}
	if len(d.windows) == 0 {
		if d.settings != nil {
			d.settings.Close()
		}
		return false
	}
	b := d.windows[0]
	if len(d.windows) == 1 && d.quick == b && !d.quitting {
		b.window.Raise()
	}
	if d.active == a {
		d.active = b
	}
	for _, g := range a.groups() {
		if g.name == b.currentSession().name {
			for _, tab := range g.tabs {
				b.accept(tab)
			}
			continue
		}
		for _, tab := range g.tabs {
			b.adopt(tab)
		}
		i := slices.IndexFunc(b.inactive, func(in tabSession) bool { return in.name == g.name })
		if i < 0 {
			b.inactive = append(b.inactive, g)
		} else {
			b.inactive[i].tabs = append(b.inactive[i].tabs, g.tabs...)
		}
	}
	a.inactive = nil
	if a.persistQueue != nil {
		b.persistQueue = a.persistQueue
		b.dataDir = a.dataDir
	}
	a.tabs = nil
	a.closed = true
	b.syncTerminalVisibility()
	if b.window != nil {
		go core.Update(func() {})
	}
	return true
}
