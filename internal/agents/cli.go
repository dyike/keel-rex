package agents

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/dyike/keel-rex/internal/backend"
)

const usage = `rex session list | new NAME | rename NAME | switch NAME | close --confirm
rex block close --confirm | resize left|right|up|down | zoom | equalize
rex new-window | detach | resume | reconnect
rex run [--wait] [--timeout 30s] 'command' | wait [--timeout 30s]
rex ssh [--agent codex|claude|opencode|pi] [--tmux NAME] [-L localPort:remotePort] HOST
rex remote HOST COMMAND [ARGS]
rex ls | session inspect | block inspect [-b ID]
rex split [--down] | new-tab | focus | capture [-b ID]
rex send -b ID [--enter] 'text'
rex status demo
rex status idle|working|blocked|done|error|clear [--id path] [--app name] [--kind permission|question|auth] [--message text] [--title text] [--progress 0..100]
rex skill setup|status|remove [--agent codex|claude|opencode|pi]
Pane commands accept -b ID, defaulting to REX_BLOCK. Inspect commands print JSON.`

type Request struct {
	SSH             SSH
	Confirm         bool
	Op, Block, Text string
	Down, Enter     bool
}
type Block struct {
	Exited                          bool
	ExitCode                        int
	Agent, Remote                   string
	ID, Session, Program, Directory string
	Window, Tab                     int
	Active                          bool
	Reports                         []backend.ProgramStatus
}
type Response struct {
	Truncated   bool
	Blocks      []Block
	Text, Error string
}

