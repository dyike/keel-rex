package backend

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A resume record contains data only. Never replay a shell command or restore
// permission flags from terminal output. Revalidate after loading the layout.
type Resume struct {
	Agent, ID, Dir string
	PID            int
}

var agentID = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$")

func (r Resume) Command() []string {
	if !agentID.MatchString(r.ID) || !filepath.IsAbs(r.Dir) || !utf8.ValidString(r.Dir) || strings.IndexFunc(r.Dir, unicode.IsControl) >= 0 {
		return nil
	}
	switch r.Agent {
	case "codex":
		return []string{"codex", "resume", r.ID}
	case "claude":
		return []string{"claude", "--resume", r.ID}
	case "opencode":
		return []string{"opencode", "--session", r.ID}
	}
	return nil
}
func (s *session) installResume() {
	var key [32]byte
	rand.Read(key[:])
	s.token = hex.EncodeToString(key[:])
	s.emu.RegisterOscHandler(7577, func(data []byte) bool {
		s.resumeReport(strings.TrimPrefix(string(data), "7577;"), time.Now())
		return true
	})
}
func (s *session) resumeReport(body string, now time.Time) {
	if len(body) > 8192 || s.token == "" {
		return
	}
	raw, mac, ok := strings.Cut(body, ":mac=")
	digest := sha256.Sum256([]byte(raw + ":" + s.token))
	if !ok || subtle.ConstantTimeCompare([]byte(mac), []byte(hex.EncodeToString(digest[:]))) != 1 {
		return
	}
	fields := map[string]string{}
	valid := true
	for _, pair := range strings.Split(raw, ":") {
		k, v, ok := strings.Cut(pair, "=")
		if _, dup := fields[k]; dup || !ok || !pairKey.MatchString(k) || !pairValue.MatchString(v) {
			valid = false
			continue
		}
		fields[k] = v
	}
	stamp, e := strconv.ParseInt(fields["time"], 10, 64)
	if e != nil || stamp <= 0 || stamp < now.Unix()-60 || stamp > now.Unix()+60 || strconv.FormatInt(stamp, 10) != fields["time"] {
		return
	}
	pid, e := strconv.Atoi(fields["pid"])
	if e != nil || pid <= 0 || strconv.Itoa(pid) != fields["pid"] {
		return
	}
	if s.resume != nil && s.resume.PID == pid {
		s.resume = nil
	}
	if !valid {
		return
	}
	if _, clear := fields["clear"]; clear {
		return
	}
	if s.master != nil && pid != s.cmd.Process.Pid && pid != s.master.ForegroundPID() {
		return
	}
	if need, ok := fields["need"]; ok {
		for _, k := range strings.Split(need, ",") {
			switch k {
			case "argv", "cwd", "pid", "time", "clear", "need", "mac":
			default:
				return
			}
		}
	}
	dir := s.cwd
	if v, ok := fields["cwd"]; ok {
		dir, ok = decodeField(v, 4096)
		if !ok {
			return
		}
	}
	args := strings.Split(fields["argv"], ",")
	if len(args) != 3 {
		return
	}
	for i, v := range args {
		arg, ok := decodeField(v, 4096)
		if !ok {
			return
		}
		args[i] = arg
	}
	if strings.ContainsAny(args[0], "/\\") && !filepath.IsAbs(args[0]) {
		return
	}
	r := Resume{filepath.Base(args[0]), args[2], dir, pid}
	cmd := r.Command()
	if cmd == nil || cmd[1] != args[1] {
		return
	}
	s.resume = &r
}

// Hooks have no controlling tty on some clients. Use the pane's authenticated
// service connection instead of printing escape sequences to hook stdout.
func HookStatus(dir, id, body, agent, sessionID, title string) error {
	_, e := callServer(dir, rpcRequest{Op: "hook", ID: id, Text: body, Kind: agent, AgentID: sessionID, Task: title, Token: os.Getenv("OSC7577_TOKEN")})
	return e
}
func (s *session) hook(req rpcRequest, p ProgramStatus) error {
	if s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(req.Token)) != 1 || p.App != req.Kind {
		return errors.New("invalid hook context")
	}
	if p.State == "clear" {
		if s.resume != nil && s.resume.ID != req.AgentID {
			return errors.New("stale hook")
		}
		s.resume = nil
		s.task = ""
		return nil
	}
	r := Resume{Agent: req.Kind, ID: req.AgentID, Dir: s.cwd}
	if r.Command() != nil {
		if s.resume == nil || s.resume.ID != r.ID {
			s.task = ""
		}
		s.resume = &r
		if s.task == "" && len(req.Task) <= 128 && strings.IndexFunc(req.Task, unicode.IsControl) < 0 {
			s.task = req.Task
		}
	}
	return nil
}
