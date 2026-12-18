//go:build !windows

package backend

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSSHStandIn(t *testing.T) {
	if filepath.Base(os.Args[0]) == "ssh" {
		// Simulate a remote full-screen app interrupted before mode cleanup.
		fmt.Print("\x1b[?1049h\x1b[?1000h\x1b[?1006h\x1b[?25lREMOTE_TUI")
		time.Sleep(time.Minute)
	}
}

func TestSSHDestinationSurvivesTitleChanges(t *testing.T) {
	// Run this test binary under an SSH process name.
	// No network or real SSH credentials are involved.
	dir := t.TempDir()
	exe := filepath.Join(dir, "ssh")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(exe, binary, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := newSession(dir, "/bin/sh", "-i")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	waitProgram := func(want string) Frame {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			s.refreshProgram()
			f := s.State()
			if f.Program == want {
				return f
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("program = %q, want %q, screen=%q", s.State().Program, want, s.plain())
		return Frame{}
	}
	s.text("./ssh -test.run=TestSSHStandIn buildhost\r", false)
	waitScreen(t, s, "REMOTE_TUI")
	f := waitProgram("ssh")
	if !f.Alt || !f.Mouse || f.CursorVisible {
		t.Fatal("remote modes lost during SSH")
	}
	if f.SSHHost != "buildhost" {
		t.Fatalf("destination = %q", f.SSHHost)
	}
	client := &session{}
	r := &remoteSession{owner: client}
	client.remote = r
	for _, title := range []string{"TRAE CLI", "ssh bogus", "Working"} {
		s.mu.Lock()
		s.emu.WriteString("\x1b]2;" + title + "\x07")
		s.mu.Unlock()
		f = s.State()
		if f.Title != title || f.SSHHost != "buildhost" {
			t.Fatalf("title=%q destination=%q", f.Title, f.SSHHost)
		}
		f.SSHHost = "" // legacy server
		r.apply(update{frame: f})
		if got := client.State().SSHHost; got != "buildhost" {
			t.Fatalf("legacy destination = %q", got)
		}
	}
	s.text("\x03", false)
	f = waitProgram("sh")
	if f.Alt || f.Mouse || !f.CursorVisible {
		t.Fatal("SSH exit left remote terminal modes active")
	}
	waitScreen(t, s, "buildhost")
	s.text("printf 'LOCAL_%s\\n' READY\r", false)
	waitScreen(t, s, "LOCAL_READY")
	r.apply(update{frame: f})
	if f.SSHHost != "" || client.State().SSHHost != "" {
		t.Fatal("destination survived SSH exit")
	}
}
