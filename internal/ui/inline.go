package ui

import (
	"bytes"
	"fmt"
	"github.com/dyike/keel-rex/internal/backend"
	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/core"
	"image"
	"strings"
)

type imageCache struct {
	set *backend.ImageSet
	ops map[uint64]paint.ImageOp
}

func (t *terminal) paintImages(gtx core.C, set *backend.ImageSet, cw, ch float32) {
	if set != t.images.set {
		t.images = imageCache{set: set, ops: make(map[uint64]paint.ImageOp)}
	}
	if set == nil || t.cols <= 0 {
		return
	}
	for y := 0; y < t.rows; y++ {
		marker := t.cells[y*t.cols].Link.URL
		if !strings.HasPrefix(marker, "rex-image:") {
			continue
		}
		var id uint64
		var row int
		if _, err := fmt.Sscanf(marker, "rex-image:%d/%d", &id, &row); err != nil {
			continue
		}
		for _, item := range set.Items {
			if item.ID != id || row < 0 || row >= item.Rows {
				continue
			}
			img, ok := t.images.ops[id]
			if !ok {
				decoded, _, err := image.Decode(bytes.NewReader(item.Data))
				if err != nil {
					break
				}
				img = paint.NewImageOp(decoded)
				t.images.ops[id] = img
			}
			scale := min(float32(t.cols)*cw/float32(item.Width), float32(item.Rows)*ch/float32(item.Height))
			band := clip.Rect(image.Rect(0, int(float32(y)*ch), gtx.Constraints.Max.X, int(float32(y+1)*ch))).Push(gtx.Ops)
			tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(0, float32(y-row)*ch))).Push(gtx.Ops)
			img.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			tr.Pop()
			band.Pop()
			break
		}
	}
}
