//go:build !windows

package backend

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// A throttled query keeps process inspection off the UI thread. The server
// watches the PTY's foreground process group, not commands guessed from input.
func (s *session) refreshProgram() {
	s.mu.Lock()
	if s.closed || s.exited || time.Since(s.processChecked) < 750*time.Millisecond {
		s.mu.Unlock()
		return
	}
	s.processChecked = time.Now()
	pid := s.cmd.Process.Pid
	master := s.master
	sshPID, sshHost := s.sshPID, s.sshHost
	s.mu.Unlock()
	fg := master.ForegroundPID()
	if fg <= 0 {
		if sshPID != 0 {
			return
		}
		fg = pid
	}
	out, e := exec.Command("ps", "-p", strconv.Itoa(fg), "-o", "comm=").Output()
	if e != nil {
		return
	}
	name := programName(strings.TrimSpace(string(out)))
	if runtimeProgramName(name) {
		if command, err := exec.Command("ps", "-p", strconv.Itoa(fg), "-o", "args=").Output(); err == nil {
			name = identifyCLI(name, strings.Fields(string(command)))
		}
	}
	// Only read the destination once per foreground SSH process. The remote
	// terminal can change its OSC title many times per second.
	if name != "ssh" {
		sshPID, sshHost = 0, ""
	} else if sshPID != fg || sshHost == "" {
		sshPID, sshHost = fg, ""
		if command, err := exec.Command("ps", "-p", strconv.Itoa(fg), "-o", "args=").Output(); err == nil {
			sshHost = sshDestination(strings.Fields(string(command)))
		}
	}
	dir := processDirectory(fg)
	s.mu.Lock()
	if s.sshPID != 0 && !s.closed && !s.exited && IsShellProgram(name) && fg != s.sshPID {
		s.restoreSSHScreen()
	}
	s.program = name
	s.sshPID, s.sshHost = sshPID, sshHost
	if dir != "" {
		s.cwd = dir
	}
	s.mu.Unlock()
}

func identifyRemoteCLI(shellPID int, name string) string {
	return identifyCLI(name, foregroundArgs(shellPID))
}

func legacySSHHost(shellPID int) string {
	args := foregroundArgs(shellPID)
	if len(args) == 0 || programName(args[0]) != "ssh" {
		return ""
	}
	return sshDestination(args)
}

func foregroundArgs(shellPID int) []string {
	if shellPID <= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(shellPID), "-o", "tpgid=").Output()
	if err != nil {
		return nil
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || pid <= 0 {
		return nil
	}
	out, err = exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "args=").Output()
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}
