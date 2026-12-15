package ui

import (
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/dyike/keel/native/hotkey"
	"github.com/dyike/keel/ui/core"
	"github.com/ebitengine/purego/objc"
)

const nativeAvailable = true

func installNative(a *app) {
	title := a.windowTitle
	onMain(func() {
		w := nativeWindow(title)
		if w == 0 {
			return
		}
		attachWindow(w)
		if title == "Rex · Quick Terminal" {
			send(w, "setLevel:", 3)                                            // NSFloatingWindowLevel
			send(w, "setCollectionBehavior:", send(w, "collectionBehavior")|2) // MoveToActiveSpace
			raiseQuick(w)
		}
	})
	nativeAppearance(a.prefs.Appearance)
	if a.prefs.Hotkey {
		setHotkey(true)
	}
}

func raiseQuick(w objc.ID) {
	send(nsApp(), "activateIgnoringOtherApps:", true)
	send(w, "makeKeyAndOrderFront:", 0)
}

func toggleQuick(name string) bool {
	onMain(func() {
		w := nativeWindow(name)
		if w == 0 {
			return
		}
		if send(w, "isKeyWindow") != 0 && send(nsApp(), "isActive") != 0 {
			send(w, "orderOut:", 0)
		} else {
			raiseQuick(w)
		}
	})
	return true
}

// Owned by the main queue, shared across workspace windows.
var unregisterQuick func() error

func setHotkey(enable bool) {
	onMain(func() {
		if unregisterQuick != nil {
			if !enable {
				_ = unregisterQuick()
				unregisterQuick = nil
			}
			return
		}
		if !enable {
			return
		}
		var err error
		unregisterQuick, err = hotkey.Register("ctrl+option+space", func() {
			core.Update(func() {
				if applicationApp != nil {
					applicationApp.target().quickTerminal()
				}
			})
		})
		if err != nil {
			go core.Update(func() {
				if applicationApp == nil {
					return
				}
				a := applicationApp.target()
				a.prefs.Hotkey = false
				a.savePreferences()
				a.notice = "Quick Terminal shortcut unavailable"
			})
		}
	})
}

// Gio shares its delegate class across windows. Register the callbacks once.
var installDelegate sync.Once

func attachWindow(w objc.ID) {
	delegate := send(w, "delegate")
	installDelegate.Do(func() {
		c := delegate.Class()
		c.AddMethod(objc.RegisterName("draggingEntered:"), objc.NewIMP(func(_ objc.ID, _ objc.SEL, _ objc.ID) uintptr { return 1 }), "Q@:@")
		c.AddMethod(objc.RegisterName("performDragOperation:"), objc.NewIMP(dropFiles), "B@:@")
		c.AddMethod(objc.RegisterName("rexResizeStart:"), objc.NewIMP(func(_ objc.ID, _ objc.SEL, n objc.ID) { setDrawables(send(n, "object"), true) }), "v@:@")
		c.AddMethod(objc.RegisterName("rexResizeEnd:"), objc.NewIMP(func(_ objc.ID, _ objc.SEL, n objc.ID) { setDrawables(send(n, "object"), false) }), "v@:@")
	})
	center := send(class("NSNotificationCenter"), "defaultCenter")
	for selector, name := range map[string]string{"rexResizeStart:": "NSWindowWillStartLiveResizeNotification", "rexResizeEnd:": "NSWindowDidEndLiveResizeNotification"} {
		send(center, "addObserver:selector:name:object:", delegate, objc.RegisterName(selector), ns(name), w)
	}
	setDrawables(w, send(w, "inLiveResize") != 0)
	send(w, "registerForDraggedTypes:", send(class("NSArray"), "arrayWithObject:", ns("public.file-url")))
}

func metalLayer(view objc.ID) objc.ID {
	layer := send(view, "layer")
	if send(layer, "isKindOfClass:", class("CAMetalLayer")) != 0 {
		return layer
	}
	for child := range objects(send(view, "subviews")) {
		if l := metalLayer(child); l != 0 {
			return l
		}
	}
	return 0
}

// Keep the third full-size Retina surface only while AppKit may hold two
// presentations in a single live resize transaction.
func setDrawables(w objc.ID, resizing bool) {
	layer := metalLayer(send(w, "contentView"))
	count := objc.ID(2)
	if resizing {
		count = 3
	}
	if layer != 0 && send(layer, "maximumDrawableCount") != count {
		send(layer, "setMaximumDrawableCount:", count)
	}
}

