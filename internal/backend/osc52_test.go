package backend

import (
	"encoding/base64"
	"github.com/charmbracelet/x/vt"
	"strings"
	"testing"
	"time"
)

func TestOSC52Offer(t *testing.T) {
	s := &session{emu: vt.NewEmulator(32, 4)}
	s.emu.RegisterOscHandler(52, s.offerClipboard)
	claim := Selection{OSC52: true}
	want := strings.Repeat("a", maxClipboardBytes)
	data := base64.StdEncoding.EncodeToString([]byte(want))
	s.emu.WriteString("\x1b]52;c;" + data[:9])
	s.emu.WriteString(data[9:] + "\x1b\\")
	if got, err := s.Copy(claim); err != nil || got != want {
		t.Fatalf("copy size=%d err=%v", len(got), err)
	}
	if got, _ := s.Copy(claim); got != "" {
		t.Fatal("copy replay")
	}
	for _, bad := range []string{"c;?", "p;YWJj", "c;!!", "c;AA==", "c;/w==", "c;" + data + "AAAA"} {
		s.emu.WriteString("\x1b]52;" + bad + "\a")
		if got, _ := s.Copy(claim); got != "" {
			t.Fatal("invalid clipboard offer")
		}
	}
	s.emu.WriteString("\x1b]52;;YWJj\a")
	s.clipboardTime = time.Now().Add(-time.Minute)
	if got, _ := s.Copy(claim); got != "" {
		t.Fatal("expired clipboard offer")
	}
}

func TestOSC52DelayedResponse(t *testing.T) {
	s := &session{mouseTracking: true}
	done := make(chan string, 1)
	go func() { got, _ := s.Copy(Selection{OSC52: true}); done <- got }()
	deadline := time.Now().Add(time.Second)
	for {
		s.mu.Lock()
		if s.clipboardWait != nil {
			s.offerClipboard([]byte("52;c;YWJj"))
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("copy did not wait for SSH")
		}
		time.Sleep(time.Millisecond)
	}
	if got := <-done; got != "abc" {
		t.Fatal(got)
	}
}
