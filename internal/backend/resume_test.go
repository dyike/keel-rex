package backend

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"github.com/charmbracelet/x/vt"
)

func TestSignedAgentResume(t *testing.T) {
	s := &session{emu: vt.NewEmulator(10, 3), cwd: "/tmp"}
	s.installResume()
	send := func(extra string, age int, key string) {
		raw := fmt.Sprintf("pid=123:time=%d:%s", time.Now().Unix()+int64(age), extra)
		data := fmt.Sprintf("\x1b]7577;%s:mac=%x\x1b\\", raw, sha256.Sum256([]byte(raw+":"+key)))
		s.emu.WriteString(data)
	}
	enc := func(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) }
	good := "argv=" + enc("codex") + "," + enc("resume") + "," + enc("abc-123") + ":cwd=" + enc("/tmp/project")
	send(good, 0, s.token)
	if s.resume == nil || s.resume.Dir != "/tmp/project" || s.resume.ID != "abc-123" {
		t.Fatal(s.resume)
	}
	send("clear=1", 0, "wrong")
	send("clear=1", -100, s.token)
	send("clear=1:need=missing", 100, s.token)
	if s.resume == nil {
		t.Fatal("unauthenticated clear")
	}
	for _, bad := range []string{"clear=1", good + ":need=missing", good + ":pid=123", good + ":clear=1", "argv=" + enc("sh") + "," + enc("-c") + "," + enc("abc"), "argv=" + enc("codex") + "," + enc("resume") + "," + enc("-unsafe")} {
		send(good, 0, s.token)
		send(bad, 0, s.token)
		if s.resume != nil {
			t.Fatal(bad)
		}
	}
}
func TestHookNameAndResume(t *testing.T) {
	s := &session{cwd: "/tmp", token: "token"}
	req := rpcRequest{Token: s.token, Kind: "claude", AgentID: "id-1", Task: "实现新功能"}
	p := ProgramStatus{App: "claude", State: "working"}
	if e := s.hook(req, p); e != nil {
		t.Fatal(e)
	}
	req.Task = "second"
	if e := s.hook(req, p); e != nil || s.task != "实现新功能" || s.resume.Command()[1] != "--resume" {
		t.Fatal(e, s.task)
	}
	req.Token = "invalid"
	if s.hook(req, p) == nil {
		t.Fatal("bad token accepted")
	}
}
