package backend

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strconv"
	"strings"
)

// ImageSet is immutable once published. Only a change sends image bytes to a watcher.
type ImageSet struct{ Items []InlineImage }
type InlineImage struct {
	ID                  uint64
	Data                []byte
	Width, Height, Rows int
}

func (s *session) inlineFile(data []byte) bool {
	header, payload, ok := bytes.Cut(data, []byte(":"))
	if !ok || len(header) > 4096 || len(payload) > 3<<20 || !bytes.HasPrefix(header, []byte("1337;File=")) {
		return false
	}
	inline, width := false, 0
	for option := range strings.SplitSeq(string(header[len("1337;File="):]), ";") {
		if option == "inline=1" {
			inline = true
		}
		if value, ok := strings.CutPrefix(option, "width="); ok {
			width, _ = strconv.Atoi(value)
			if strings.HasSuffix(value, "px") {
				n, _ := strconv.Atoi(strings.TrimSuffix(value, "px"))
				width = min(4096, max(0, n)) / 8
			}
		}
	}
	if !inline {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(string(payload))
	if err != nil {
		return true
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4<<20 {
		return true
	}
	if width <= 0 {
		width = (cfg.Width + 7) / 8
	}
	width = min(width, s.cols)
	rows := min(64, max(1, (width*cfg.Height+2*cfg.Width-1)/(2*cfg.Width)))
	s.imageID++
	item := InlineImage{s.imageID, raw, cfg.Width, cfg.Height, rows}
	items := []InlineImage{item}
	size, pixels := len(raw), cfg.Width*cfg.Height
	if s.images != nil {
		for _, prev := range s.images.Items {
			size += len(prev.Data)
			pixels += prev.Width * prev.Height
			if size > 6<<20 || pixels > 8<<20 || len(items) >= 8 {
				break
			}
			items = append(items, prev)
		}
	}
	s.images = &ImageSet{items}
	markers := make([]string, rows)
	for i := range markers {
		markers[i] = fmt.Sprintf("rex-image:%d/%d", item.ID, i)
	}
	s.emu.ReserveInlineRows(markers)
	return true
}
