package backend

import (
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Published slices are immutable. A frame may still be in use by the renderer
// or an attachment when the next report arrives.
type ProgramStatus struct {
	ID, App, State, Kind, Title, Message string
	Progress                             int // -1 means indeterminate
}

var pairKey = regexp.MustCompile("^[a-z]{1,16}$")
var pairValue = regexp.MustCompile("^[a-zA-Z0-9_.,+/=-]*$")
var statusName = regexp.MustCompile("^[a-zA-Z0-9_.+-]{1,32}$")
var percent = regexp.MustCompile("^[0-9]+$")

func decodeField(v string, limit int) (string, bool) {
	if len(v) > base64.StdEncoding.EncodedLen(limit) {
		return "", false
	}
	enc := base64.StdEncoding
	if !strings.Contains(v, "=") {
		enc = base64.RawStdEncoding
	}
	b, e := enc.DecodeString(v)
	if e != nil || len(b) > limit || !utf8.Valid(b) {
		return "", false
	}
	text := string(b)
	if strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return "", false
	}
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Bidi_Control, r) || r == '\u200b' || r == '\ufeff' {
			return -1
		}
		return r
	}, text), true
}
func parseStatus(body string) (ProgramStatus, bool) {
	var p ProgramStatus
	if len(body) > 4096-9 {
		return p, false
	}
	fields := map[string]string{}
	for _, v := range strings.Split(body, ":") {
		k, x, ok := strings.Cut(v, "=")
		k, x = strings.TrimSpace(k), strings.TrimSpace(x)
		if ok && pairKey.MatchString(k) && pairValue.MatchString(x) {
			fields[k] = x
		}
	}
	p.State = fields["state"]
	switch p.State {
	case "idle", "working", "done", "blocked", "error", "clear":
	default:
		return p, false
	}
	if id, ok := fields["id"]; ok {
		if len(id) > 128 || strings.Count(id, "/") >= 8 {
			return p, false
		}
		for _, s := range strings.Split(id, "/") {
			if !statusName.MatchString(s) {
				return p, false
			}
		}
		p.ID = id
	}
	if statusName.MatchString(fields["app"]) {
		p.App = fields["app"]
	}
	if p.State == "blocked" {
		switch fields["kind"] {
		case "permission", "question", "auth":
			p.Kind = fields["kind"]
		}
	}
	p.Progress = -1
	if v := fields["progress"]; (p.State == "working" || p.State == "blocked") && percent.MatchString(v) {
		if n, e := strconv.Atoi(v); e == nil && n <= 100 {
			p.Progress = n
		}
	}
	var ok bool
	if p.Title, ok = decodeField(fields["title"], 192); !ok {
		return p, false
	}
	p.Message, ok = decodeField(fields["msg"], 2048)
	return p, ok
}
func (s *session) updateStatus(p ProgramStatus) {
	var next []ProgramStatus
	for _, old := range s.reports {
		if old.ID == p.ID || p.State == "clear" && (p.ID == "" || strings.HasPrefix(old.ID, p.ID+"/")) {
			continue
		}
		next = append(next, old)
	}
	if p.State != "clear" {
		next = append(next, p)
	}
	s.reportID++
	s.reports = next[max(0, len(next)-64):]
}
func (s *session) endActivity() {
	var next []ProgramStatus
	for _, p := range s.reports {
		if p.State != "working" && p.State != "blocked" {
			next = append(next, p)
		}
	}
	if len(next) != len(s.reports) {
		s.reportID++
		s.reports = next
	}
}
func (s *session) installStatus() {
	s.emu.RegisterOscHandler(7501, func(data []byte) bool {
		body := strings.TrimPrefix(string(data), "7501;")
		if body == "?" {
			s.emu.InputPipe().Write([]byte("\x1b]7501;?\x1b\\"))
		} else if p, ok := parseStatus(body); ok {
			s.updateStatus(p)
		}
		return true
	})
	s.emu.RegisterOscHandler(133, func(data []byte) bool {
		if v := string(data); v == "133;A" || strings.HasPrefix(v, "133;A;") {
			s.endActivity()
		}
		return false
	})
	s.emu.RegisterEscHandler('c', func() bool { s.reports = nil; s.reportID++; return false })
}
func ReportStatus(dir, id, body string) error {
	if dir == "" || id == "" {
		return errors.New("run this command inside a persistent Rex pane")
	}
	_, err := callServer(dir, rpcRequest{Op: "status", ID: id, Text: body})
	return err
}
