package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Protocol 3 predates build reporting and supported one companion daemon.
const companionName = ".status-pty"
const generationPrefix = ".pty-"

func generationName(name string) bool {
	hash, ok := strings.CutPrefix(name, generationPrefix)
	if !ok || len(hash) != 16 {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

func WorkspaceDirectory(dir string) string {
	if name := filepath.Base(dir); name == terminalName || name == companionName || generationName(name) {
		return filepath.Dir(dir)
	}
	return dir
}

// Package versions can stay unchanged across local rebuilds. Read the image
// once at server startup, before an updater can replace it on disk.
func imageBuild(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)[:8]), nil
}

var runningBuild = sync.OnceValues(func() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return imageBuild(path)
})

func serverDirs(root string) []string {
	dirs := []string{filepath.Join(root, terminalName), root, filepath.Join(root, companionName)}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() && generationName(e.Name()) {
			dirs = append(dirs, filepath.Join(root, e.Name()))
		}
	}
	return dirs
}

func serverAbsent(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

type desktopRoutes struct {
	current *Service
	older   []string
}

type DesktopService struct {
	*Service
	routes atomic.Pointer[desktopRoutes]
}

func NewDesktopService(dir string) *DesktopService {
	return &DesktopService{Service: NewService(dir)}
}

func (d *DesktopService) Ensure() error {
	if d.dir == "" {
		return nil
	}
	var build string
	var err error
	if exe := os.Getenv("KEEL_REX_SERVER"); exe != "" {
		path, e := exec.LookPath(exe)
		if e != nil {
			return e
		}
		build, err = imageBuild(path)
	} else {
		build, err = runningBuild()
	}
	if err != nil {
		return err
	}
	var routes desktopRoutes
	live := map[string]rpcResponse{}
	for _, dir := range serverDirs(d.dir) {
		hello, e := callServer(dir, rpcRequest{Op: "hello"})
		if e != nil {
			if serverAbsent(e) {
				continue
			}
			return e
		}
		if e = checkServerProtocol(dir, hello); e != nil {
			return e
		}
		live[dir] = hello
	}
	dir := filepath.Join(d.dir, terminalName)
	routes.current = NewService(dir)
	if old, ok := live[dir]; ok && old.Build != build {
		if !old.Managed {
			return fmt.Errorf("unmanaged service in %s", dir)
		}
		// Start the replacement before letting it request the old socket.
		if err = launchBackend(dir, "-server"); err != nil {
			return err
		}
		for deadline := time.Now().Add(8 * time.Second); ; {
			hello, e := callServer(dir, rpcRequest{Op: "hello"})
			if e == nil && hello.Build == build {
				break
			}
			if time.Now().After(deadline) {
				return errors.New("terminal service replacement did not become ready")
			}
			time.Sleep(30 * time.Millisecond)
		}
	} else if err = routes.current.Ensure(); err != nil {
		return err
	}
	hello, err := callServer(dir, rpcRequest{Op: "hello"})
	if err != nil {
		return err
	}
	if !hello.Managed || hello.Build != build || hello.Draining {
		return fmt.Errorf("terminal service build %q is not accepting sessions for %s", hello.Build, build)
	}
	// Never retire an owner until its replacement is reachable. Pre-upgrade
	// daemons lack drain support; shutdown would destroy their PTYs and layout.
	for dir, hello := range live {
		if dir == routes.current.dir {
			continue
		}
		routes.older = append(routes.older, dir)
		if hello.Build != "" && !hello.Draining {
			if _, e := callServer(dir, rpcRequest{Op: "drain", Text: hello.Build}); e != nil {
				return e
			}
		}
	}
	d.routes.Store(&routes)
	return nil
}

func (d *DesktopService) active() *Service {
	if r := d.routes.Load(); r != nil {
		return r.current
	}
	return d.Service
}

func (d *DesktopService) Open(id, cwd string) (Session, error) {
	r := d.routes.Load()
	if id == "" || r == nil || len(r.older) == 0 {
		return d.active().Open(id, cwd)
	}
	for _, dir := range append([]string{r.current.dir}, r.older...) {
		inv, err := callServer(dir, rpcRequest{Op: "inventory"})
		if err == nil && slices.Contains(inv.IDs, id) {
			return connectSession(dir, id, cwd)
		}
		if err != nil && err.Error() == "session unavailable" {
			// Early protocol-3 servers can watch IDs but have no inventory.
			if s, e := connectSession(dir, id, cwd); e == nil {
				return s, nil
			}
		}
	}
	return nil, errSessionUnavailable
}

func (d *DesktopService) OpenCommand(cwd string, args ...string) (Session, error) {
	return d.active().OpenCommand(cwd, args...)
}

func (d *DesktopService) LegacySessions() bool {
	r := d.routes.Load()
	return r != nil && len(r.older) > 0
}

// Keep layout independent of any one generation's lifetime.
func (d *DesktopService) LoadLayout() (json.RawMessage, error) {
	if d.dir == "" {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(d.dir, "layout.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return data, err
}

func (d *DesktopService) SaveLayout(data json.RawMessage) error {
	if d.dir == "" || len(data) == 0 || string(data) == "null" {
		return nil
	}
	if !json.Valid(data) {
		return errors.New("invalid layout")
	}
	return atomicJSON(filepath.Join(d.dir, "layout.json"), data)
}

func (d *DesktopService) Status(sessions []Session, started time.Time) HostStatus {
	status := d.active().Status(sessions, started)
	if r := d.routes.Load(); r != nil {
		for _, dir := range r.older {
			old := readHostStatus(dir, nil, started)
			if !old.Connected {
				continue
			}
			status.Older++
			if !status.WindowOnly && !old.WindowOnly {
				status.Open += old.Open
				status.Running += old.Running
			}
			status.WindowOnly = status.WindowOnly || old.WindowOnly
		}
	}
	if status.WindowOnly && status.Connected {
		window := readHostStatus("", sessions, started)
		status.Open, status.Running = window.Open, window.Running
	}
	return status
}

func (d *DesktopService) Shutdown() error {
	if d.dir == "" {
		return nil
	}
	stopped := false
	for _, dir := range serverDirs(d.dir) {
		if err := endSessionServer(dir); err != nil {
			if serverAbsent(err) {
				continue
			}
			return err
		}
		stopped = true
	}
	if err := stopKeeper(d.dir); err == nil {
		stopped = true
	} else if !serverAbsent(err) {
		return err
	}
	if !stopped {
		return nil
	}
	return d.SaveLayout(json.RawMessage("{}"))
}
