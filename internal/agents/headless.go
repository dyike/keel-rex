package agents

import (
	"errors"
	"github.com/dyike/keel-rex/internal/backend"
)

// ServerCLI is the SSH entry point on hosts without a graphical desktop.
func ServerCLI(args []string) error { return cli(args, headless) }
func headless(dir string, r Request) (Response, error) {
	res := Response{Blocks: []Block{}}
	if r.Op == "block-close" && !r.Confirm {
		return res, errors.New("pass --confirm to end the remote process")
	}
	service := backend.NewService(dir)
	if r.Op == "run" || r.Op == "new-tab" || r.Op == "ls" {
		if e := service.Ensure(); e != nil {
			return res, e
		}
	}
	rows, out, err := service.Manage(r.Op, r.Block, r.Text, r.Enter)
	if err != nil {
		return res, err
	}
	res.Text = out
	for _, row := range rows {
		f := row.State
		b := Block{ID: row.ID, Program: f.Program, Directory: f.Dir, Exited: f.Exited, ExitCode: f.ExitCode, Reports: f.Reports}
		if f.Resume != nil {
			b.Agent = f.Resume.Agent
		}
		res.Blocks = append(res.Blocks, b)
	}
	return res, nil
}
