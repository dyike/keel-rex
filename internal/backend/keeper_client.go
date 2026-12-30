package backend

import (
	"errors"
	"io"
	"net"
	"net/rpc"
	"os"
	"time"
)

func dialKeeper(root string) (*rpc.Client, error) {
	conn, err := net.DialTimeout("unix", socketPath(keeperDir(root)), time.Second)
	if err != nil {
		return nil, err
	}
	return rpc.NewClient(conn), nil
}
func keeperCall(root, method string, arg, reply any) error {
	c, err := dialKeeper(root)
	if err != nil {
		return err
	}
	defer c.Close()
	call := c.Go("PTY."+method, arg, reply, nil)
	select {
	case <-call.Done:
		return call.Error
	case <-time.After(5 * time.Second):
		return errors.New("PTY keeper timeout")
	}
}
func keeperList(root string) ([]string, error) {
	var list KeeperInventory
	err := keeperCall(root, "List", 0, &list)
	return list.IDs, err
}
func stopKeeper(root string) error { return keeperCall(root, "Stop", 0, new(int)) }

type keeperTerminal struct {
	client   *rpc.Client
	root, id string
	offset   uint64
	pending  []byte
	code     int
	err      error
}

func (s *session) attachKeeper(opt *SessionOptions) (terminalPTY, error) {
	root := WorkspaceDirectory(opt.serverDir)
	client, err := dialKeeper(root)
	if err != nil {
		return nil, err
	}
	m := &keeperTerminal{client: client, root: root, id: opt.blockID}
	var info KeeperInfo
	if opt.restore {
		var replay KeeperBatch
		err = client.Call("PTY.Attach", m.id, &replay)
		if err == nil {
			info = replay.Info
			m.offset = replay.Next
			opt.capture = info.Capture
			s.cwd, s.token, s.cmd.Path = info.Dir, info.Token, info.Path
			s.title = programName(info.Path)
			s.program = s.title
			s.output, s.truncated = replay.Output, replay.Truncated
			s.replay(replay.Events)
		}
	} else {
		cmd := s.cmd
		err = client.Call("PTY.Start", KeeperStart{ID: m.id, Path: cmd.Path, Dir: cmd.Dir, Args: cmd.Args, Env: cmd.Environ(), Token: s.token, Capture: opt.capture}, &info)
	}
	if err != nil {
		client.Close()
		return nil, err
	}
	// The parser uses the child identity for foreground inspection only.
	s.cmd.Process = &os.Process{Pid: info.PID}
	return m, nil
}

// Historical device queries must never send replies to the live shell.
// A zero-length pipe write marks the end of the synchronous replay.
func (s *session) replay(events []KeeperEvent) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			if n, err := s.emu.Read(buf); err != nil || n == 0 {
				return
			}
		}
	}()
	for _, e := range events {
		switch {
		case e.Clear:
			s.emu.WriteString("\x1b[3J\x1b[2J\x1b[H")
		case e.Cols > 0:
			s.cols, s.rows = e.Cols, e.Rows
			s.emu.Resize(e.Cols, e.Rows)
		default:
			s.emu.Write(e.Data)
		}
	}
	s.emu.InputPipe().Write(nil)
	<-done
	s.resetClipboard()
	s.bells = 0
}
func (m *keeperTerminal) Read(b []byte) (int, error) {
	for len(m.pending) == 0 {
		var batch KeeperBatch
		if err := m.client.Call("PTY.Read", KeeperRequest{ID: m.id, Offset: m.offset}, &batch); err != nil {
			m.err = err
			return 0, err
		}
		if batch.Exit {
			m.code = batch.Code
			if batch.Message != "" {
				m.err = errors.New(batch.Message)
			}
			return 0, io.EOF
		}
		m.offset = batch.Next
		for _, e := range batch.Events {
			m.pending = append(m.pending, e.Data...)
		}
	}
	n := copy(b, m.pending)
	m.pending = m.pending[n:]
	return n, nil
}
func (m *keeperTerminal) input(e KeeperEvent) error {
	return m.client.Call("PTY.Input", KeeperRequest{ID: m.id, Event: e}, new(int))
}
func (m *keeperTerminal) Write(b []byte) (int, error) {
	if err := m.input(KeeperEvent{Data: b}); err != nil {
		return 0, err
	}
	return len(b), nil
}
func (m *keeperTerminal) Resize(cols, rows int) error {
	return m.input(KeeperEvent{Cols: cols, Rows: rows})
}
func (m *keeperTerminal) ForegroundPID() int {
	var pid int
	m.client.Call("PTY.Foreground", m.id, &pid)
	return pid
}
func (m *keeperTerminal) Wait() error  { return m.err }
func (m *keeperTerminal) Close() error { return m.client.Close() }
func (m *keeperTerminal) Hangup()      { keeperCall(m.root, "End", m.id, new(int)) }
func (m *keeperTerminal) Kill()        { m.Hangup() }

func ensureKeeper(root string) ([]string, error) {
	ids, err := keeperList(root)
	if !serverAbsent(err) {
		return ids, err
	}
	if err = launchBackend(root, "-pty-keeper"); err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		ids, err = keeperList(root)
		if !serverAbsent(err) {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	return ids, err
}
