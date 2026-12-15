//go:build darwin && cgo

package ui

/*
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#include <stdlib.h>
void rexAppearance(int);
void rexAgentFeedback(int);
void rexFixSettingsSize(int,int);
void rexAttach(char*);
void rexToggle(char*);
void rexHotkey(int);
void rexMenu(char*,uintptr_t);
*/
import "C"
import (
	"github.com/dyike/keel/ui/core"
	"os"
	"runtime/cgo"
	"strings"
	"unsafe"
)

const nativeAvailable = true

func installNative(a *app) {
	title := C.CString(a.windowTitle)
	defer C.free(unsafe.Pointer(title))
	C.rexAttach(title)
	nativeAppearance(a.prefs.Appearance)
	if a.prefs.Hotkey {
		setHotkey(true)
	}
}
func toggleQuick(name string) bool {
	title := C.CString(name)
	defer C.free(unsafe.Pointer(title))
	C.rexToggle(title)
	return true
}
func setHotkey(enable bool) {
	if enable {
		C.rexHotkey(1)
	} else {
		C.rexHotkey(0)
	}
}
func nativeMenu(items []string, fn func(int)) bool {
	s := C.CString(strings.Join(items, "\n"))
	defer C.free(unsafe.Pointer(s))
	C.rexMenu(s, C.uintptr_t(cgo.NewHandle(fn)))
	return true
}

//export rexChosen
func rexChosen(h C.uintptr_t, n C.int) {
	handle := cgo.Handle(h)
	fn := handle.Value().(func(int))
	handle.Delete()
	if n >= 0 {
		go core.Update(func() { fn(int(n)) })
	}
}

//export rexShortcut
func rexShortcut(code C.int) {
	go core.Update(func() {
		if applicationApp == nil {
			return
		}
		a := applicationApp.target()
		if code != 0 {
			a.prefs.Hotkey = false
			a.savePreferences()
			a.notice = "Quick Terminal shortcut unavailable"
			return
		}
		a.quickTerminal()
	})
}

//export rexFiles
func rexFiles(title, paths *C.char, x, y C.double) {
	name := C.GoString(title)
	text := quotePaths(strings.Split(C.GoString(paths), "\n"))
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

func nativeAppearance(value string) {
	if os.Getenv("KEEL_HEADLESS") == "1" {
		return
	}
	var mode C.int
	switch value {
	case "light":
		mode = 1
	case "dark":
		mode = 2
	}
	C.rexAppearance(mode)
}

func fixSettingsSize(width, height int) {
	if os.Getenv("KEEL_HEADLESS") != "1" {
		C.rexFixSettingsSize(C.int(width), C.int(height))
	}
}
func agentBadge(n int) { C.rexAgentFeedback(C.int(n)) }
func agentChime()      { C.rexAgentFeedback(-1) }
