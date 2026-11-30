package romread

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestBLZ(t *testing.T) {
	// "XYZ" x 6 : trois littéraux puis un renvoi de 15 octets à distance 3, lus à rebours.
	src := []byte{0x00, 0xC0, 'X', 'Y', 'Z', 0x10}
	src = binary.LittleEndian.AppendUint32(src, uint32(8)<<24|14)
	src = binary.LittleEndian.AppendUint32(src, 4)
	out, err := BLZ(src)
	if err != nil || string(out) != strings.Repeat("XYZ", 6) {
		t.Fatalf("BLZ = %q, %v", out, err)
	}
	if _, err := BLZ([]byte{1, 2, 3, 4, 0xFF, 0xFF, 0xFF, 0xFF}); err == nil {
		t.Fatal("pied invalide accepté")
	}
}

func TestIconTable(t *testing.T) {
	code := make([]byte, 0x20000)
	off := 0x1000
	put := func(sp, base, fem, ptr, forms int) {
		e := code[off+16*sp:]
		binary.LittleEndian.PutUint16(e, uint16(base))
		binary.LittleEndian.PutUint16(e[2:], uint16(fem))
		binary.LittleEndian.PutUint32(e[4:], uint32(ptr))
		binary.LittleEndian.PutUint16(e[0xC:], uint16(forms))
	}
	forms := 0x10000
	for i, v := range []uint16{169, 167, 168} {
		binary.LittleEndian.PutUint16(code[forms+2*i:], v)
	}
	put(1, 1, 1, 0, 0)
	put(25, 29, 29, 0, 0)
	put(150, 166, 166, codeBase+forms, 3)
	put(521, 650, 649, 0, 0)
	put(721, 942, 942, 0, 0)
	tab, err := FindIconTable(code)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		sp, form, gender int
		egg              bool
		want             int
	}{{25, 0, 0, false, 29}, {150, 0, 2, false, 169}, {150, 2, 2, false, 168}, {150, 5, 2, false, 166},
		{521, 0, 0, false, 650}, {521, 0, 1, false, 649}, {25, 0, 0, true, 944}, {800, 0, 0, false, 944}} {
		if got := tab.Icon(c.sp, c.form, c.gender, c.egg); got != c.want {
			t.Errorf("Icon(%d, %d, %d, %v) = %d, attendu %d", c.sp, c.form, c.gender, c.egg, got, c.want)
		}
	}
	if _, err := FindIconTable(make([]byte, 0x20000)); err == nil {
		t.Fatal("table trouvée dans du vide")
	}
}

func TestGarcEntry(t *testing.T) {
	// GARC minimal : 1 entrée à 2 sous-fichiers (« ab », « cde »).
	var d []byte
	u32 := func(v int) { d = binary.LittleEndian.AppendUint32(d, uint32(v)) }
	d = append(d, "CRAG"...)
	u32(0x1C) // longueur d'en-tête
	u32(0)
	u32(0)
	dataAt := len(d)
	u32(0) // début des données, rempli plus bas
	u32(0)
	u32(0)
	d = append(d, "OTAF"...)
	u32(12 + 4) // taille OTAF
	u32(1)      // 1 entrée
	u32(0)      // position de l'entrée 0 dans BTAF
	d = append(d, "BTAF"...)
	u32(12 + 4 + 24)
	u32(1)
	u32(0b11) // deux sous-fichiers
	u32(0)
	u32(2)
	u32(2)
	u32(4)
	u32(7)
	u32(3)
	binary.LittleEndian.PutUint32(d[dataAt:], uint32(len(d)))
	d = append(d, "ab..cde"...)
	subs, err := GarcEntry(d, 0)
	if err != nil || len(subs) != 2 || string(subs[0]) != "ab" || string(subs[1]) != "cde" {
		t.Fatalf("%q %v", subs, err)
	}
	if _, err := GarcEntry(d, 1); err == nil {
		t.Fatal("entrée inexistante acceptée")
	}
}
