package gfx

import (
	"encoding/binary"
	"testing"
)

// fauxCFNT : police minimale, cellules 3x3 sur une feuille A8 8x8 (2 x 2 cellules) ; « A » plein,
// « B » vide ; largeurs 3, avance 4.
func fauxCFNT() []byte {
	lin := make([]byte, 64) // feuille linéaire
	for y := 1; y <= 3; y++ {
		for x := 1; x <= 3; x++ {
			lin[y*8+x] = 255
		}
	}
	sheet := make([]byte, 64) // rangée en tuile (ordre de Morton)
	for k := 0; k < 64; k++ {
		sheet[k] = lin[mortonY(k)*8+mortonX(k)]
	}
	d := make([]byte, 0x200)
	le := binary.LittleEndian
	copy(d, "CFNT")
	le.PutUint16(d[4:], 0xFEFF)
	le.PutUint16(d[6:], 0x14)
	fi := 0x14
	copy(d[fi:], "FINF")
	d[fi+9] = 3 // hauteur de ligne
	le.PutUint16(d[fi+10:], 1)
	d[fi+13], d[fi+14] = 3, 4
	tg, cw, cm, data := 0x40, 0x80, 0xA0, 0x100
	le.PutUint32(d[fi+16:], uint32(tg+8))
	le.PutUint32(d[fi+20:], uint32(cw+8))
	le.PutUint32(d[fi+24:], uint32(cm+8))
	d[fi+28] = 3
	copy(d[tg:], "TGLP")
	t := tg + 8
	d[t], d[t+1] = 3, 3
	le.PutUint32(d[t+4:], 64)
	le.PutUint16(d[t+8:], 1)
	le.PutUint16(d[t+10:], 8) // A8
	le.PutUint16(d[t+12:], 2)
	le.PutUint16(d[t+14:], 2)
	le.PutUint16(d[t+16:], 8)
	le.PutUint16(d[t+18:], 8)
	le.PutUint32(d[t+20:], uint32(data))
	copy(d[data:], sheet)
	copy(d[cw:], "CWDH")
	w := cw + 8
	le.PutUint16(d[w:], 0)
	le.PutUint16(d[w+2:], 1)
	copy(d[w+8:], []byte{0, 3, 4, 0, 3, 4})
	copy(d[cm:], "CMAP")
	m := cm + 8
	le.PutUint16(d[m:], 'A')
	le.PutUint16(d[m+2:], 'B')
	le.PutUint16(d[m+4:], 0)
	le.PutUint16(d[m+12:], 0)
	return d
}

func TestFont(t *testing.T) {
	f, err := ParseFont(fauxCFNT(), false)
	if err != nil {
		t.Fatal(err)
	}
	if f.Width("AB") != 8 {
		t.Fatalf("largeur %d", f.Width("AB"))
	}
	img := f.Render("AB", 3, 0)
	if img.Rect.Dx() != 8 || img.Rect.Dy() != 3 {
		t.Fatalf("taille %v", img.Rect)
	}
	if c := img.NRGBAAt(1, 1); c.A != 255 || c.R != 255 {
		t.Fatalf("A : %v", c)
	}
	if img.NRGBAAt(3, 1).A != 0 || img.NRGBAAt(5, 1).A != 0 {
		t.Fatal("espace ou B non vides")
	}
	o := f.Render("A", 3, 1)
	if o.Rect.Dx() != 6 || o.Rect.Dy() != 5 {
		t.Fatalf("taille avec contour %v", o.Rect)
	}
	if c := o.NRGBAAt(0, 0); c.A != 255 || c.R != 0 {
		t.Fatalf("contour : %v", c)
	}
	if c := o.NRGBAAt(2, 2); c.R != 255 {
		t.Fatalf("intérieur : %v", c)
	}
	big := f.Render("A", 6, 0)
	if big.Rect.Dy() != 6 || big.NRGBAAt(2, 2).A != 255 {
		t.Fatalf("agrandi : %v %v", big.Rect, big.NRGBAAt(2, 2))
	}
	if _, err := ParseFont([]byte("CFNTxx"), false); err == nil {
		t.Fatal("police tronquée acceptée")
	}
}
