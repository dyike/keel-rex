package backend

import (
	"bytes"
	"encoding/base64"
	"errors"
	uv "github.com/charmbracelet/ultraviolet"
	"strings"
	"time"
	"unicode/utf8"
)

// Endpoints are inclusive cells in the history and live screen, rather than
// offsets into whichever viewport happens to be visible.
type Selection struct {
	Anchor, Caret, Cols, Epoch int
	Alt                        bool
	OSC52                      bool `json:",omitempty"`
}

// OSC 52 only offers text. Never read or write the OS clipboard from PTY
// output. An explicit Copy action in the same pane can claim it once.
const maxClipboardBytes = 64 << 10

func (s *session) offerClipboard(data []byte) bool {
	s.clipboardOffer = ""
	target, payload, ok := bytes.Cut(data, []byte(";"))
	if !ok || string(target) != "52" {
		return true
	}
	dest, payload, ok := bytes.Cut(payload, []byte(";"))
	if !ok || (len(dest) > 0 && string(dest) != "c") || len(payload) > base64.StdEncoding.EncodedLen(maxClipboardBytes) {
		return true
	}
	decoded, err := base64.StdEncoding.DecodeString(string(payload))
	if err != nil || len(decoded) > maxClipboardBytes || !utf8.Valid(decoded) || bytes.IndexByte(decoded, 0) >= 0 {
		return true
	}
	if s.clipboardWait != nil {
		s.clipboardWait <- string(decoded)
		s.clipboardWait = nil
		return true
	}
	s.clipboardOffer = string(decoded)
	s.clipboardTime = time.Now()
	return true
}

// Called under s.mu. A new gesture cancels any copy still waiting on SSH.
func (s *session) resetClipboard() {
	s.clipboardOffer = ""
	if s.clipboardWait != nil {
		close(s.clipboardWait)
		s.clipboardWait = nil
	}
}

func (s *session) selectionText(sel Selection) (string, error) {
	if s.remote != nil {
		r := s.remote
		response, err := callServer(r.dir, rpcRequest{Op: "copy", ID: r.id, Selection: &sel})
		return response.Text, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if sel.OSC52 {
		text := s.clipboardOffer
		s.clipboardOffer = ""
		if time.Since(s.clipboardTime) > 30*time.Second {
			text = ""
		}
		// Cmd+C can arrive before the remote TUI handles mouse release.
		// A cancelled waiter must never claim the next gesture's offer.
		if text == "" && s.mouseTracking && s.clipboardWait == nil {
			ready := make(chan string, 1)
			s.clipboardWait = ready
			s.mu.Unlock()
			select {
			case text = <-ready:
			case <-time.After(time.Second):
			}
			s.mu.Lock()
			if s.clipboardWait == ready {
				s.clipboardWait = nil
			}
		}
		if text == "" {
			return "", errors.New("No terminal copy received. Shift-drag to select, then copy again.")
		}
		return text, nil
	}
	f := s.frameState(0)
	if sel.Cols != f.Cols || sel.Alt != f.Alt || sel.Epoch != f.HistoryEpoch {
		return "", errors.New("terminal changed; select the text again")
	}
	first, live := f.HistoryStart, f.HistoryStart+f.History
	if f.Alt {
		first, live = 0, 0
	}
	lo, hi := min(sel.Anchor, sel.Caret), max(sel.Anchor, sel.Caret)
	if lo < first*f.Cols || hi >= (live+f.Rows)*f.Cols {
		return "", errors.New("selected output is no longer available")
	}
	var out strings.Builder
	for y := lo / f.Cols; y <= hi/f.Cols; y++ {
		wrap := 0
		var row uv.Line
		if y < live {
			var retained bool
			row, wrap, retained = s.emu.Scrollback().AbsoluteRow(y)
			if !retained {
				return "", errors.New("selected output is no longer available")
			}
		} else {
			wrap = s.emu.LineWrap(y - live)
		}
		var line strings.Builder
		start, end := 0, f.Cols-1
		if y == lo/f.Cols {
			start = lo % f.Cols
		}
		if y == hi/f.Cols {
			end = hi % f.Cols
		}
		if wrap > 0 {
			end = min(end, wrap-1)
		}
		for x := start; x <= end; x++ {
			var c *uv.Cell
			if y >= live {
				c = s.emu.CellAt(x, y-live)
			} else if x < len(row) {
				c = &row[x]
			}
			if c == nil {
				line.WriteByte(' ')
			} else if c.Width > 0 {
				if c.Content == "" {
					line.WriteByte(' ')
				} else {
					line.WriteString(c.Content)
				}
			}
		}
		if wrap > 0 {
			out.WriteString(line.String())
		} else {
			out.WriteString(strings.TrimRight(line.String(), " "))
			if y < hi/f.Cols {
				out.WriteByte('\n')
			}
		}
	}
	return out.String(), nil
}
