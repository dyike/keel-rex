package ui

import (
	"iter"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// AppKit work must never wait for the main queue while holding Keel's frame lock.
var mainQueue = sync.OnceValue(func() func(objc.Block) {
	queue, err := purego.Dlsym(purego.RTLD_DEFAULT, "_dispatch_main_q")
	if err != nil {
		panic(err)
	}
	var async func(uintptr, objc.Block)
	purego.RegisterLibFunc(&async, purego.RTLD_DEFAULT, "dispatch_async")
	return func(b objc.Block) { async(queue, b) }
})

func onMain(fn func()) {
	b := objc.NewBlock(func(_ objc.Block) {
		pool := send(class("NSAutoreleasePool"), "new")
		defer send(pool, "drain")
		fn()
	})
	defer b.Release()
	mainQueue()(b)
}

type nsPoint struct{ X, Y float64 }
type nsSize struct{ Width, Height float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func send(id objc.ID, selector string, args ...any) objc.ID {
	return id.Send(objc.RegisterName(selector), args...)
}
func ns(s string) objc.ID { return send(class("NSString"), "stringWithUTF8String:", s) }
func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return objc.Send[string](s, objc.RegisterName("UTF8String"))
}
func nsApp() objc.ID { return send(class("NSApplication"), "sharedApplication") }
func objects(array objc.ID) iter.Seq[objc.ID] {
	return func(yield func(objc.ID) bool) {
		for i := range send(array, "count") {
			if !yield(send(array, "objectAtIndex:", i)) {
				return
			}
		}
	}
}
func nativeWindow(title string) objc.ID {
	for w := range objects(send(nsApp(), "windows")) {
		if goString(send(w, "title")) == title {
			return w
		}
	}
	return 0
}
