package app

import (
	"encoding/base64"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestImageLines(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 15))
	img.SetNRGBA(19, 14, color.NRGBA{1, 2, 3, 4})
	lines := imageLines("icon:25", img)
	if lines[0] != "IMG icon:25 20 15" || lines[len(lines)-1] != "IMGE icon:25" {
		t.Fatalf("début/fin : %q %q", lines[0], lines[len(lines)-1])
	}
	var b64 strings.Builder
	for _, l := range lines[1 : len(lines)-1] {
		if len(l) > 1000 {
			t.Fatalf("ligne trop longue pour le plugin : %d", len(l))
		}
		b64.WriteString(strings.TrimPrefix(l, "IMGD icon:25 "))
	}
	raw, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil || len(raw) != 20*15*4 {
		t.Fatalf("%d octets, %v", len(raw), err)
	}
	if got := raw[len(raw)-4:]; got[0] != 1 || got[3] != 4 {
		t.Fatalf("dernier pixel : %v", got)
	}
}
