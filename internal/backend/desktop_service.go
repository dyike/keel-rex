package backend

import (
	"errors"
	"path/filepath"
	"slices"
	"sync/atomic"
)

// Earlier protocol-3 servers can still stream a terminal but cannot parse
// program reports. Keep them attached and move only new PTYs to a companion.
// Layout, settings, CLI and the desktop control socket stay in the parent.
const companionName = ".status-pty"

func WorkspaceDirectory(dir string) string {
	if filepath.Base(dir) == companionName {
		return filepath.Dir(dir)
	}
	return dir
}

type DesktopService struct {
	*Service
	companion      *Service
	usingCompanion atomic.Bool
}

func NewDesktopService(dir string) *DesktopService {
	return &DesktopService{Service: NewService(dir), companion: NewService(filepath.Join(dir, companionName))}
}
func (d *DesktopService) Ensure() error {
	if err := d.Service.Ensure(); err != nil || d.dir == "" {
		return err
	}
	if !d.usingCompanion.Load() {
		_, err := callServer(d.dir, rpcRequest{Op: "inventory"})
		if err == nil {
			// A previous UI may have started the companion before the parent was upgraded.
			if _, e := callServer(d.companion.dir, rpcRequest{Op: "hello"}); e != nil {
				return nil
			}
		} else if err.Error() != "session unavailable" {
			return err
		}
	}
	if err := d.companion.Ensure(); err != nil {
		return err
	}
	if _, err := callServer(d.companion.dir, rpcRequest{Op: "inventory"}); err != nil {
		return errors.New("update the configured Rex PTY server to support program status")
	}
	d.usingCompanion.Store(true)
	return nil
}
func (d *DesktopService) Open(id, cwd string) (Session, error) {
	if !d.usingCompanion.Load() {
		return d.Service.Open(id, cwd)
	}
	if id != "" {
		inv, err := callServer(d.companion.dir, rpcRequest{Op: "inventory"})
		if err != nil {
			return nil, err
		}
		if !slices.Contains(inv.IDs, id) {
			return d.Service.Open(id, cwd)
		}
	}
	return d.companion.Open(id, cwd)
}
func (d *DesktopService) OpenCommand(cwd string, args ...string) (Session, error) {
	if d.usingCompanion.Load() {
		return d.companion.OpenCommand(cwd, args...)
	}
	return d.Service.OpenCommand(cwd, args...)
}
func (d *DesktopService) LegacySessions() bool { return d.usingCompanion.Load() }
func (d *DesktopService) Shutdown() error {
	if d.dir != "" {
		if _, err := callServer(d.companion.dir, rpcRequest{Op: "hello"}); err == nil {
			if err = d.companion.Shutdown(); err != nil {
				return err
			}
		}
	}
	return d.Service.Shutdown()
}
