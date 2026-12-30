package backend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDesktopUpgradeKeepsSessionsAndLayout(t *testing.T) {
	t.Setenv("KEEL_REX_SERVER", "")
	root := testServerBuild(t, t.TempDir(), "1111222233334444")
	old := NewService(root)
	s, err := old.OpenCommand(root, "/bin/sh", "-c", "echo ready; read line; echo continued; read more")
	if err != nil {
		t.Fatal(err)
	}
	id := s.ID()
	waitScreen(t, s.(*session), "ready")
	s.Detach()
	const layout = `{"version":1,"tabs":[]}`
	if err = old.SaveLayout(json.RawMessage(layout)); err != nil {
		t.Fatal(err)
	}
	d := NewDesktopService(root)
	build, err := runningBuild()
	if err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(root, terminalName)
	defer endSessionServer(next)
	if err = d.Ensure(); err != nil {
		t.Fatal(err)
	}
	if !d.LegacySessions() || WorkspaceDirectory(next) != root {
		t.Fatal("not using two generations")
	}
	restored, err := d.Open(id, root)
	if err != nil {
		t.Fatal(err)
	}
	restored.SendText("test\r", false)
	waitScreen(t, restored.(*session), "continued")
	fresh, err := d.OpenCommand(root, "/bin/sh", "-c", "echo fresh; read line")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if fresh.(*session).remote.dir != next {
		t.Fatal("new terminal on old server")
	}
	waitScreen(t, fresh.(*session), "fresh")
	status := d.Status(nil, time.Now())
	if status.Open != 2 || status.Build != build || status.Older != 1 {
		t.Fatalf("status %+v", status)
	}
	if _, err = old.Open("", root); err == nil {
		t.Fatal("retiring server accepted new PTY")
	}
	defer restored.Detach()
	restored.SendText("exit\r", false)
	for deadline := time.Now().Add(5 * time.Second); ; {
		if _, err = callServer(root, rpcRequest{Op: "hello"}); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("old server remained after final close")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !restored.State().Exited {
		t.Fatal("missing final exit frame")
	}
	if got, err := d.LoadLayout(); err != nil || string(got) != layout {
		t.Fatalf("layout %s: %v", got, err)
	}
	if err = d.SaveLayout(json.RawMessage(`{"version":2}`)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "layout.json")); string(got) != `{"version":2}` {
		t.Fatal(string(got))
	}
	d2 := NewDesktopService(root)
	if err = d2.Ensure(); err != nil || d2.LegacySessions() {
		t.Fatalf("reopen after drain: %v", err)
	}
	again, err := d2.Open(fresh.ID(), root)
	if err != nil {
		t.Fatal(err)
	}
	again.Detach()
}

func TestDesktopFailedUpgradeLeavesOwnerAvailable(t *testing.T) {
	t.Setenv("KEEL_REX_SERVER", "")
	root := testServerBuild(t, t.TempDir(), "1111222233334444")
	// The replacement cannot start because its state path is occupied.
	if err := os.WriteFile(filepath.Join(root, terminalName), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := NewDesktopService(root).Ensure(); err == nil {
		t.Fatal("unexpected replacement accepted")
	}
	hello, err := callServer(root, rpcRequest{Op: "hello"})
	if err != nil || hello.Draining {
		t.Fatalf("original server unavailable after failed upgrade: %+v %v", hello, err)
	}
}

func TestDesktopShutdownWithoutServerPreservesLayout(t *testing.T) {
	d := NewDesktopService(t.TempDir())
	const layout = `{"version":1}`
	if err := d.SaveLayout(json.RawMessage(layout)); err != nil {
		t.Fatal(err)
	}
	if err := d.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if data, err := d.LoadLayout(); err != nil || string(data) != layout {
		t.Fatalf("layout %s: %v", data, err)
	}
}

func TestDesktopReplacesParserAndRetainsPTY(t *testing.T) {
	t.Setenv("KEEL_REX_SERVER", "")
	root := t.TempDir()
	d := NewDesktopService(root)
	defer d.Shutdown()
	previous := NewService(filepath.Join(root, terminalName))
	t.Setenv("REX_TEST_PARSER_BUILD", "previous")
	if err := previous.Ensure(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REX_TEST_PARSER_BUILD", "")
	s, err := previous.OpenCommand(root, "/bin/sh", "-c", `echo ready; read line; printf '\033]52;c;bmV3\007continued'; read more`)
	if err != nil {
		t.Fatal(err)
	}
	waitScreen(t, s.(*session), "ready")
	pid, id := s.State().PID, s.ID()
	s.Detach()
	before := previous.Status(nil, time.Now())
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	after := d.Status(nil, time.Now())
	if after.PID == before.PID || after.KeeperPID != before.KeeperPID || after.KeeperPID == 0 || after.Older != 0 || after.Open != 1 {
		t.Fatalf("handoff before %+v after %+v", before, after)
	}
	restored, err := d.Open(id, root)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Detach()
	if restored.State().PID != pid {
		t.Fatal("child replaced")
	}
	restored.SendText("continue\r", false)
	waitScreen(t, restored.(*session), "continued")
	if got, err := restored.Copy(Selection{OSC52: true}); err != nil || got != "new" {
		t.Fatalf("OSC52 %q %v", got, err)
	}
	if err := d.Shutdown(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-restored.Done():
	case <-time.After(4 * time.Second):
		t.Fatal("watch did not finish")
	}
	if _, err := keeperList(root); !serverAbsent(err) {
		t.Fatalf("keeper survived explicit shutdown: %v", err)
	}
}
