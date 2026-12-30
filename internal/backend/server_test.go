package backend

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test binary can also act as a detached session service, exercising the
// same launcher and RPC handshake as go run rather than an in-process stub.
func TestMain(m *testing.M) {
	server := flag.Bool("server", false, "Run test session service")
	dir := flag.String("state-dir", "", "Test session data directory")
	keeper := flag.Bool("pty-keeper", false, "Run test PTY keeper")
	flag.Parse()
	if *keeper {
		if err := RunKeeper(*dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *server {
		var err error
		if build := os.Getenv("REX_TEST_PARSER_BUILD"); build != "" {
			err = runSessionServerBuild(*dir, build)
		} else {
			err = runSessionServer(*dir)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestLegacyServerRequiresExplicitShutdown(t *testing.T) {
	dir := t.TempDir()
	listener, err := net.Listen("unix", socketPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ops := make(chan string, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			var req rpcRequest
			if json.NewDecoder(conn).Decode(&req) == nil {
				ops <- req.Op
				response := rpcResponse{Version: serverProtocol - 1, PID: 12345}
				if req.Op == "shutdown" {
					response = rpcResponse{}
				}
				json.NewEncoder(conn).Encode(response)
			}
			conn.Close()
		}
	}()
	t.Cleanup(func() { listener.Close(); <-done })
	err = ensureServer(dir)
	if err == nil {
		t.Fatal("connected to incompatible server")
	}
	for _, want := range []string{fmt.Sprintf("server %d, client %d", serverProtocol-1, serverProtocol), "PID 12345", "-end-sessions -state-dir " + shellQuote(dir), "clear the saved workspace", "separate -state-dir"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
	if op := <-ops; op != "hello" {
		t.Fatalf("startup sent %q", op)
	}
	select {
	case op := <-ops:
		t.Fatalf("startup unexpectedly sent %q", op)
	default:
	}
	if err := endSessionServer(dir); err != nil {
		t.Fatal(err)
	}
	if op := <-ops; op != "shutdown" {
		t.Fatalf("explicit shutdown sent %q", op)
	}
}

func TestEnsureServerAcceptsCurrentProtocol(t *testing.T) {
	if err := ensureServer(testServer(t)); err != nil {
		t.Fatal(err)
	}
}

func testServer(t *testing.T) string {
	t.Helper()
	build, err := runningBuild()
	if err != nil {
		t.Fatal(err)
	}
	return testServerBuild(t, t.TempDir(), build)
}
func testServerBuild(t *testing.T, dir, build string) string {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- runSessionServerBuild(dir, build) }()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if _, e := callServer(dir, rpcRequest{Op: "hello"}); e == nil {
			t.Cleanup(func() {
				callServer(dir, rpcRequest{Op: "shutdown"})
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Error("server did not stop")
				}
			})
			return dir
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("server startup timed out")
	return ""
}
func TestSessionServiceReattachAndAlternateScreen(t *testing.T) {
	dir := testServer(t)
	cwd := t.TempDir()
	result, e := callServer(dir, rpcRequest{Op: "create", Dir: cwd, Command: []string{"/bin/zsh", "-f"}})
	if e != nil {
		t.Fatal(e)
	}
	s, e := connectSession(dir, result.ID, cwd)
	if e != nil {
		t.Fatal(e)
	}
	s.text("export REX_REATTACH=retained; printf '%s_%s\\n' SERVICE READY\r", false)
	waitScreen(t, s, "SERVICE_READY")
	first := s.snapshot(0, 0)
	s.detach()
	<-s.done
	other, e := connectSession(dir, result.ID, cwd)
	if e != nil {
		t.Fatal(e)
	}
	defer other.detach()
	if got := other.snapshot(0, 0).PID; got != first.PID {
		t.Fatal("reattach created a new shell")
	}
	other.text("printf 'ENV:%s\\n' $REX_REATTACH\r", false)
	waitScreen(t, other, "ENV:retained")
	other.text("printf '\\033[?1049h\\033[2JALT_REATTACH'; read -k 1; printf '\\033[?1049l'\r", false)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && !other.snapshot(0, 0).Alt; {
		time.Sleep(20 * time.Millisecond)
	}
	if !other.snapshot(0, 0).Alt {
		t.Fatal("alternate screen was not retained")
	}
	other.detach()
	<-other.done
	third, e := connectSession(dir, result.ID, cwd)
	if e != nil {
		t.Fatal(e)
	}
	defer third.detach()
	if !third.snapshot(0, 0).Alt || !strings.Contains(third.plain(), "ALT_REATTACH") {
		t.Fatal("alternate screen lost on attach")
	}
	third.text("x", false)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if !third.snapshot(0, 0).Alt {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("alternate screen did not restore")
}
func TestDetachedViewCanStillEndItsSession(t *testing.T) {
	dir := testServer(t)
	s, e := connectSession(dir, "", t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	id := s.remote.id
	s.detach()
	<-s.done
	if _, e = callServer(dir, rpcRequest{Op: "frame", ID: id}); e != nil {
		t.Fatal("detaching ended the session")
	}
	s.close()
	s.close()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		if _, e = callServer(dir, rpcRequest{Op: "frame", ID: id}); e != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("explicit closure after detaching leaked its session")
}

func TestHeadlessPTYCommands(t *testing.T) {
	dir := testServer(t)
	s := NewService(dir)
	rows, _, err := s.Manage("run", "", "printf 'command-result'; exit 6", false)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	id := rows[0].ID
	for i := 0; i < 100; i++ {
		rows, _, err = s.Manage("ls", "", "", false)
		if err != nil || len(rows) != 1 || rows[0].ID != id {
			t.Fatal(rows, err)
		}
		if rows[0].State.Exited {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	out, truncated, e := CommandOutput(dir, id)
	if rows[0].State.ExitCode != 6 || e != nil || truncated || out != "command-result" {
		t.Fatal(rows[0].State.ExitCode, out, e)
	}
	if _, _, e = s.Manage("block-close", id, "", false); e != nil {
		t.Fatal(e)
	}
	if rows, _, e = s.Manage("ls", "", "", false); e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
}

// A protocol-3 daemon predating the inventory/status API must keep ownership
// of its PTYs, while the desktop creates and restores status-aware ones.
func TestDesktopServiceWithLegacyDaemon(t *testing.T) {
	dir := t.TempDir()
	listener, err := net.Listen("unix", socketPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			var req rpcRequest
			json.NewDecoder(c).Decode(&req)
			r := rpcResponse{Version: serverProtocol}
			if req.Op != "hello" {
				r.Error = "session unavailable"
			}
			json.NewEncoder(c).Encode(r)
			c.Close()
		}
	}()
	t.Setenv("KEEL_REX_SERVER", "")
	d := NewDesktopService(dir)
	defer endSessionServer(filepath.Join(dir, terminalName))
	companion := NewService(filepath.Join(dir, companionName))
	done := make(chan error, 1)
	go func() { done <- companion.Run() }()
	for i := 0; i < 100; i++ {
		if _, err = callServer(companion.dir, rpcRequest{Op: "hello"}); err == nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { companion.Shutdown(); <-done }()
	if err = d.Ensure(); err != nil || !d.LegacySessions() {
		t.Fatal(err)
	}
	s, err := d.OpenCommand(dir, "/bin/sh", "-c", `printf '\033]7501;state=working:progress=41\007ready'; read line`)
	if err != nil {
		t.Fatal(err)
	}
	waitScreen(t, s.(*session), "ready")
	id := s.ID()
	s.Detach()
	again, err := d.Open(id, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	f := again.State()
	if len(f.Reports) != 1 || f.Reports[0].Progress != 41 {
		t.Fatal(f.Reports)
	}
	if _, e := callServer(dir, rpcRequest{Op: "hello"}); e != nil {
		t.Fatal("legacy daemon stopped")
	}
}
