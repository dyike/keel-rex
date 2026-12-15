package agents

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupRemove(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("CODEX_HOME", dir)
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	for _, n := range []string{"codex", "claude"} {
		p, h := paths(n)
		old := []byte(`{"keep":123456789123456789,"hooks":{"Stop":[{"hooks":[{"type":"command","command":"keep me"}]}]}}`)
		if e := os.WriteFile(h, old, 0600); e != nil {
			t.Fatal(e)
		}
		for _, op := range []string{"setup", "setup", "status"} {
			if state, e := Configure(n, op); e != nil || state != "On" {
				t.Fatal(state, e)
			}
		}
		b, _ := os.ReadFile(h)
		if bytes.Count(b, []byte(marker)) != len(events(n)) {
			t.Fatal(string(b))
		}
		if n == "codex" {
			if _, e := Configure("pi", "setup"); e != nil {
				t.Fatal(e)
			}
		}
		if _, e := Configure(n, "remove"); e != nil {
			t.Fatal(e)
		}
		b, _ = os.ReadFile(h)
		if strings.Contains(string(b), marker) || !strings.Contains(string(b), "keep me") || !strings.Contains(string(b), "123456789123456789") {
			t.Fatal(string(b))
		}
		if n == "codex" {
			if state, e := Configure("pi", "status"); e != nil || state != "On" {
				t.Fatal(state, e)
			}
			Configure("pi", "remove")
		}
		if _, e := os.Stat(p); !os.IsNotExist(e) {
			t.Fatal("skill left behind")
		}
	}
	path, _ := paths("codex")
	os.MkdirAll(filepath.Dir(path), 0700)
	os.WriteFile(path, []byte("user content"), 0600)
	if _, e := Configure("codex", "setup"); e == nil {
		t.Fatal("unmanaged skill overwritten")
	}
}
