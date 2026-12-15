package backend

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"github.com/charmbracelet/x/vt"
	"image"
	"image/png"
	"testing"
)

func TestInlineFile(t *testing.T) {
	s := &session{cols: 8, rows: 3, emu: vt.NewEmulator(8, 3)}
	s.emu.RegisterOscHandler(1337, s.inlineFile)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	data := base64.StdEncoding.EncodeToString(buf.Bytes())
	s.emu.WriteString("\x1b]1337;File=inline=0:" + data + "\a")
	if s.images != nil {
		t.Fatal("unexpected file transfer")
	}
	s.emu.WriteString("\x1b]1337;File=width=4;inline=1:" + data[:4])
	s.emu.WriteString(data[4:] + "\x1b\\")
	if s.images == nil || len(s.images.Items) != 1 || s.images.Items[0].Rows != 2 {
		t.Fatalf("image not parsed: %+v", s.images)
	}
	if c := s.emu.CellAt(0, 1); c == nil || c.Link.URL != "rex-image:1/1" {
		t.Fatalf("missing image marker: %+v", c)
	}
	s.emu.WriteString("next\r\n")
	if c := s.emu.ScrollbackCellAt(0, 0); c == nil || c.Link.URL != "rex-image:1/0" {
		t.Fatalf("lost image marker: %+v", c)
	}
	var state watchState
	var scratch, wire []byte
	frame := Frame{Cols: 8, Rows: 3, ImageID: s.imageID, Images: s.images}
	remote := &remoteSession{owner: &session{}}
	for rev := uint64(1); rev <= 2; rev++ {
		frame.Revision = rev
		msg := encodeUpdate(&screenCopy{frame: frame}, &state, &scratch)
		update, err := readUpdate(bufio.NewReader(bytes.NewReader(msg)), &wire)
		if err != nil {
			t.Fatal(err)
		}
		if (rev == 1) != (update.frame.Images != nil) {
			t.Fatal("expected payload only on first frame")
		}
		remote.apply(update)
		if remote.owner.frame.Images == nil {
			t.Fatal("lost cached image")
		}
	}
}
