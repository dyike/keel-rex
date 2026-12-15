package vt

// ReserveInlineRows anchors each row in the normal screen and scrollback.
// An OSC handler cannot recursively feed escape sequences into its parser.
func (e *Emulator) ReserveInlineRows(markers []string) {
	e.flushGrapheme()
	link := e.scr.cur.Link
	defer func() { e.scr.cur.Link = link }()
	if e.scr.cur.X != 0 {
		e.carriageReturn()
		e.index()
	}
	for _, marker := range markers {
		e.scr.cur.Link.URL = marker
		e.handleGrapheme(" ", 1)
		e.carriageReturn()
		e.index()
	}
}
