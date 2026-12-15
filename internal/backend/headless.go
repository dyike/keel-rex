package backend

import (
	"errors"
	"os"
	"sort"
)

// ManagedPTY is a session owned by the standalone service. Desktop layout and
// the display server are deliberately absent from this interface.
type ManagedPTY struct {
	ID    string
	State Frame
}

func (s *Service) Manage(op, id, text string, enter bool) ([]ManagedPTY, string, error) {
	var rows []ManagedPTY
	var output string
	var ids []string
	if op == "ls" {
		r, e := callServer(s.dir, rpcRequest{Op: "inventory"})
		if e != nil {
			return nil, "", e
		}
		ids = r.IDs
		sort.Strings(ids)
	} else {
		if id == "" && op != "run" && op != "new-tab" {
			return nil, "", errors.New("specify -b ID from rex ls")
		}
		switch op {
		case "run", "new-tab":
			dir, e := os.Getwd()
			if e != nil {
				return nil, "", e
			}
			if id != "" {
				r, e := callServer(s.dir, rpcRequest{Op: "info", ID: id})
				if e != nil {
					return nil, "", e
				}
				dir = r.Frame.Dir
			}
			req := rpcRequest{Op: "create", Dir: dir}
			if op == "run" {
				req.Command = []string{"/bin/sh", "-lc", text}
				req.Capture = true
			}
			r, e := callServer(s.dir, req)
			if e != nil {
				return nil, "", e
			}
			id = r.ID
		case "block-close":
			_, e := callServer(s.dir, rpcRequest{Op: "close", ID: id})
			return nil, "", e
		case "send":
			if _, e := callServer(s.dir, rpcRequest{Op: "text", ID: id, Text: text, Paste: true}); e != nil {
				return nil, "", e
			}
			if enter {
				if _, e := callServer(s.dir, rpcRequest{Op: "text", ID: id, Text: "\r"}); e != nil {
					return nil, "", e
				}
			}
		case "capture":
			r, e := callServer(s.dir, rpcRequest{Op: "plain", ID: id})
			if e != nil {
				return nil, "", e
			}
			output = r.Text
		case "block", "result":
		default:
			return nil, "", errors.New("this operation requires the desktop workspace")
		}
		ids = []string{id}
	}
	for _, id := range ids {
		r, e := callServer(s.dir, rpcRequest{Op: "info", ID: id})
		if e != nil {
			return nil, "", e
		}
		if r.Frame == nil {
			return nil, "", errors.New("update the remote PTY service")
		}
		rows = append(rows, ManagedPTY{id, *r.Frame})
	}
	return rows, output, nil
}
