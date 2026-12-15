//go:build darwin && cgo && keelnativeqa

package ui

// int rexSessionMenuWidth(void);
// int rexCheckLights(void);
import "C"

import (
	"fmt"
	"github.com/dyike/keel/ui/core"
	"time"
)

func init() {
	checkAppearanceGeometry = func() {
		width := C.rexSessionMenuWidth()
		fmt.Printf("AppKit session menu width %d pt\n", int(width))
		if width <= 0 || width >= 240 {
			panic("unexpected session menu width")
		}
		for _, mode := range []string{"dark", "light", "dark", "light"} {
			core.Update(func() { applicationApp.setAppearance(mode) })
			for range 32 {
				if C.rexCheckLights() < 1 {
					panic("title bar moved while changing appearance")
				}
				time.Sleep(6 * time.Millisecond)
			}
		}
		fmt.Println("Native traffic lights stayed in position across 128 samples")
	}
}