func dropFiles(_ objc.ID, _ objc.SEL, info objc.ID) bool {
	w := send(info, "draggingDestinationWindow")
	location := objc.Send[nsPoint](info, objc.RegisterName("draggingLocation"))
	bounds := objc.Send[nsRect](send(w, "contentView"), objc.RegisterName("bounds"))
	paths := droppedPaths(send(info, "draggingPasteboard"))
	if len(paths) == 0 {
		return false
	}
	insertFiles(goString(send(w, "title")), quotePaths(paths), location.X, bounds.Size.Height-location.Y)
	return true
}

func droppedPaths(board objc.ID) []string {
	classes := send(class("NSArray"), "arrayWithObject:", class("NSURL"))
	opts := send(class("NSDictionary"), "dictionaryWithObject:forKey:", send(class("NSNumber"), "numberWithBool:", true), ns("NSPasteboardURLReadingFileURLsOnlyKey"))
	urls := send(board, "readObjectsForClasses:options:", classes, opts)
	var paths []string
	for u := range objects(urls) {
		if send(u, "isFileURL") == 0 {
			continue
		}
		path := goString(send(u, "path"))
		if path != "" && !strings.ContainsAny(path, "\n\r\v\f\u0085\u2028\u2029") {
			paths = append(paths, path)
		}
	}
	return paths
}

func insertFiles(name, text string, x, y float64) {
	go core.Update(func() {
		if applicationApp == nil || text == "" {
			return
		}
		for _, a := range applicationApp.desktop.windows {
			if a.windowTitle != name || a.overlayOpen() {
				continue
			}
			tab := a.tabs[a.active]
			tab.root.each(func(p *pane) {
				r := p.bounds
				if p.term != nil && (!tab.zoom || p == a.focused) && float32(x) >= r.X && float32(x) < r.X+r.W && float32(y) >= r.Y && float32(y) < r.Y+r.H {
					a.focusPane(p)
					p.term.session.SendText(text, true)
				}
			})
		}
	})
}

// Limit appearance changes to content views. Changing NSApp.appearance
// briefly moves the traffic lights during the title bar layout.
func nativeAppearance(value string) {
	if os.Getenv("KEEL_HEADLESS") == "1" {
		return
	}
	onMain(func() {
		var appearance objc.ID
		switch value {
		case "light":
			appearance = send(class("NSAppearance"), "appearanceNamed:", ns("NSAppearanceNameAqua"))
		case "dark":
			appearance = send(class("NSAppearance"), "appearanceNamed:", ns("NSAppearanceNameDarkAqua"))
		}
		for w := range objects(send(nsApp(), "windows")) {
			title := goString(send(w, "title"))
			if strings.HasPrefix(title, "Rex · ") || title == "Rex Settings" {
				send(send(w, "contentView"), "setAppearance:", appearance)
			}
		}
	})
}

func fixSettingsSize(width, height int) {
	if os.Getenv("KEEL_HEADLESS") == "1" {
		return
	}
	onMain(func() {
		w := nativeWindow("Rex Settings")
		if w == 0 {
			return
		}
		const (
			resizable         = 1 << 3
			fullScreenPrimary = 1 << 7
			fullScreenNone    = 1 << 9
		)
		send(w, "setStyleMask:", send(w, "styleMask")&^resizable)
		send(w, "setCollectionBehavior:", send(w, "collectionBehavior")&^fullScreenPrimary|fullScreenNone)
		size := nsSize{float64(width), float64(height)}
		for _, setter := range []string{"setContentMinSize:", "setContentMaxSize:", "setContentSize:"} {
			send(w, setter, size)
		}
		send(send(w, "standardWindowButton:", 2), "setEnabled:", false)
	})
}

func agentBadge(n int) {
	onMain(func() {
		var label objc.ID
		if n > 0 {
			label = ns(strconv.Itoa(n))
		}
		send(send(nsApp(), "dockTile"), "setBadgeLabel:", label)
	})
}

func agentChime() {
	onMain(func() { send(send(class("NSSound"), "soundNamed:", ns("Glass")), "play") })
}
