package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/dyike/keel-rex/internal/agents"
	"github.com/dyike/keel-rex/internal/backend"
	"github.com/dyike/keel/ui/core"
)

func linkCLI(dir string) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	bin := filepath.Join(dir, "bin")
	if e = os.MkdirAll(bin, 0700); e != nil {
		return e
	}
	path := filepath.Join(bin, "rex")
	old, e := os.Readlink(path)
	if os.IsNotExist(e) {
		return os.Symlink(exe, path)
	}
	if e != nil || old == exe {
		return e
	}
	// Only replace a launcher for the same application after relocation.
	if filepath.Base(old) != filepath.Base(exe) {
		return fmt.Errorf("another launcher exists at %s", path)
	}
	tmp, e := os.MkdirTemp(bin, ".update-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	link := filepath.Join(tmp, "rex")
	if e = os.Symlink(exe, link); e != nil {
		return e
	}
	return os.Rename(link, path)
}

func (a *app) listenControl(dir string) (net.Listener, error) {
	path := backend.ControlPath(dir)
	if info, e := os.Lstat(path); e == nil && info.Mode()&os.ModeSocket != 0 {
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			conn.Close()
			return nil, errors.New("another window owns workspace control")
		}
		if errors.Is(err, syscall.ECONNREFUSED) {
			if e = os.Remove(path); e != nil {
				return nil, e
			}
		}
	}
	ln, e := net.Listen("unix", path)
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(path, 0600); e != nil {
		ln.Close()
		return nil, e
	}
	go func() {
		for {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			go a.serveControl(c)
		}
	}()
	return ln, nil
}
func (a *app) serveControl(c net.Conn) {
	defer c.Close()
	deadline := time.Now().Add(5 * time.Second)
	c.SetDeadline(deadline)
	var req agents.Request
	if json.NewDecoder(io.LimitReader(c, 1<<20)).Decode(&req) != nil {
		return
	}
	result := make(chan agents.Response, 1)
	core.Update(func() {
		if time.Now().Before(deadline) {
			result <- a.control(req)
		}
	})
	select {
	case res := <-result:
		json.NewEncoder(c).Encode(res)
	case <-time.After(time.Until(deadline)):
	}
}
func (a *app) control(req agents.Request) agents.Response {
	var refs []paneRef
	var target paneRef
	a.terminals(func(r paneRef) {
		if r.win.closed {
			return
		}
		refs = append(refs, r)
		if req.Block != "" && r.p.term.session.ID() == req.Block {
			target = r
		}
	})
	res := agents.Response{Blocks: []agents.Block{}}
	describe := func(r paneRef) {
		s := r.p.term.session
		f := s.State()
		row := agents.Block{Exited: f.Exited, ExitCode: f.ExitCode, ID: s.ID(), Session: r.group, Tab: r.index + 1, Directory: f.Dir, Program: f.Program, Active: r.win.focused == r.p, Reports: f.Reports}
		if r.p.ssh != nil {
			row.Remote = r.p.ssh.Host
		}
		if rec := r.p.record(); rec != nil {
			row.Agent = rec.Agent
		}
		for i, b := range a.sessionWindows() {
			if b == r.win {
				row.Window = i + 1
			}
		}
		res.Blocks = append(res.Blocks, row)
	}
	if req.Op == "ls" {
		for _, r := range refs {
			describe(r)
		}
		return res
	}
	if req.Op == "session-switch" {
		for _, ref := range refs {
			if ref.group == req.Text {
				ref.win.switchSession(ref.group)
				if ref.win.window != nil {
					ref.win.window.Raise()
				}
				for _, r := range refs {
					if r.win == ref.win && r.group == ref.group {
						describe(r)
					}
				}
				return res
			}
		}
		return agents.Response{Error: "session not found"}
	}
	if target.p == nil {
		return agents.Response{Error: "choose an existing pane with -b ID (rex ls)"}
	}
	s := target.p.term.session
	b := target.win
	fail := func(msg string) agents.Response { return agents.Response{Error: msg} }
	current := func(b *app) agents.Response {
		if b.focused == nil || b.focused.term == nil {
			return fail("no focused terminal")
		}
		describe(paneRef{b, b.currentSession().name, b.active, b.focused})
		return res
	}
	switch req.Op {
	case "session-new", "session-rename":
		name := strings.TrimSpace(req.Text)
		if name == "" || len(name) > 128 || strings.IndexFunc(name, unicode.IsControl) >= 0 || b.hasSession(name) {
			return fail("invalid or duplicate session name")
		}
		target.reveal()
		if req.Op == "session-new" {
			b.createSession(name)
		} else {
			b.sessionName = name
			b.named = true
		}
		return current(b)
	case "session-close", "block-close":
		if !req.Confirm {
			return fail("pass --confirm to end processes")
		}
		target.reveal()
		if req.Op == "session-close" {
			b.requestCloseSession()
			run := b.confirmAction
			b.closeOverlay()
			run()
		} else {
			b.closePane(target.p)
		}
		return res
	case "zoom", "resize", "equalize":
		target.reveal()
		switch req.Op {
		case "zoom":
			b.tabs[b.active].zoom = !b.tabs[b.active].zoom
		case "equalize":
			b.equalize()
		case "resize":
			switch req.Text {
			case "left":
				b.resizeDivider(-1, 0)
			case "right":
				b.resizeDivider(1, 0)
			case "up":
				b.resizeDivider(0, -1)
			case "down":
				b.resizeDivider(0, 1)
			default:
				return fail("expected left, right, up or down")
			}
		}
	case "new-window", "detach":
		target.reveal()
		if b.desktop == nil {
			return fail("no desktop")
		}
		if req.Op == "detach" {
			b.detachTab(b.tabs[b.active])
		} else {
			b.newWindow()
		}
		return current(b.desktop.windows[len(b.desktop.windows)-1])
	case "run", "ssh":
		var profile *agents.SSH
		args := []string{"/bin/sh", "-lc", req.Text}
		if req.Op == "ssh" {
			profile = &req.SSH
			var err error
			args, err = profile.Command()
			if err != nil {
				return fail(err.Error())
			}
		}
		target.reveal()
		if err := b.commandTab(s.Directory(), args, profile, nil); err != nil {
			return fail(err.Error())
		}
		return current(b)
	case "resume", "reconnect":
		target.reveal()
		if err := b.recoverPane(target.p, req.Op == "reconnect"); err != nil {
			return fail(err.Error())
		}
		return current(b)
	case "session":
		for _, r := range refs {
			if r.group == target.group && r.win == target.win {
				describe(r)
			}
		}
		return res
	case "block", "result":
	case "capture":
		res.Text = s.Plain()
	case "send":
		if s.State().Exited {
			return agents.Response{Error: "pane exited"}
		}
		s.SendText(req.Text, true)
		if req.Enter {
			s.SendText("\r", false)
		}
	case "focus":
		target.reveal()
	case "split", "new-tab":
		target.reveal()
		b := target.win
		if req.Op == "split" {
			b.split(!req.Down)
		} else {
			b.newTabAt(s.Directory())
		}
		if b.focused == nil || b.focused.term == nil || b.focused == target.p {
			return agents.Response{Error: "could not open pane"}
		}
		target = paneRef{b, b.currentSession().name, b.active, b.focused}
	default:
		return agents.Response{Error: "unsupported command"}
	}
	describe(target)
	return res
}
