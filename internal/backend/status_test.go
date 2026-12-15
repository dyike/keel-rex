package backend

import (
	"fmt"
	"github.com/charmbracelet/x/vt"
	"strings"
	"testing"
)

func TestProgramStatus(t *testing.T) {
	s := &session{emu: vt.NewEmulator(8, 3)}
	s.installStatus()
	send := func(v string) { s.emu.WriteString("\033]7501;" + v + "\a") }
	s.emu.WriteString("\033]7501;state=working:app=codex:title=SG")
	s.emu.WriteString("k=:progress=50\033\\")
	send("state=blocked:kind=permission:id=a/b:msg=5L2g5aW9")
	snapshot := s.reports
	if len(snapshot) != 2 || snapshot[0].Title != "Hi" || snapshot[0].Progress != 50 || snapshot[1].Message != "你好" {
		t.Fatal(snapshot)
	}
	send("state=clear:id=a")
	if len(s.reports) != 1 {
		t.Fatal(s.reports)
	}
	send("state=error:id=b")
	s.emu.WriteString("\033]133;A\a")
	if len(s.reports) != 1 || s.reports[0].State != "error" || snapshot[1].ID != "a/b" {
		t.Fatal(s.reports, snapshot)
	}
	s.emu.WriteString("\033c")
	if len(s.reports) != 0 {
		t.Fatal("RIS did not clear")
	}
	for i := range 70 {
		send(fmt.Sprintf("state=idle:id=%d", i))
	}
	if len(s.reports) != 64 || s.reports[0].ID != "6" {
		t.Fatal("bad eviction")
	}
	send("state=clear")
	if len(s.reports) != 0 {
		t.Fatal("root clear failed")
	}
}
func TestInvalidProgramStatus(t *testing.T) {
	for _, v := range []string{"state=bad", "state=done:id=", "state=blocked:id=x//y", "state=error:msg=AA==", "state=done:title=/w==", "state=done:id=" + strings.Repeat("a", 33), "state=done:msg=" + strings.Repeat("a", 4200)} {
		if _, ok := parseStatus(v); ok {
			t.Fatal(v)
		}
	}
	p, ok := parseStatus("state=idle: state = working :progress=200:kind=auth")
	if !ok || p.Progress != -1 || p.Kind != "" || p.State != "working" {
		t.Fatal(p)
	}
}
