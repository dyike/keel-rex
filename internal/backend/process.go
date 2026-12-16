package backend

import (
	"path/filepath"
	"strings"
)

// IsShellProgram recognizes idle shells, including login-shell process names.
func IsShellProgram(name string) bool {
	switch programName(name) {
	case "zsh", "bash", "fish", "sh", "dash", "ksh", "csh", "tcsh", "nu", "powershell", "pwsh", "cmd":
		return true
	}
	return false
}

func sshDestination(args []string) string {
	if len(args) == 0 {
		return ""
	}
	skip := false
	for _, arg := range args[1:] {
		if skip {
			skip = false
			continue
		}
		if arg == "--" {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			if len(arg) == 2 && strings.Contains("BbcDEeFIiJLlmOopRSWw", arg[1:]) {
				skip = true
			}
			continue
		}
		return arg
	}
	return ""
}

// AgentCLI returns the icon identity of a foreground executable. Hook support
// is configured separately and is not implied by recognizing a program.
func AgentCLI(name string) string {
	name = strings.ToLower(programName(name))
	switch name {
	case "codex", "claude", "opencode", "pi", "agy", "gemini", "copilot", "kimi", "qwen", "trae":
		return name
	case "claude-code":
		return "claude"
	case "antigravity", "antigravity-cli":
		return "agy"
	case "cursor-agent", "agent":
		return "cursor-agent"
	case "gemini-cli":
		return "gemini"
	case "github-copilot", "github-copilot-cli":
		return "copilot"
	case "qwen-code":
		return "qwen"
	case "kimi-cli", "kimi-code":
		return "kimi"
	case "trae-cli", "traecli":
		return "trae"
	case "modu_code", "modu-code":
		return "modu_code"
	}
	return ""
}

func pythonRuntime(name string) bool {
	return name == "python" || name == "python3" || strings.HasPrefix(name, "python3.")
}

func runtimeProgramName(name string) bool {
	return name == "node" || name == "nodejs" || name == "bun" || pythonRuntime(name)
}

var cliPackages = map[string]string{
	"@openai/codex": "codex", "@anthropic-ai/claude-code": "claude", "@google/gemini-cli": "gemini",
	"@qwen-code/qwen-code": "qwen", "@github/copilot": "copilot", "@mariozechner/pi-coding-agent": "pi",
	"@earendil-works/pi-coding-agent": "pi", "opencode-ai": "opencode",
}

// Inspect the executable/script arguments, never prompt text or arbitrary
// arguments following the script. A regular Node process retains its identity.
func identifyCLI(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	if cli := AgentCLI(args[0]); cli != "" {
		return cli
	}
	if !runtimeProgramName(name) {
		return name
	}
	if pythonRuntime(name) {
		if len(args) > 1 && (filepath.Base(args[1]) == "kimi" || len(args) > 2 && args[1] == "-m" && args[2] == "kimi_cli") {
			return "kimi"
		}
		return name
	}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "-e" || arg == "--eval" || arg == "-p" || arg == "--print" || strings.HasPrefix(arg, "--eval=") || strings.HasPrefix(arg, "--print=") {
			return name
		}
		if arg == "-r" || arg == "--require" || arg == "--import" || arg == "--loader" || arg == "--max-old-space-size" || arg == "--stack-size" {
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		script := filepath.ToSlash(arg)
		if cli := AgentCLI(script); cli != "" {
			return cli
		}
		for pkg, cli := range cliPackages {
			if strings.Contains(script, "/"+pkg+"/") {
				return cli
			}
		}
		if strings.Contains(script, "/cursor-agent/") && filepath.Base(script) == "index.js" {
			return "cursor-agent"
		}
		return name
	}
	return name
}
