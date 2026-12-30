package backend

import (
	"bufio"
	"encoding/json"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

type remoteSession struct {
	dir, id                      string
	owner                        *session
	mu                           sync.Mutex
	queue                        []rpcRequest
	wake                         chan struct{}
	stop                         chan struct{}
	once                         sync.Once
	endOnce                      sync.Once
	scroll                       int
	watch                        net.Conn
	writeMu                      sync.Mutex
	identityAt                   time.Time
	identityPID                  int
	identityRaw, identityProgram string
}

// connectSession attaches to session id on the server in dir, creating one
// in cwd when id is empty. It returns once the first screen has arrived;
// updates then come as the screen changes.
func connectSession(dir, id, cwd string) (*session, error) {
	if id == "" {
		r, e := callServer(dir, rpcRequest{Op: "create", Dir: cwd})
		if e != nil {
			return nil, e
		}
		id = r.ID
	}
	conn, r, first, e := openWatch(dir, id, 0)
	if e != nil {
		return nil, e
	}
	s := &session{cwd: cwd, done: make(chan struct{})}
	remote := &remoteSession{dir: dir, id: id, owner: s, wake: make(chan struct{}, 1), stop: make(chan struct{}), watch: conn}
	s.remote = remote
	remote.apply(first)
	s.cols, s.rows = first.frame.Cols, first.frame.Rows
	go remote.read(r)
	go remote.run()
	return s, nil
}

func openWatch(dir, id string, scroll int) (net.Conn, *bufio.Reader, update, error) {
	conn, e := net.DialTimeout("unix", socketPath(dir), time.Second)
	if e != nil {
		return nil, nil, update{}, e
	}
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if e = json.NewEncoder(conn).Encode(rpcRequest{Op: "watch", ID: id, Scroll: scroll}); e != nil {
		conn.Close()
		return nil, nil, update{}, e
	}
	r := bufio.NewReaderSize(conn, 64<<10)
	var buf []byte
	first, e := readUpdate(r, &buf)
	if e != nil {
		conn.Close()
		if e.Error() == "EOF" || e.Error() == "unexpected EOF" {
			return nil, nil, update{}, errSessionUnavailable
		}
		return nil, nil, update{}, e
	}
	conn.SetDeadline(time.Time{})
	return conn, r, first, nil
}

var errSessionUnavailable = sessionError("session unavailable")

type sessionError string

func (e sessionError) Error() string { return string(e) }

func (r *remoteSession) enqueue(req rpcRequest) {
	r.mu.Lock()
	select {
	case <-r.stop:
		r.mu.Unlock()
		return
	default:
	}
	r.queue = append(r.queue, req)
	r.mu.Unlock()
	r.poke()
}

func (r *remoteSession) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// setScroll asks the server for the screen scrolled back lines.
func (r *remoteSession) setScroll(lines int) {
	r.mu.Lock()
	changed := r.scroll != lines
	r.scroll = lines
	r.mu.Unlock()
	if changed {
		r.poke()
	}
}

func (r *remoteSession) finish(end bool) {
	r.once.Do(func() {
		close(r.stop)
		r.writeMu.Lock()
		defer r.writeMu.Unlock()
		if r.watch != nil {
			r.watch.Close()
		}
	})
	if end {
		r.endOnce.Do(func() { go callServer(r.dir, rpcRequest{Op: "close", ID: r.id}) })
	}
}

// run sends the window's input and scroll position to the server.
func (r *remoteSession) run() {
	defer close(r.owner.done)
	sent := 0
	for {
		select {
		case <-r.stop:
			return
		case <-r.wake:
		}
		r.mu.Lock()
		queue := r.queue
		r.queue = nil
		scroll := r.scroll
		r.mu.Unlock()
		for _, req := range queue {
			req.ID = r.id
			_, e := callServer(r.dir, req)
			// Only retry failed dials. A lost response may already have executed.
			if serverAbsent(e) && r.recoverParser() {
				_, e = callServer(r.dir, req)
			}
			if e != nil {
				r.failed(e.Error())
				return
			}
		}
		if scroll != sent {
			r.writeMu.Lock()
			if r.watch == nil {
				r.writeMu.Unlock()
				continue
			}
			r.watch.SetWriteDeadline(time.Now().Add(3 * time.Second))
			e := json.NewEncoder(r.watch).Encode(rpcRequest{Scroll: scroll})
			if e != nil {
				r.watch.Close()
			}
			r.writeMu.Unlock()
			sent = scroll
		}
	}
}

// Concurrent panes share one restart. Only restart if the original PTY
// still exists: an intentional shutdown must never recreate a workspace.
var restartMu sync.Mutex

func (r *remoteSession) recoverParser() bool {
	if filepath.Base(r.dir) != terminalName {
		return false
	}
	select {
	case <-r.stop:
		return false
	case <-time.After(200 * time.Millisecond):
	}
	restartMu.Lock()
	defer restartMu.Unlock()
	select {
	case <-r.stop:
		return false
	default:
	}
	ids, err := keeperList(filepath.Dir(r.dir))
	if err != nil || !slices.Contains(ids, r.id) {
		return false
	}
	return ensureServer(r.dir) == nil
}

func (r *remoteSession) read(br *bufio.Reader) {
	var buf []byte
	for {
		u, err := readUpdate(br, &buf)
		if err == nil {
			r.apply(u)
			continue
		}
		if r.recoverParser() {
			r.mu.Lock()
			scroll := r.scroll
			r.mu.Unlock()
			conn, next, first, e := openWatch(r.dir, r.id, scroll)
			if e == nil {
				r.writeMu.Lock()
				select {
				case <-r.stop:
					r.writeMu.Unlock()
					conn.Close()
					return
				default:
				}
				r.watch.Close()
				r.watch = conn
				r.writeMu.Unlock()
				br = next
				r.apply(first)
				continue
			}
			err = e
		}
		select {
		case <-r.stop:
		default:
			r.failed(err.Error())
		}
		return
	}
}

// apply puts an update into the session: its state into frame, its rows into
// the grid, each changed row with a new version for the window to redraw.
func (r *remoteSession) apply(u update) {
	f := u.frame
	if runtimeProgramName(f.Program) && !f.Exited {
		if r.identityRaw != f.Program || r.identityPID != f.PID || time.Since(r.identityAt) >= 750*time.Millisecond {
			r.identityRaw, r.identityPID = f.Program, f.PID
			r.identityProgram = identifyRemoteCLI(f.PID, f.Program)
			r.identityAt = time.Now()
		}
		f.Program = r.identityProgram
	}
	s := r.owner
	// Older PTY services multiplexed the destination and OSC title in Title.
	// Recover the destination from the local process, never from remote text.
	if f.Program == "ssh" && f.SSHHost == "" && !f.Exited {
		s.mu.Lock()
		previous := s.frame
		s.mu.Unlock()
		if previous.Program == "ssh" && previous.PID == f.PID && !previous.Exited {
			f.SSHHost = previous.SSHHost
		} else {
			f.SSHHost = legacySSHHost(f.PID)
		}
	}
	s.mu.Lock()
	old := s.frame
	if old.ReportID == f.ReportID && f.ReportID != 0 && f.Reports == nil {
		f.Reports = old.Reports
	}
	if old.ImageID == f.ImageID && f.Images == nil {
		f.Images = old.Images
	}
	if f.Cols != old.Cols || f.Rows != old.Rows || len(s.grid) != f.Cols*f.Rows {
		s.grid = make([]uv.Cell, f.Cols*f.Rows)
		for i := range s.grid {
			s.grid[i] = uv.EmptyCell
		}
		s.rowVersions = make([]uint64, f.Rows)
		for y := range s.rowVersions {
			s.gridVersion++
			s.rowVersions[y] = s.gridVersion
		}
	}
	for _, row := range u.rows {
		if row.y < 0 || row.y >= f.Rows {
			continue
		}
		if e := decodeRow(row.cells, s.grid[row.y*f.Cols:(row.y+1)*f.Cols]); e != nil {
			continue
		}
		s.gridVersion++
		s.rowVersions[row.y] = s.gridVersion
	}
	changed := len(u.rows) > 0 || f.Revision != old.Revision || f.Title != old.Title || f.SSHHost != old.SSHHost || f.Program != old.Program || f.Exited != old.Exited || f.Bells != old.Bells || f.Scroll != old.Scroll || f.Cursor != old.Cursor || f.CursorVisible != old.CursorVisible || f.History != old.History || f.HistoryStart != old.HistoryStart || f.HistoryEpoch != old.HistoryEpoch || f.Alt != old.Alt
	s.frame = f
	s.cwd = f.Dir
	s.title = f.Title
	s.exited = f.Exited
	s.mouseTracking = f.Mouse
	s.lastOutput = f.LastOutput
	s.bells = f.Bells
	s.program = f.Program
	s.mu.Unlock()
	if changed {
		s.notify()
	}
}

func (r *remoteSession) failed(message string) {
	s := r.owner
	s.mu.Lock()
	if s.frame.Exited {
		s.mu.Unlock()
		r.finish(false)
		return
	}
	s.exited = true
	s.frame.Program = ""
	s.frame.Exited = true
	s.frame.Reports = nil
	s.frame.ReportID++
	s.frame.Revision++
	s.lost = "[Session connection lost: " + message + "]"
	s.gridVersion++
	for y := range s.rowVersions {
		s.rowVersions[y] = s.gridVersion
	}
	s.mu.Unlock()
	s.notify()
	// Publish the disconnected state before Done releases UI observers.
	r.finish(false)
}
