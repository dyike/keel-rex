package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/input"
	"github.com/dyike/keel/gio/io/system"
	"github.com/dyike/keel/gio/layout"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/window"
)

func TestIntegratedWindowsHeader(t *testing.T) {
	previous := desktopChrome
	desktopChrome = chromeForPlatform("windows")
	t.Cleanup(func() { desktopChrome = previous })
	for _, width := range []int{800, 1057} {
		for _, count := range []int{1, 14} {
			for _, scale := range []float32{1, 1.5, 2} {
				for _, appearance := range []string{"light", "dark"} {
					t.Run(fmt.Sprintf("%d-%dtabs-%gx-%s", width, count, scale, appearance), func(t *testing.T) {
						a := &app{prefs: defaultPreferences(), hostModel: "SER8"}
						a.prefs.Appearance = appearance
						for i := range count {
							a.tabs = append(a.tabs, &workspace{root: &pane{}, title: fmt.Sprintf("pwsh workspace %d", i+1)})
						}
						root := el.Root(el.ViewFunc(func(cx *el.Context) el.Element {
							box := el.Div().WFull().HFull().Child(el.Widget(&chrome{a}))
							a.renderHeader(cx, box, float32(width))
							return box
						}))
						var ops op.Ops
						var router input.Router
						for range 3 {
							ops.Reset()
							root.Layout(layout.Context{Ops: &ops, Source: router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(image.Pt(int(float32(width)*scale), int(46*scale)))})
							router.Frame(&ops)
						}
						var controls []image.Rectangle
						var walk func(input.SemanticNode)
						walk = func(n input.SemanticNode) {
							if strings.Contains(n.Desc.Label, "window") || n.Desc.Label == "Host information" || n.Desc.Label == "Command palette" || n.Desc.Label == "New terminal tab" || strings.HasPrefix(n.Desc.Label, "Terminal tab ") {
								controls = append(controls, n.Desc.Bounds)
								if n.Desc.Bounds.Min.Y < 0 || n.Desc.Bounds.Max.Y > int(44*scale) {
									t.Fatalf("%s escaped the single header row: %v", n.Desc.Label, n.Desc.Bounds)
								}
							}
							for _, child := range n.Children {
								walk(child)
							}
						}
						if nodes := router.AppendSemantics(nil); len(nodes) > 0 {
							walk(nodes[0])
						}
						if len(controls) != count+6 {
							t.Fatalf("visible controls: %d, want %d", len(controls), count+6)
						}
						for i, bounds := range controls {
							center := f32.Pt(float32(bounds.Min.X+bounds.Max.X)/2, float32(bounds.Min.Y+bounds.Max.Y)/2)
							if action, ok := router.ActionAt(center); ok && action == system.ActionMove {
								t.Fatalf("header control became a window drag area: %v", bounds)
							}
							for _, other := range controls[i+1:] {
								if bounds.Overlaps(other) {
									t.Fatalf("header controls overlap: %v and %v", bounds, other)
								}
							}
						}
						if count == 1 {
							_, rowWidth, _ := a.tabStripLayout(float32(width))
							blankLeft := desktopChrome.tabsLeft() + rowWidth + 6
							blankRight := desktopChrome.toolbarRight(float32(width)) - 117
							point := f32.Pt((blankLeft+blankRight)/2*scale, 22*scale)
							if action, ok := router.ActionAt(point); !ok || action != system.ActionMove {
								t.Fatal("empty header must support native window dragging")
							}
						}
						if dir := os.Getenv("REX_HEADER_QA_DIR"); dir != "" && count == 1 && width == 1057 {
							if err := os.MkdirAll(dir, 0755); err != nil {
								t.Fatal(err)
							}
							if err := window.ScreenshotAtScale(root, width, 46, scale, filepath.Join(dir, fmt.Sprintf("header-%s-%gx.png", appearance, scale))); err != nil {
								t.Fatal(err)
							}
						}
					})
				}
			}
		}
	}
}

type headerWindow struct {
	core.WindowControls
	area paneRect
}

func (w *headerWindow) TitleBarArea(x, y, width, height float32) {
	w.area = paneRect{x, y, width, height}
}

func TestMacHeaderDoubleClickArea(t *testing.T) {
	previous := desktopChrome
	desktopChrome = chromeForPlatform("darwin")
	t.Cleanup(func() { desktopChrome = previous })
	win := &headerWindow{}
	defer core.SetCurrentWindow(win)()
	a := &app{prefs: defaultPreferences()}
	for i := range 14 {
		a.tabs = append(a.tabs, &workspace{root: &pane{}, title: fmt.Sprint(i)})
		win.area = paneRect{}
		root := el.Root(el.ViewFunc(func(cx *el.Context) el.Element {
			box := el.Div().WFull().HFull()
			a.renderHeader(cx, box, 800)
			return box
		}))
		var ops op.Ops
		var router input.Router
		root.Layout(layout.Context{Ops: &ops, Source: router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Exact(image.Pt(1600, 92))})
		router.Frame(&ops)
		_, rowWidth, _ := a.tabStripLayout(800)
		r := win.area
		if action, ok := router.ActionAt(f32.Pt(2*r.X+r.W, 44)); !ok || action != system.ActionMove {
			t.Fatalf("%d tabs: title area is not draggable", i+1)
		}
		if r.X != desktopChrome.tabsLeft()+rowWidth+6 || r.W < 40 || r.X+r.W > 800-72 || r.Y != 0 || r.H != 46 {
			t.Fatalf("%d tabs: unexpected native title area %+v", i+1, r)
		}
	}
}
