package agents

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// SSH profiles never store passwords or arbitrary command strings. OpenSSH
// handles host keys, authentication and aliases from the user's configuration.
type SSH struct{ Host, Forward, Session, Agent string }

var destination = regexp.MustCompile(`^([a-zA-Z0-9_][a-zA-Z0-9_.-]*@)?[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)
var tmuxName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,63}$`)

func (p SSH) Command() ([]string, error) {
	if !destination.MatchString(p.Host) {
		return nil, errors.New("use an SSH config alias or user@host")
	}
	args := []string{"ssh", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3", "-o", "ExitOnForwardFailure=yes"}
	if p.Forward != "" {
		ports := strings.Split(p.Forward, ":")
		if len(ports) != 2 {
			return nil, errors.New("expected localPort:remotePort")
		}
		for _, part := range ports {
			n, e := strconv.ParseUint(part, 10, 16)
			if e != nil || n == 0 {
				return nil, errors.New("invalid port")
			}
		}
		args = append(args, "-L", "127.0.0.1:"+ports[0]+":127.0.0.1:"+ports[1])
	}
	args = append(args, "-tt", "--", p.Host)
	if p.Agent != "" && p.Agent != "codex" && p.Agent != "claude" && p.Agent != "opencode" && p.Agent != "pi" {
		return nil, errors.New("unsupported remote agent")
	}
	if p.Session != "" {
		if !tmuxName.MatchString(p.Session) {
			return nil, errors.New("invalid tmux session name")
		}
		args = append(args, "tmux", "new-session", "-A", "-s", p.Session)
	}
	if p.Agent != "" {
		args = append(args, p.Agent)
	}
	return args, nil
}

// Run the matching CLI on a remote host over SSH. No local credentials,
// socket or agent environment are forwarded by the Rex protocol.
func remote(args []string) error {
	if len(args) < 2 || !destination.MatchString(args[0]) {
		return errors.New("usage: rex remote HOST COMMAND [ARGS]")
	}
	switch args[1] {
	case "ls", "session", "block", "capture", "focus", "split", "new-tab", "run", "send", "resume", "wait", "zoom", "equalize", "resize":
	default:
		return errors.New("unsupported remote operation")
	}
	var parts []string
	for _, v := range args[1:] {
		parts = append(parts, "'"+strings.ReplaceAll(v, "'", "'\\''")+"'")
	}
	cmd := exec.Command("ssh", "-T", "--", args[0], "rex "+strings.Join(parts, " "))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		return fmt.Errorf("remote Rex: %w", e)
	}
	return nil
}
