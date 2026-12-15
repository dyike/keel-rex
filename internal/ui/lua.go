package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

type luaCommand struct {
	title, key string
	fn         *lua.LFunction
}
type extension struct {
	vm        *lua.LState
	commands  []luaCommand
	listeners map[string][]*lua.LFunction
	active    *app
}

func (x *extension) limited(run func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	x.vm.SetContext(ctx)
	defer x.vm.RemoveContext()
	return run()
}
func loadExtension(path string) (*extension, error) {
	data, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if len(data) > 256<<10 {
		return nil, errors.New("init.lua exceeds 256 KiB")
	}
	l := lua.NewState(lua.Options{SkipOpenLibs: true})
	x := &extension{vm: l, listeners: map[string][]*lua.LFunction{}}
	for _, open := range []lua.LGFunction{lua.OpenBase, lua.OpenString, lua.OpenTable, lua.OpenMath} {
		open(l)
		l.SetTop(0)
	}
	for _, name := range []string{"dofile", "loadfile", "load", "loadstring", "collectgarbage", "print"} {
		l.SetGlobal(name, lua.LNil)
	}
	api := l.NewTable()
	l.SetGlobal("rex", api)
	l.SetFuncs(api, map[string]lua.LGFunction{
		"command": func(l *lua.LState) int {
			title := strings.TrimSpace(l.CheckString(1))
			if x.active != nil || title == "" || len(title) > 96 || len(x.commands) >= 64 {
				l.RaiseError("invalid command registration")
			}
			for _, c := range x.commands {
				if title == c.title {
					l.RaiseError("duplicate command %s", title)
				}
			}
			x.commands = append(x.commands, luaCommand{title, l.CheckString(2), l.CheckFunction(3)})
			return 0
		},
		"on": func(l *lua.LState) int {
			event := l.CheckString(1)
			if x.active != nil || (event != "status" && event != "startup" && event != "focus") || len(x.listeners[event]) >= 16 {
				l.RaiseError("invalid event registration")
			}
			x.listeners[event] = append(x.listeners[event], l.CheckFunction(2))
			return 0
		},
		"notify": func(l *lua.LState) int {
			if x.active == nil {
				l.RaiseError("notify requires a callback")
			}
			x.active.notice = l.CheckString(1)
			return 0
		},
		"action": func(l *lua.LState) int {
			if x.active == nil {
				l.RaiseError("action requires a callback")
			}
			id := l.CheckString(1)
			switch id {
			case "activity", "sessions", "sidebar", "split-right", "split-down", "new-tab", "new-window", "zoom", "equalize", "next-tab", "previous-tab", "settings":
				x.active.runCommand(id)
			default:
				l.RaiseError("unsupported action %s", id)
			}
			return 0
		},
	})
	if e = x.limited(func() error { return l.DoString(string(data)) }); e != nil {
		l.Close()
		return nil, e
	}
	return x, nil
}
func (x *extension) call(a *app, fn *lua.LFunction, block, state string) {
	if x.active != nil {
		return
	}
	x.active = a
	defer func() { x.active = nil }()
	t := x.vm.NewTable()
	t.RawSetString("block", lua.LString(block))
	t.RawSetString("state", lua.LString(state))
	t.RawSetString("session", lua.LString(a.currentSession().name))
	err := x.limited(func() error { return x.vm.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, t) })
	if err != nil {
		a.notice = err.Error()
	}
}
func (a *app) event(name string, p *pane, state string) {
	if a.desktop == nil || a.desktop.ext == nil {
		return
	}
	x := a.desktop.ext
	block := ""
	if p != nil && p.term != nil {
		block = p.term.session.ID()
	}
	for _, fn := range x.listeners[name] {
		x.call(a, fn, block, state)
	}
}
func (a *app) reloadLua() {
	if a.desktop == nil || len(a.desktop.windows) == 0 {
		return
	}
	root := a.desktop.windows[0]
	if root.dataDir == "" {
		return
	}
	x, err := loadExtension(filepath.Join(root.dataDir, "init.lua"))
	if err != nil {
		a.notice = fmt.Sprintf("init.lua: %v", err)
		return
	}
	old := a.desktop.ext
	a.desktop.ext = x
	if x != nil {
		// Validate against built-ins and the other extension commands without
		// modifying the user's saved bindings.
		check := *a
		check.prefs.Keys = make(map[string]string)
		for id, v := range a.prefs.Keys {
			check.prefs.Keys[id] = v
		}
		for _, c := range x.commands {
			id := "lua:" + c.title
			key := c.key
			if v := check.prefs.Keys[id]; v != "" {
				key = v
			}
			if key == "" {
				continue
			}
			if e := check.bindShortcut(id, key); e != nil {
				a.desktop.ext = old
				x.vm.Close()
				a.notice = "init.lua: " + e.Error()
				return
			}
		}
	}
	if old != nil {
		old.vm.Close()
	}
	a.event("startup", a.focused, "")
}
