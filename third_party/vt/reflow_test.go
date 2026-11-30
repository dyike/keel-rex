package vt

import (
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestResizeReflowsCellsAndCursor(t *testing.T) {
	e := NewEmulator(5, 3)
	e.WriteString("12345\r\nab  \x1b[31m\x1b]8;;https://example.test\x1b\\界é\x1b]8;;\x1b\\\x1b[mxy")
	// The wide character moved to the next row, leaving a padding cell.
	// Only the two actual spaces travel with it.
	if e.LineWrap(1) != 4 {
		t.Fatalf("wide glyph wrapped after %d columns", e.LineWrap(1))
	}
	e.Resize(12, 3)
	if got := e.scr.buf.Lines[1].String(); got != "ab  界éxy" {
		t.Fatalf("widened row = %q", got)
	}
	if c := e.CellAt(4, 1); c.Width != 2 || c.Style.Fg == nil || c.Link.URL != "https://example.test" {
		t.Fatalf("widened glyph = %+v", c)
	}
	e.Resize(3, 3)
	e.WriteString("!")
	e.Resize(12, 3)
	if got := e.scr.buf.Lines[1].String(); got != "ab  界éxy!" {
		t.Fatalf("round trip followed by typing = %q", got)
	}
	if got := e.CursorPosition(); got != uv.Pos(10, 1) {
		t.Fatalf("cursor after typing = %v", got)
	}
}

func TestResizeWhileAlternateScreenActive(t *testing.T) {
	e := NewEmulator(6, 3)
	e.WriteString("abcdefghij\x1b[?1049h\x1b[2;3HTUI")
	e.Resize(10, 3)
	if c := e.CellAt(2, 1); c.Content != "T" {
		t.Fatalf("alternate screen moved cell: %+v", c)
	}
	e.WriteString("\x1b[?1049l!")
	if got := e.scr.buf.Lines[0].String(); got != "abcdefghij" || e.CellAt(0, 1).Content != "!" {
		t.Fatalf("main screen or cursor lost across alternate screen: %q", e.String())
	}
}
