package backend

import (
	"errors"
	"net"
	"net/rpc"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// The keeper owns child processes and raw PTYs only. Its private socket and
// interface stay stable across terminal service builds.
const terminalName = ".terminal"
const journalLimit = 8 << 20

func keeperDir(root string) string { return filepath.Join(root, ".pty-keeper") }

type KeeperStart struct {
	ID, Dir, Path, Token string
	Args, Env            []string
	Capture              bool
}
type KeeperInfo struct {
	PID              int
	Dir, Path, Token string
	Capture          bool
}
type KeeperEvent struct {
	Data       []byte
	Cols, Rows int
	Clear      bool
}
type KeeperRequest struct {
	ID     string
	Offset uint64
	Event  KeeperEvent
}
type KeeperInventory struct {
	PID int
	IDs []string
}

type KeeperBatch struct {
	Output    []byte
	Truncated bool
	Info      KeeperInfo
	Events    []KeeperEvent
	Next      uint64
	Exit      bool
	Code      int
	Message   string
}

type keptPTY struct {
	mu          sync.Mutex
	master      terminalPTY
	info        KeeperInfo
	events      []KeeperEvent
	initialSize KeeperEvent
	output      []byte
	truncated   bool
	delivered   uint64
	lastRead    time.Time
	progress    chan struct{}
	base        uint64
	size        int
	wake        chan struct{}
	done        chan struct{}
	code        int
	message     string
}

func (p *keptPTY) appendEvent(e KeeperEvent) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.info.Capture && len(e.Data) > 0 {
		n := min(len(e.Data), (1<<20)-len(p.output))
		p.output = append(p.output, e.Data[:n]...)
		p.truncated = p.truncated || n < len(e.Data)
	}
	p.events = append(p.events, e)
	p.size += len(e.Data) + 64
	for p.size > journalLimit {
		// Apply backpressure to a fast writer while the parser is consuming
		// data. A detached/crashed parser must not stall the PTY indefinitely.
		if len(e.Data) > 0 && p.base >= p.delivered && time.Since(p.lastRead) < 2*time.Second {
			p.mu.Unlock()
			select {
			case <-p.progress:
			case <-time.After(2 * time.Second):
			}
			p.mu.Lock()
			continue
		}
		if p.events[0].Cols > 0 {
			p.initialSize = p.events[0]
		}
		p.size -= len(p.events[0].Data) + 64
		p.events[0] = KeeperEvent{}
		p.events = p.events[1:]
		p.base++
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *keptPTY) read() {
	buf := make([]byte, 32<<10)
	for {
		n, err := p.master.Read(buf)
		if n > 0 {
			p.appendEvent(KeeperEvent{Data: append([]byte(nil), buf[:n]...)})
		}
		if err != nil {
			break
		}
	}
	err := p.master.Wait()
	p.master.Close()
	if err != nil {
		p.code = -1
		if ee, ok := err.(*exec.ExitError); ok {
			p.code = ee.ExitCode()
		}
		p.message = err.Error()
	}
	close(p.done)
}

func (p *keptPTY) end() {
	select {
	case <-p.done:
		return
	default:
	}
	p.master.Hangup()
	p.master.Close()
	select {
	case <-p.done:
	case <-time.After(time.Second):
		p.master.Kill()
	}
}

type keeper struct {
	mu       sync.Mutex
	sessions map[string]*keptPTY
	stopping bool
	stopped  bool
}

func (k *keeper) List(_ int, inventory *KeeperInventory) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	inventory.PID = os.Getpid()
	for id := range k.sessions {
		inventory.IDs = append(inventory.IDs, id)
	}
	return nil
}

func (k *keeper) Start(req KeeperStart, out *KeeperInfo) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.stopping || k.sessions[req.ID] != nil {
		return errors.New("cannot start duplicate or stopping PTY")
	}
	cmd := &exec.Cmd{Path: req.Path, Args: req.Args, Dir: req.Dir, Env: req.Env}
	m, err := startTerminal(cmd, 80, 24)
	if err != nil {
		return err
	}
	*out = KeeperInfo{PID: cmd.Process.Pid, Dir: req.Dir, Path: req.Path, Token: req.Token, Capture: req.Capture}
	p := &keptPTY{lastRead: time.Now(), progress: make(chan struct{}, 1), info: *out, master: m, wake: make(chan struct{}, 1), done: make(chan struct{})}
	k.sessions[req.ID] = p
	go p.read()
	return nil
}

