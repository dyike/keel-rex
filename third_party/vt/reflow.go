package vt

import uv "github.com/charmbracelet/ultraviolet"

// reflow joins only rows linked by autowrap, including across the boundary
// between scrollback and screen. The old ring stays packed. Short hard lines
// can move directly to the new ring without allocating any cells.
func (s *Screen) reflow(width, height int) {
	sb := s.scrollback
	unlock := sb.direct()
	defer unlock()

	old, head, count := sb.ring, sb.head, sb.n
	sb.ring, sb.head, sb.n, sb.bytes = nil, 0, 0, 0
	sb.epoch++
	sb.cached = -1

	w := reflowWriter{width: width}
	w.emit = func(line uv.Line, wrap int) { sb.appendCells(line, wrap) }
	var scratch uv.Line
	for i := range count {
		p := old[(head+i)%len(old)]
		if len(w.line) == 0 && p.wrap == 0 && p.cells <= width {
			sb.appendRing(p)
			continue
		}
		scratch = p.unpack(scratch[:0])
		w.write(scratch, p.wrap, nil)
	}

	// Only the old visible rows (and a partial history row) need cell
	// storage. Excess rows flow into history. When rows coalesce, pull
	// history back into the space above them.
	var live []screenRow
	w.row = 0
	w.emit = func(line uv.Line, wrap int) {
		live = append(live, screenRow{append(uv.Line(nil), line...), wrap})
	}
	last := s.Height() - 1
	for last > max(s.cur.Y, s.saved.Y) && s.wrap[last] == 0 && len(trimmed(s.buf.Lines[last])) == 0 {
		last--
	}
	cursors := [2]reflowCursor{{cursor: &s.cur}, {cursor: &s.saved}}
	for y := 0; y <= last; y++ {
		var rowCursors [2]*reflowCursor
		marks := rowCursors[:0]
		for i := range cursors {
			c := &cursors[i]
			if min(max(0, c.cursor.Y), s.Height()-1) == y {
				c.column = min(max(0, c.cursor.X), s.Width()-1)
				if c.cursor.wrapPending {
					c.column++
				}
				marks = append(marks, c)
			}
		}
		w.write(trimmed(s.buf.Lines[y]), s.wrap[y], marks)
	}
	if len(w.line) != 0 {
		w.flush(0)
	}
	excess := max(0, len(live)-height)
	for _, row := range live[:excess] {
		sb.appendCells(row.cells, row.wrap)
	}
	live = live[excess:]
	emptyBelow := s.Height() - 1 - last
	pull := min(sb.n, max(0, height-len(live)-emptyBelow))
	s.buf = uv.NewRenderBuffer(width, height)
	s.scroll = s.buf.Bounds()
	s.wrap = make([]int, height)
	for y := range pull {
		p := sb.at(sb.n - pull + y)
		p.unpack(s.buf.Lines[y][:0])
		s.wrap[y] = p.wrap
		sb.bytes -= p.size()
		*p = packedLine{}
	}
	sb.n -= pull
	for i, row := range live {
		copy(s.buf.Lines[pull+i], row.cells)
		s.wrap[pull+i] = row.wrap
	}
	for _, c := range cursors {
		c.cursor.X = min(c.x, width-1)
		c.cursor.Y = min(height-1, max(0, c.y+pull-excess))
		c.cursor.wrapPending = c.x == width
	}
}

type reflowCursor struct {
	cursor *Cursor
	column int // insertion position in the source row
	x, y   int // insertion position in the reflowed rows
}

type reflowWriter struct {
	width, row int
	line       uv.Line
	emit       func(uv.Line, int)
}

func (w *reflowWriter) flush(wrap int) {
	w.emit(w.line, wrap)
	w.row++
	w.line = w.line[:0]
}

func (w *reflowWriter) write(line uv.Line, wrap int, cursors []*reflowCursor) {
	cols := len(line)
	if wrap > 0 {
		cols = wrap
	}
	for _, c := range cursors {
		cols = max(cols, c.column)
	}
	for x := 0; x < cols; {
		cell := uv.EmptyCell
		if x < len(line) {
			cell = line[x]
		}
		size := max(1, cell.Width)
		if size > w.width {
			cell, size = uv.EmptyCell, 1
		}
		if len(w.line)+size > w.width {
			w.flush(len(w.line))
		}
		for _, c := range cursors {
			if x <= c.column && c.column < x+size {
				c.x, c.y = len(w.line)+c.column-x, w.row
			}
		}
		w.line = append(w.line, cell)
		for i := 1; i < size; i++ {
			w.line = append(w.line, uv.Cell{})
		}
		x += size
	}
	for _, c := range cursors {
		if c.column == cols {
			c.x, c.y = len(w.line), w.row
		}
	}
	if wrap == 0 {
		w.flush(0)
	}
}
