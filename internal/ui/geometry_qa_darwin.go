//go:build darwin && keelnativeqa

package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/dyike/keel/ui/core"
	"github.com/ebitengine/purego/objc"
)

// Called only by the QA goroutine, outside Keel's frame lock.
func sampleAppKit(fn func() bool) bool {
	done := make(chan bool, 1)
	onMain(func() { done <- fn() })
	return <-done
}

func checkDrawableBudget() bool {
	w := nativeWindow("Rex · Workspace 2")
	layer := metalLayer(send(w, "contentView"))
	if send(layer, "maximumDrawableCount") != 2 {
		return false
	}
	center := send(class("NSNotificationCenter"), "defaultCenter")
	send(center, "postNotificationName:object:", ns("NSWindowWillStartLiveResizeNotification"), w)
	expanded := send(layer, "maximumDrawableCount") == 3
	frame := objc.Send[nsRect](w, objc.RegisterName("frame"))
	inset := frame
	inset.Origin.X += 12
	inset.Origin.Y += 12
	inset.Size.Width -= 24
	inset.Size.Height -= 24
	send(w, "setFrame:display:", inset, true)
	send(w, "setFrame:display:", frame, true)
	send(center, "postNotificationName:object:", ns("NSWindowDidEndLiveResizeNotification"), w)
	return expanded && send(layer, "maximumDrawableCount") == 2
}

func checkLights() bool {
	found := false
	for w := range objects(send(nsApp(), "windows")) {
		title := goString(send(w, "title"))
		settings := title == "Rex Settings"
		if (!settings && !strings.HasPrefix(title, "Rex · ")) || send(w, "isVisible") == 0 {
			continue
		}
		size := objc.Send[nsRect](send(w, "contentView"), objc.RegisterName("bounds")).Size
		top := 22.0
		if settings {
			found = true
			top = 20
			if send(w, "styleMask")&8 != 0 || size != objc.Send[nsSize](w, objc.RegisterName("contentMinSize")) || size != objc.Send[nsSize](w, objc.RegisterName("contentMaxSize")) || send(w, "titlebarAppearsTransparent") == 0 || send(w, "titleVisibility") != 1 || send(send(w, "standardWindowButton:", 2), "isEnabled") != 0 {
				return false
			}
		}
		for i := range 3 {
			b := send(w, "standardWindowButton:", i)
			bounds := objc.Send[nsRect](b, objc.RegisterName("bounds"))
			frame := objc.Send[nsRect](b, objc.RegisterName("convertRect:toView:"), bounds, 0)
			if math.Abs(size.Height-frame.Origin.Y-frame.Size.Height/2-top) > .51 || math.Abs(frame.Origin.X-float64(15+i*23)) > .51 {
				return false
			}
		}
	}
	return found
}

func checkFileDrop() bool {
	// Use a private pasteboard so this never replaces the user's clipboard.
	board := send(class("NSPasteboard"), "pasteboardWithUniqueName")
	defer send(board, "releaseGlobally")
	const path = "/tmp/Rex 测试.txt"
	files := send(class("NSMutableArray"), "array")
	for _, p := range []string{path, "/tmp/bad\npath"} {
		send(files, "addObject:", send(class("NSURL"), "fileURLWithPath:", ns(p)))
	}
	if send(board, "writeObjects:", files) == 0 {
		return false
	}
	paths := droppedPaths(board)
	return len(paths) == 1 && paths[0] == path
}

func checkSessionMenu() bool {
	target := send(menuTarget(), "new")
	defer send(target, "release")
	menu := buildMenu([]string{"Rename Session…", "Close Session…"}, target)
	defer send(menu, "release")
	width := math.Ceil(objc.Send[nsSize](menu, objc.RegisterName("size")).Width)
	fmt.Printf("AppKit session menu width %.0f pt\n", width)
	if send(menu, "numberOfItems") != 2 || width <= 0 || width >= 240 {
		return false
	}
	send(menu, "performActionForItemAtIndex:", 1)
	return send(target, "tag") == 1
}

func init() {
	checkAppearanceGeometry = func() {
		if !sampleAppKit(checkFileDrop) {
			panic("file URL pasteboard decoding failed")
		}
		if !sampleAppKit(checkDrawableBudget) {
			panic("unexpected Metal drawable count before, during or after resize")
		}
		if !sampleAppKit(checkSessionMenu) {
			panic("unexpected session menu width or selection")
		}
		for _, mode := range []string{"dark", "light", "dark", "light"} {
			core.Update(func() { applicationApp.setAppearance(mode) })
			for range 32 {
				if !sampleAppKit(checkLights) {
					panic("title bar moved while changing appearance")
				}
				time.Sleep(6 * time.Millisecond)
			}
		}
		fmt.Println("Native traffic lights stayed in position across 128 samples")
	}
}