func (k *keeper) lookup(id string) *keptPTY {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.sessions[id]
}

func (p *keptPTY) advance(next uint64) {
	p.delivered = next
	p.lastRead = time.Now()
	select {
	case p.progress <- struct{}{}:
	default:
	}
}

// Attach returns a consistent replay boundary. Data arriving during replay
// stays in the journal and is read starting at Next.
func (k *keeper) Attach(id string, out *KeeperBatch) error {
	p := k.lookup(id)
	if p == nil {
		return errSessionUnavailable
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out.Info = p.info
	out.Output = append([]byte(nil), p.output...)
	out.Truncated = p.truncated
	if p.initialSize.Cols > 0 {
		out.Events = append(out.Events, p.initialSize)
	}
	out.Events = append(out.Events, p.events...)
	out.Next = p.base + uint64(len(p.events))
	p.advance(out.Next)
	return nil
}
func (k *keeper) Read(req KeeperRequest, out *KeeperBatch) error {
	p := k.lookup(req.ID)
	if p == nil {
		return errSessionUnavailable
	}
	for {
		p.mu.Lock()
		next := p.base + uint64(len(p.events))
		if req.Offset < next {
			events := p.events[max(req.Offset, p.base)-p.base:]
			size := 0
			for _, e := range events {
				out.Next++
				if len(e.Data) > 0 {
					out.Events = append(out.Events, e)
					size += len(e.Data)
				}
				if size >= 256<<10 {
					break
				}
			}
			out.Next += max(req.Offset, p.base)
			p.advance(out.Next)
			p.mu.Unlock()
			return nil
		}
		select {
		case <-p.done:
			out.Exit, out.Code, out.Message = true, p.code, p.message
			p.mu.Unlock()
			return nil
		default:
		}
		p.mu.Unlock()
		select {
		case <-p.wake:
		case <-p.done:
		case <-time.After(3 * time.Second):
			out.Next = req.Offset
			return nil
		}
	}
}

func (k *keeper) Input(req KeeperRequest, _ *int) error {
	p := k.lookup(req.ID)
	if p == nil {
		return errSessionUnavailable
	}
	e := req.Event
	if e.Cols > 0 || e.Clear {
		p.appendEvent(e)
		if e.Clear {
			return nil
		}
		return p.master.Resize(e.Cols, e.Rows)
	}
	_, err := p.master.Write(e.Data)
	return err
}
func (k *keeper) Foreground(id string, pid *int) error {
	p := k.lookup(id)
	if p == nil {
		return errSessionUnavailable
	}
	*pid = p.master.ForegroundPID()
	return nil
}
func (k *keeper) End(id string, _ *int) error {
	k.mu.Lock()
	p := k.sessions[id]
	delete(k.sessions, id)
	k.mu.Unlock()
	if p != nil {
		p.end()
	}
	return nil
}
func (k *keeper) Stop(_ int, _ *int) error {
	k.mu.Lock()
	k.stopping = true
	sessions := k.sessions
	k.sessions = nil
	k.mu.Unlock()
	var wg sync.WaitGroup
	for _, p := range sessions {
		wg.Go(p.end)
	}
	wg.Wait()
	k.mu.Lock()
	k.stopped = true
	k.mu.Unlock()
	return nil
}

// RunKeeper runs in a detached process. Losing a parser connection never
// sends a signal to a terminal. Only End and Stop terminate processes.
func RunKeeper(root string) error {
	return withServerSocket(keeperDir(root), func(l net.Listener) error {
		k := &keeper{sessions: map[string]*keptPTY{}}
		server := rpc.NewServer()
		if err := server.RegisterName("PTY", k); err != nil {
			return err
		}
		notifySessionServerReady()
		for {
			c, err := l.Accept()
			if err != nil {
				return nil
			}
			go func() {
				server.ServeConn(c)
				k.mu.Lock()
				if k.stopped {
					l.Close()
				}
				k.mu.Unlock()
			}()
		}
	})
}
