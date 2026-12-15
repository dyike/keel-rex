package ui

import (
	"sync"

	"github.com/dyike/keel/ui/core"
	"github.com/ebitengine/purego/objc"
)

// Each popup owns its target until AppKit returns from menu tracking.
var menuTarget = sync.OnceValue(func() objc.ID {
	c, err := objc.RegisterClass("RexMenuTarget", objc.GetClass("NSMenuItem"), nil, nil, []objc.MethodDef{
		{Cmd: objc.RegisterName("rexChoose:"), Fn: func(self objc.ID, _ objc.SEL, item objc.ID) { send(self, "setTag:", send(item, "tag")) }},
	})
	if err != nil {
		panic(err)
	}
	return objc.ID(c)
})

func buildMenu(items []string, target objc.ID) objc.ID {
	menu := send(send(class("NSMenu"), "alloc"), "initWithTitle:", ns(""))
	for i, label := range items {
		item := send(menu, "addItemWithTitle:action:keyEquivalent:", ns(label), objc.RegisterName("rexChoose:"), ns(""))
		send(item, "setTag:", i)
		send(item, "setTarget:", target)
		var symbol string
		switch label {
		case "Rename Session…":
			symbol = "pencil"
		case "Close Session…":
			symbol = "trash"
		}
		if symbol != "" && send(class("NSImage"), "respondsToSelector:", objc.RegisterName("imageWithSystemSymbolName:accessibilityDescription:")) != 0 {
			send(item, "setImage:", send(class("NSImage"), "imageWithSystemSymbolName:accessibilityDescription:", ns(symbol), 0))
		}
	}
	return menu
}

func nativeMenu(items []string, fn func(int)) bool {
	onMain(func() {
		target := send(menuTarget(), "new")
		defer send(target, "release")
		send(target, "setTag:", -1)
		menu := buildMenu(items, target)
		defer send(menu, "release")
		location := objc.Send[nsPoint](class("NSEvent"), objc.RegisterName("mouseLocation"))
		send(menu, "popUpMenuPositioningItem:atLocation:inView:", 0, location, 0)
		if i := int(send(target, "tag")); i >= 0 && i < len(items) {
			go core.Update(func() { fn(i) })
		}
	})
	return true
}
