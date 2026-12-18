package ui

import (
	"fmt"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/ui/core"
)

// Custom terminal widgets use their own Gio focus tags. Apply requests after
// el finishes closing overlays and restoring its built-in editor focus.
type workspaceView struct {
	app  *app
	root core.Widget
}

func (v *workspaceView) FillsWindow() bool { return true }

var firstFrames int

func (v *workspaceView) Layout(gtx core.C) core.D {
	if firstFrames < 3 {
		mark(fmt.Sprintf("frame %d layout start", firstFrames))
	}
	if nativeAvailable {
		v.app.menuClick.update(gtx)
	}
	dims := v.root.Layout(gtx)
	if firstFrames < 3 {
		mark(fmt.Sprintf("frame %d layout end", firstFrames))
		firstFrames++
	}
	a := v.app
	if !a.overlayOpen() && a.focused != nil && a.focused.term != nil {
		t := a.focused.term
		if t.initialFocus && t.inputEnabled && t.layoutTime == gtx.Now {
			gtx.Execute(key.FocusCmd{Tag: t})
			t.initialFocus = false
		}
	}
	return dims
}

// OnContextMenu fires on press. AppKit's NSMenu can then consume the matching
// release, leaving Gio with ButtonSecondary set for every subsequent click.
// Observe the originating window, including overlays, without grabbing input.
type menuClick struct {
	held    bool
	id      pointer.ID
	pending func()
}

func (m *menuClick) update(gtx core.C) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: m, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		switch e.Kind {
		case pointer.Press:
			*m = menuClick{held: e.Source == pointer.Mouse && e.Buttons == pointer.ButtonSecondary, id: e.PointerID}
		case pointer.Cancel:
			*m = menuClick{}
		case pointer.Release:
			if !m.held || m.id != e.PointerID {
				continue
			}
			show := m.pending
			*m = menuClick{}
			if show != nil && e.Buttons == 0 {
				show()
			}
		}
	}
	rec := op.Record(gtx.Ops)
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, m)
	pass.Pop()
	area.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}

func (m *menuClick) show(fn func()) {
	if m.held {
		m.pending = fn
		return
	}
	fn()
}

func (a *app) contextClick(show func()) func() {
	return func() { a.menuClick.show(show) }
}
