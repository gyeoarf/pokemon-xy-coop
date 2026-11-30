package randomizer

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

func TestAMXRoundTrip(t *testing.T) {
	vals := []int32{0, 1, 0x3F, 0x40, 0x7F, 0x80, 0x1FFF, 0x2000, -1, -64, -65, 0x7FFFFFFF, -0x80000000, 0x0FFFFFFF, -0x10000000, 123456789}
	d := make([]byte, 4*len(vals))
	for i, v := range vals {
		binary.LittleEndian.PutUint32(d[4*i:], uint32(v))
	}
	back, err := amxDecode(amxEncode(d), len(d))
	if err != nil || string(back) != string(d) {
		t.Fatalf("aller-retour : %v %x", err, back)
	}
	if e := amxEncode(d[:4*5]); len(e) != 1+1+1+2+2 {
		t.Fatalf("encodage compact attendu : %x", e)
	}
}

// amxOf : script AMX simulé dont les données décompressées sont d.
func amxOf(d []byte) []byte {
	h := make([]byte, 0x20)
	binary.LittleEndian.PutUint32(h[4:], amxMagic)
	binary.LittleEndian.PutUint32(h[0xC:], 0x20)
	binary.LittleEndian.PutUint32(h[0x14:], uint32(0x20+len(d)))
	return (&amxScript{head: h, data: d}).bytes()
}

func TestRandomizeItems(t *testing.T) {
	mk := func(off int, items []uint16) []byte {
		d := make([]byte, off+12*len(items))
		for i := range d[:off] {
			d[i] = byte(i * 7)
		}
		for i, it := range items {
			binary.LittleEndian.PutUint16(d[off+12*i:], it)
			binary.LittleEndian.PutUint32(d[off+12*i+4:], 0xFFFFFF00|uint32(i))
		}
		return d
	}
	var field, hidden []uint16
	for i := 0; i < 40; i++ {
		field = append(field, uint16(17+i))
		hidden = append(hidden, uint16(40+i))
	}
	field[3], field[7], hidden[5] = 328, 1, 216 // CT01, Master Ball, Multi Exp : fixes
	files := make([][]byte, 30)
	for i := range files {
		files[i] = []byte{byte(i), 0, 0, 0}
	}
	files[fieldItemsEntry] = amxOf(mk(fieldItemsOff, field))
	files[hiddenItemsEntry] = amxOf(mk(hiddenItemsOff, hidden))
	garc := garcOf(files)
	out, n, err := RandomizeItems(garc, 42)
	if err != nil || n != 80-3 {
		// 3 objets fixes
		t.Fatalf("%v %d", err, n)
	}
	read := func(e, off, cnt int) []uint16 {
		subs, err := romread.GarcEntry(out, e)
		if err != nil {
			t.Fatal(err)
		}
		a, err := readAMX(subs[0])
		if err != nil {
			t.Fatal(err)
		}
		var r []uint16
		for i := 0; i < cnt; i++ {
			r = append(r, binary.LittleEndian.Uint16(a.data[off+12*i:]))
			if binary.LittleEndian.Uint32(a.data[off+12*i+4:]) != 0xFFFFFF00|uint32(i) {
				t.Fatal("reste du script changé")
			}
		}
		return r
	}
	f2, h2 := read(fieldItemsEntry, fieldItemsOff, 40), read(hiddenItemsEntry, hiddenItemsOff, 40)
	if f2[3] != 328 || f2[7] != 1 || h2[5] != 216 {
		t.Fatal("objet fixe déplacé")
	}
	for _, c := range [][2][]uint16{{field, f2}, {hidden, h2}} {
		a, b := slices.Clone(c[0]), slices.Clone(c[1])
		slices.Sort(a)
		slices.Sort(b)
		if !slices.Equal(a, b) {
			t.Fatal("chaque liste doit garder ses objets, seulement mélangés")
		}
		for i := range c[0] {
			if (c[0][i] < 64) != (c[1][i] < 64) {
				t.Fatalf("objet %d : %d -> %d change la taille compressée", i, c[0][i], c[1][i])
			}
		}
	}
	for _, e := range []int{fieldItemsEntry, hiddenItemsEntry} {
		a, _ := romread.GarcEntry(garc, e)
		b, _ := romread.GarcEntry(out, e)
		if len(a[0]) != len(b[0]) {
			t.Fatal("taille d'un script changée")
		}
	}
	if slices.Equal(f2, field) {
		t.Fatal("rien mélangé")
	}
	if subs, _ := romread.GarcEntry(out, 2); len(subs) != 1 || subs[0][0] != 2 {
		t.Fatal("autres scripts changés")
	}
	out2, _, _ := RandomizeItems(garc, 42)
	if string(out2) != string(out) {
		t.Fatal("même graine, tirage différent")
	}
}
