package ui

import (
	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/input"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/layout"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/window"
	"image"
	"testing"
	"time"
)

type interactionView struct {
	view   *workspaceView
	router input.Router
	ops    op.Ops
	scale  float32
}

func (h *interactionView) render() {
	scale := h.scale
	if scale == 0 {
		scale = 1
	}
	for range 3 {
		h.ops.Reset()
		h.view.Layout(layout.Context{Ops: &h.ops, Now: time.Now(), Source: h.router.Source(), Constraints: layout.Exact(image.Pt(int(1057*scale), int(639*scale))), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}})
		h.router.Frame(&h.ops)
	}
}
func (h *interactionView) pointer(kind pointer.Kind, x, y float32, at time.Duration, buttons pointer.Buttons) {
	h.router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(x, y), Time: at, Buttons: buttons})
	h.render()
}
func TestPointerTabReorderAndDividerDrag(t *testing.T) {
	a := newApp(t.TempDir())
	defer a.close()
	first := a.tabs[0]
	a.newTab()
	a.newTab()
	active := a.tabs[a.active]
	h := interactionView{view: &workspaceView{app: a, root: el.Root(a)}}
	h.render()
	h.pointer(pointer.Press, 270, 20, time.Second, pointer.ButtonPrimary)
	h.pointer(pointer.Move, 740, 20, 1200*time.Millisecond, pointer.ButtonPrimary)
	h.pointer(pointer.Release, 740, 20, 1300*time.Millisecond, 0)
	if a.tabs[2] != first || a.tabs[a.active] != active {
		t.Fatal("drag changed the wrong tab or active workspace")
	}
	a.activate(2)
	h.render()
	ratio := first.root.ratio
	x := float32(8) + (1057-16-8)*ratio + 4
	h.pointer(pointer.Press, x, 150, 2*time.Second, pointer.ButtonPrimary)
	h.pointer(pointer.Move, x+60, 150, 2200*time.Millisecond, pointer.ButtonPrimary)
	h.pointer(pointer.Move, x+120, 150, 2400*time.Millisecond, pointer.ButtonPrimary)
	h.pointer(pointer.Release, x+120, 150, 2600*time.Millisecond, 0)
	want := ratio + 120/float32(1057-16-8)
	if got := first.root.ratio; got < want-.005 || got > want+.005 {
		t.Fatalf("divider drifted while moving: got %f want %f", got, want)
	}
}

func TestDragTabIntoNewWindow(t *testing.T) {
	a := newApp(t.TempDir())
	a.desktop = &desktop{active: a, windows: []*app{a}, seq: 1}
	h := interactionView{view: &workspaceView{app: a, root: el.Root(a)}}
	host := window.OpenHeadless(window.Options{Content: h.view, OnClose: a.close})
	defer host.Close()
	a.newTab()
	tab := a.tabs[1]
	session := tab.focus.term.session
	h.render()
	h.pointer(pointer.Press, 520, 22, time.Second, pointer.ButtonPrimary)
	h.pointer(pointer.Move, 520, 128, 1200*time.Millisecond, pointer.ButtonPrimary)
	if !a.detachReady {
		t.Fatal("missing detach preview")
	}
	h.pointer(pointer.Release, 520, 128, 1400*time.Millisecond, 0)
	if len(a.desktop.windows) != 2 || len(a.tabs) != 1 {
		t.Fatal("downward drag did not open a second window")
	}
	other := a.desktop.windows[1]
	if other.tabs[0] != tab || other.focused.term.session != session || other.focused.term.owner != other {
		t.Fatal("lost terminal identity")
	}
	other.window.Close()
	host.Render()
	if len(a.tabs) != 2 || tab.focus.term.owner != a {
		t.Fatal("window close did not return tab")
	}
}

// AppKit menu tracking can consume the right release. Model that by dropping
// the release if the popup becomes visible on press, just as the native loop
// does, then use the button mask that Gio would retain for the next click.
func TestTabClickAfterContextMenu(t *testing.T) {
	if !nativeAvailable {
		t.Skip("macOS native menu")
	}
	a := newApp(t.TempDir())
	defer a.close()
	a.newTab()
	h := interactionView{view: &workspaceView{app: a, root: el.Root(a)}}
	h.render()
	bounds := tabBounds(&h.router)
	x := float32(bounds[1].Min.X + 16)
	h.pointer(pointer.Press, x, 20, time.Second, pointer.ButtonSecondary)
	var held pointer.Buttons
	if a.menuTab != nil {
		held = pointer.ButtonSecondary
	} else {
		h.pointer(pointer.Release, x, 20, 1100*time.Millisecond, 0)
	}
	if a.menuTab != a.tabs[1] {
		t.Fatal("right click did not open the tab menu")
	}
	a.closeOverlay()
	h.render()
	for i := range 4 {
		target := i % 2
		x = float32(bounds[target].Min.X + 16)
		at := time.Duration(i+2) * time.Second
		h.pointer(pointer.Press, x, 20, at, pointer.ButtonPrimary|held)
		h.pointer(pointer.Release, x, 20, at+50*time.Millisecond, held)
		if a.active != target {
			t.Fatalf("click %d ignored after menu, held=%v active=%d", i, held, a.active)
		}
	}
}

func TestContextClickReleaseAndCancel(t *testing.T) {
	if !nativeAvailable {
		t.Skip("macOS native menu")
	}
	a := newApp(t.TempDir())
	defer a.close()
	h := interactionView{view: &workspaceView{app: a, root: el.Root(a)}}
	h.render()
	for i, pt := range []image.Point{{X: 135, Y: 20}, {X: 130, Y: 66}, {X: 130, Y: 160}} {
		x, y := float32(pt.X), float32(pt.Y)
		at := time.Duration(3*i+1) * time.Second
		h.pointer(pointer.Press, x, y, at, pointer.ButtonSecondary)
		if !a.menuClick.held || a.menuClick.pending == nil || a.overlayOpen() {
			t.Fatalf("press at %v did not defer popup", pt)
		}
		h.pointer(pointer.Cancel, x, y, at+100*time.Millisecond, 0)
		if a.menuClick.held || a.menuClick.pending != nil || a.overlayOpen() {
			t.Fatalf("cancel at %v retained popup", pt)
		}
		h.pointer(pointer.Press, x, y, at+time.Second, pointer.ButtonSecondary)
		h.pointer(pointer.Release, x, y, at+1100*time.Millisecond, 0)
		if !a.overlayOpen() || a.menuClick.pending != nil {
			t.Fatalf("release at %v did not open menu", pt)
		}
		a.closeOverlay()
		h.render()
	}
}
