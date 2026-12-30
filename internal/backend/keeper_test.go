package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestKeeperReattach(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, terminalName)
	go RunKeeper(root)
	for deadline := time.Now().Add(3 * time.Second); ; {
		if _, err := keeperList(root); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("keeper startup")
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer stopKeeper(root)
	opts := SessionOptions{Directory: root, Command: []string{"/bin/sh", "-c", `printf '\033[?1049h\033[?1000hready\033]52;c;b2xk\007'; read x; echo "after:$x"; read y`}, blockID: "test", serverDir: dir, managed: true}
	s, err := newSessionWithOptions(opts)
	if err != nil {
		t.Fatal(err)
	}
	waitScreen(t, s, "ready")
	s.Resize(100, 30)
	pid := s.State().PID
	s.master.Close() // lose the parser, not the PTY
	<-s.done
	restored, err := newSessionWithOptions(SessionOptions{serverDir: dir, blockID: "test", managed: true, restore: true})
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	f := restored.State()
	if f.PID != pid || !f.Alt || !f.Mouse || f.Cols != 100 || f.Rows != 30 {
		t.Fatalf("restored %+v", f)
	}
	if restored.clipboardOffer != "" {
		t.Fatal("historical clipboard replay")
	}
	restored.SendText("same-shell\r", false)
	waitScreen(t, restored, "after:same-shell")
}

func TestParserCrashReconnect(t *testing.T) {
	t.Setenv("KEEL_REX_SERVER", "")
	root := t.TempDir()
	d := NewDesktopService(root)
	defer d.Shutdown()
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	s, err := d.OpenCommand(root, "/bin/sh", "-c", "echo ready; read x; echo recovered:$x; read y")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Detach()
	waitScreen(t, s.(*session), "ready")
	pid := s.State().PID
	status := d.Status(nil, time.Now())
	if status.KeeperPID <= 1 || status.KeeperPID == status.PID {
		t.Fatal("missing separate keeper")
	}
	if status.PID <= 1 || status.PID == os.Getpid() {
		t.Fatal("expected isolated parser")
	}
	parser, err := os.FindProcess(status.PID)
	if err != nil {
		t.Fatal(err)
	}
	if err := parser.Kill(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(8 * time.Second); ; {
		after := d.Status(nil, time.Now())
		if after.PID != status.PID && after.Open == 1 {
			if after.KeeperPID != status.KeeperPID {
				t.Fatal("keeper replaced")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("parser did not recover: %+v", after)
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.SendText("ok\r", false)
	waitScreen(t, s.(*session), "recovered:ok")
	if s.State().PID != pid {
		t.Fatal("shell replaced")
	}
}

func TestParserReplacementLaunchFailure(t *testing.T) {
	t.Setenv("KEEL_REX_SERVER", "")
	root := t.TempDir()
	d := NewDesktopService(root)
	defer d.Shutdown()
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	before := d.Status(nil, time.Now())
	invalid := filepath.Join(root, "invalid")
	if err := os.WriteFile(invalid, []byte("invalid executable"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KEEL_REX_SERVER", invalid)
	if err := d.Ensure(); err == nil {
		t.Fatal("invalid executable accepted")
	}
	if after := d.Status(nil, time.Now()); after.PID != before.PID {
		t.Fatal("failed launch stopped working service")
	}
}

func TestKeeperBoundedReplay(t *testing.T) {
	p := &keptPTY{wake: make(chan struct{}, 1)}
	p.appendEvent(KeeperEvent{Cols: 132, Rows: 40})
	for i := 0; i < 300; i++ {
		p.appendEvent(KeeperEvent{Data: make([]byte, 32768)})
	}
	if p.size > journalLimit || p.base == 0 {
		t.Fatal("journal unbounded")
	}
	k := keeper{sessions: map[string]*keptPTY{"a": p}}
	var batch KeeperBatch
	if err := k.Attach("a", &batch); err != nil {
		t.Fatal(err)
	}
	if batch.Events[0].Cols != 132 || batch.Events[0].Rows != 40 {
		t.Fatal("lost terminal dimensions on journal eviction")
	}
}