func CLI(args []string) error { return cli(args, Call) }
func cli(args []string, call func(string, Request) (Response, error)) error {
	dir, id := os.Getenv("REX_SERVER"), os.Getenv("REX_BLOCK")
	op := args[0]
	args = args[1:]
	switch op {
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "remote":
		return remote(args)
	case "hook":
		if dir == "" || id == "" || len(args) != 2 || !slices.Contains([]string{"codex", "claude"}, args[0]) {
			return nil
		}
		var input struct {
			SessionID string `json:"session_id"`
			Prompt    string `json:"prompt"`
		}
		_ = json.NewDecoder(io.LimitReader(os.Stdin, 2<<20)).Decode(&input)
		event := args[1]
		body := map[string]string{"SessionStart": "idle", "UserPromptSubmit": "working", "PermissionRequest": "blocked:kind=permission", "PostToolUse": "working", "Stop": "done", "StopFailure": "error", "SessionEnd": "clear"}[event]
		if body == "" {
			return nil
		}
		if event == "SessionStart" {
			fmt.Println(`{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"Inside Rex Keel. Use the rex skill for terminal workspace actions when requested."}}`)
		}
		// Fail open when the desktop is offline. No authorization decision is returned.
		title := ""
		var settings struct{ DisableTaskNames bool }
		if event == "UserPromptSubmit" {
			if data, err := backend.NewSettingsStore(backend.WorkspaceDirectory(dir)).Load(); err == nil {
				_ = json.Unmarshal(data, &settings)
			}
		}
		if event == "UserPromptSubmit" && !settings.DisableTaskNames {
			words := strings.Fields(input.Prompt)
			if len(words) > 0 {
				r := []rune(strings.Join(words, " "))
				title = string(r[:min(len(r), 28)])
			}
		}
		_ = backend.HookStatus(dir, id, "app="+args[0]+":state="+body, args[0], input.SessionID, title)
		return nil
	case "skill":
		if len(args) < 1 {
			return errors.New(usage)
		}
		action := args[0]
		args = args[1:]
		var names []string
		for len(args) > 0 {
			if len(args) < 2 || args[0] != "--agent" || !slices.Contains(Names, args[1]) {
				return errors.New(usage)
			}
			names = append(names, args[1])
			args = args[2:]
		}
		if len(names) == 0 {
			for _, n := range Names {
				if action != "setup" || Detected(n) {
					names = append(names, n)
				}
			}
		}
		if len(names) == 0 {
			return errors.New("no agents detected, specify --agent")
		}
		for _, name := range names {
			state, e := Configure(name, action)
			if e != nil {
				return fmt.Errorf("%s: %w", name, e)
			}
			fmt.Println(name, state)
		}
		return nil
	case "status":
		if len(args) == 1 && args[0] == "demo" {
			for _, sample := range []struct{ state, detail string }{
				{"idle", "Ready"}, {"working:progress=42", "Building"}, {"blocked:kind=permission", "Approval required"}, {"error", "Test failed"}, {"done", "Retry succeeded"},
			} {
				msg := base64.StdEncoding.EncodeToString([]byte(sample.detail))
				fmt.Printf("\033]7501;app=demo:id=rex-demo:state=%s:msg=%s\007%s\n", sample.state, msg, sample.detail)
				time.Sleep(2 * time.Second)
			}
			fmt.Print("\033]7501;state=clear:id=rex-demo\007")
			return nil
		}
		if len(args) == 0 {
			return errors.New(usage)
		}
		fields := []string{"state=" + args[0]}
		if strings.ContainsAny(args[0], ":=") {
			return errors.New(usage)
		}
		for args = args[1:]; len(args) > 0; args = args[2:] {
			if len(args) < 2 {
				return errors.New(usage)
			}
			key, value := strings.TrimPrefix(args[0], "--"), args[1]
			switch key {
			case "message", "msg", "title":
				if key == "message" {
					key = "msg"
				}
				value = base64.StdEncoding.EncodeToString([]byte(value))
			case "id", "app", "progress", "kind":
				if strings.ContainsAny(value, ":=") {
					return errors.New(usage)
				}
			default:
				return errors.New(usage)
			}
			fields = append(fields, key+"="+value)
		}
		return backend.ReportStatus(dir, id, strings.Join(fields, ":"))
	case "session", "block":
		if len(args) == 0 {
			return errors.New(usage)
		}
		if args[0] != "inspect" {
			op += "-" + args[0]
		}
		args = args[1:]
		if op == "session-list" {
			op = "ls"
		}
		switch op {
		case "session", "block", "ls", "session-new", "session-switch", "session-close", "session-rename", "block-close":
		default:
			return errors.New(usage)
		}
	case "ssh", "reconnect", "resume", "run", "wait", "resize", "zoom", "equalize", "detach", "new-window", "ls", "capture", "send", "focus", "new-tab", "split":
	default:
		return errors.New(usage)
	}
	r := Request{Op: op, Block: id}
	flags := flag.NewFlagSet("rex "+op, flag.ContinueOnError)
	flags.StringVar(&r.Block, "b", id, "block ID")
	flags.Bool("json", true, "JSON output")
	timeout := 30 * time.Second
	wait := op == "wait"
	if op == "run" || wait {
		flags.DurationVar(&timeout, "timeout", timeout, "maximum wait")
		flags.BoolVar(&wait, "wait", wait, "wait for exit")
	}
	if op == "ssh" {
		flags.StringVar(&r.SSH.Agent, "agent", "", "agent")
		flags.StringVar(&r.SSH.Session, "tmux", "", "persistent tmux session")
		flags.StringVar(&r.SSH.Forward, "L", "", "loopback port pair")
	}
	if op == "session-close" || op == "block-close" {
		flags.BoolVar(&r.Confirm, "confirm", false, "end processes")
	}
	if op == "split" {
		flags.BoolVar(&r.Down, "down", false, "split below")
	}
	if op == "send" {
		flags.BoolVar(&r.Enter, "enter", false, "press return")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	switch op {
	case "ssh", "run", "session-new", "session-switch", "session-rename", "send", "resize":
		if flags.NArg() != 1 || flags.Arg(0) == "" {
			return errors.New(usage)
		}
		r.Text = flags.Arg(0)
		if op == "ssh" {
			r.SSH.Host = r.Text
		}
	default:
		if flags.NArg() != 0 {
			return errors.New(usage)
		}
	}
	if timeout <= 0 {
		return errors.New("timeout must be positive")
	}
	if op == "wait" {
		r.Op = "result"
	}
	if dir == "" {
		dir = backend.StateDirectory()
	}
	res, e := call(dir, r)
	if e != nil {
		return e
	}
	if wait {
		if len(res.Blocks) != 1 {
			return errors.New("no process")
		}
		id := res.Blocks[0].ID
		deadline := time.Now().Add(timeout)
		for op == "run" || !res.Blocks[0].Exited {
			if time.Now().After(deadline) {
				return fmt.Errorf("timeout, inspect block %s", id)
			}
			time.Sleep(100 * time.Millisecond)
			res, e = call(dir, Request{Op: "result", Block: id})
			if e != nil {
				return e
			}
			if len(res.Blocks) != 1 {
				return errors.New("block disappeared")
			}
			if res.Blocks[0].Exited {
				break
			}
		}
		out, truncated, err := backend.CommandOutput(dir, id)
		if err != nil {
			return err
		}
		res.Text, res.Truncated = out, truncated
		return json.NewEncoder(os.Stdout).Encode(res)
	}
	if op == "capture" {
		fmt.Println(res.Text)
		return nil
	}
	return json.NewEncoder(os.Stdout).Encode(res.Blocks)
}
func Call(dir string, r Request) (Response, error) {
	var res Response
	conn, e := net.DialTimeout("unix", backend.ControlPath(backend.WorkspaceDirectory(dir)), time.Second)
	if e != nil {
		return res, fmt.Errorf("Rex workspace unavailable: %w", e)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(6 * time.Second))
	if e = json.NewEncoder(conn).Encode(r); e != nil {
		return res, e
	}

	if e = json.NewDecoder(conn).Decode(&res); e != nil {
		return res, e
	}
	if res.Error != "" {
		return res, errors.New(res.Error)
	}
	return res, nil
}
