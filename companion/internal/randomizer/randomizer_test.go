package randomizer

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gfx"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// garcOf construit une archive GARC v4 (un sous-fichier par entrée), comme celles de X/Y.
func garcOf(files [][]byte) []byte {
	n := len(files)
	var otaf, btaf, data []byte
	otaf = append(otaf, "OTAF"...)
	otaf = binary.LittleEndian.AppendUint32(otaf, uint32(12+4*n))
	otaf = binary.LittleEndian.AppendUint16(otaf, uint16(n))
	otaf = append(otaf, 0xFF, 0xFF)
	btaf = append(btaf, "BTAF"...)
	btaf = binary.LittleEndian.AppendUint32(btaf, uint32(12+16*n))
	btaf = binary.LittleEndian.AppendUint32(btaf, uint32(n))
	for i, f := range files {
		otaf = binary.LittleEndian.AppendUint32(otaf, uint32(16*i))
		start := len(data)
		data = append(data, f...)
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
		btaf = binary.LittleEndian.AppendUint32(btaf, 1)
		btaf = binary.LittleEndian.AppendUint32(btaf, uint32(start))
		btaf = binary.LittleEndian.AppendUint32(btaf, uint32(len(data)))
		btaf = binary.LittleEndian.AppendUint32(btaf, uint32(len(f)))
	}
	fimb := append([]byte("BMIF"), 12, 0, 0, 0)
	fimb = binary.LittleEndian.AppendUint32(fimb, uint32(len(data)))
	h := append([]byte("CRAG"), 0x1C, 0, 0, 0, 0xFF, 0xFE, 0, 4, 4, 0, 0, 0)
	dataOff := 0x1C + len(otaf) + len(btaf) + len(fimb)
	h = binary.LittleEndian.AppendUint32(h, uint32(dataOff))
	h = binary.LittleEndian.AppendUint32(h, uint32(dataOff+len(data)))
	h = binary.LittleEndian.AppendUint32(h, 0)
	out := append(h, otaf...)
	out = append(out, btaf...)
	out = append(out, fimb...)
	return append(out, data...)
}

// zone : données d'une zone avec un bloc de rencontres (une espèce pour deux cases, case 1 vide).
func zone() []byte {
	d := make([]byte, 0x20+blockSize+8)
	binary.LittleEndian.PutUint32(d[0x10:], 0x10)
	for s := 0; s < slots; s++ {
		if s == 1 {
			continue
		}
		p := 0x20 + 4*s
		binary.LittleEndian.PutUint16(d[p:], uint16(10+s/2)|1<<11)
		d[p+2], d[p+3] = 2, 3
	}
	return d
}

func TestRandomize(t *testing.T) {
	files := make([][]byte, 361)
	for i := range files {
		files[i] = CompressLZ11([]byte{1, 2, 3}) // zones sans rencontres
	}
	files[259] = CompressLZ11(zone())
	files[12] = CompressLZ11(zone())
	files[360] = []byte("en-têtes")
	in := garcOf(files)
	out, rep, err := Randomize(in, 42)
	if err != nil || rep.Zones != 2 || rep.Slots != 2*(slots-1) {
		t.Fatalf("%v %+v", err, rep)
	}
	again, _, _ := Randomize(in, 42)
	other, _, _ := Randomize(in, 43)
	if !bytes.Equal(out, again) || bytes.Equal(out, other) {
		t.Fatal("même graine, même archive ; autre graine, autre archive")
	}
	got, err := romread.Garc(out)
	if err != nil || len(got) != 361 || string(got[360]) != "en-têtes" {
		t.Fatalf("archive relue : %v", err)
	}
	d, err := gfx.Decompress(got[259])
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint16]bool{}
	for s := 0; s < slots; s++ {
		p := 0x20 + 4*s
		v := binary.LittleEndian.Uint16(d[p:])
		sp := v & 0x7FF
		switch {
		case s == 1:
			if v != 0 {
				t.Fatal("case vide remplie")
			}
			continue
		case sp == 0 || legendary[sp] || v>>11 != 0 || d[p+2] != 2 || d[p+3] != 3:
			t.Fatalf("case %d : %04X niveaux %d-%d", s, v, d[p+2], d[p+3])
		case sp != SpeciesFor(42, 259, s&^1): // première case de son espèce d'origine
			t.Fatalf("case %d : espèce %d", s, sp)
		}
		seen[sp] = true
		if s%2 == 1 && sp != binary.LittleEndian.Uint16(d[0x20+4*(s-1):])&0x7FF && s != 1 {
			t.Fatalf("case %d : même espèce d'origine, espèces différentes", s)
		}
	}
	if len(seen) < 20 {
		t.Fatalf("trop peu d'espèces différentes : %d", len(seen))
	}
	if d2, _ := gfx.Decompress(got[12]); bytes.Equal(d2, d) {
		t.Fatal("deux zones identiques")
	}
}

// X et Y : mêmes tables aux exclusivités près (une espèce à la place d'une autre, aux mêmes cases).
// Avec la même graine, les deux jeux doivent tirer exactement les mêmes Pokémon.
func TestRandomizeSameForXAndY(t *testing.T) {
	build := func(excl uint16) []byte {
		files := make([][]byte, 361)
		for i := range files {
			files[i] = CompressLZ11([]byte{1, 2, 3})
		}
		z := zone()
		for _, s := range []int{6, 7, 30} { // l'exclusivité de la version, sur trois cases
			binary.LittleEndian.PutUint16(z[0x20+4*s:], excl|1<<11)
		}
		files[259] = CompressLZ11(z)
		files[360] = []byte("en-têtes")
		return garcOf(files)
	}
	x, _, err := Randomize(build(127), 42) // Scarabrute
	if err != nil {
		t.Fatal(err)
	}
	y, _, _ := Randomize(build(214), 42) // Scarhino
	if !bytes.Equal(x, y) {
		t.Fatal("même graine, X et Y : Pokémon différents")
	}
}

// evoGarc : table des évolutions simulée (1 -> 2 -> 3, 4 -> 5 -> 6, 10 -> 11 -> 12).
func evoGarc() []byte {
	files := make([][]byte, 722)
	for i := range files {
		files[i] = make([]byte, 0x30)
	}
	for _, e := range [][2]uint16{{1, 2}, {2, 3}, {4, 5}, {5, 6}, {10, 11}, {11, 12}} {
		binary.LittleEndian.PutUint16(files[e[0]][0:], 4) // niveau
		binary.LittleEndian.PutUint16(files[e[0]][2:], 16)
		binary.LittleEndian.PutUint16(files[e[0]][4:], e[1])
	}
	return garcOf(files)
}

func TestOptions(t *testing.T) {
	st, err := Stages(evoGarc())
	if err != nil || st[1] != 0 || st[2] != 1 || st[3] != 2 || st[12] != 2 || st[25] != 0 {
		t.Fatalf("stades : %v", err)
	}
	if b, err := StarterBases(evoGarc()); err != nil || len(b) != 3 || b[0] != 1 || b[1] != 4 || b[2] != 10 {
		t.Fatalf("starters possibles : %v %v", b, err)
	}
	if _, err := Stages(garcOf(make([][]byte, 722))); err == nil {
		t.Fatal("table vide acceptée")
	}
	if o, err := ParseOptions("stade legendaires"); err != nil || o.String() != "stade,legendaires" {
		t.Fatalf("options : %v %v", o, err)
	}
	if o, _ := ParseOptions("sans-sauvages dresseurs"); !o.NoWild || o.String() != "dresseurs,sans-sauvages" || !strings.HasPrefix(o.Describe(), "Pokémon sauvages du jeu") {
		t.Fatalf("sans-sauvages : %+v", o)
	}
	if _, err := ParseOptions("n'importe"); err == nil {
		t.Fatal("option inconnue acceptée")
	}
	files := make([][]byte, 361)
	for i := range files {
		files[i] = CompressLZ11([]byte{1, 2, 3})
	}
	files[259] = CompressLZ11(zone()) // espèces d'origine 10 à 56 : 10 base, 11 stade 1, 12 stade 2
	in := garcOf(files)
	check := func(o Options, ok func(orig, sp uint16) bool) {
		out, _, err := RandomizeWith(in, 42, o, st)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := romread.Garc(out)
		d, _ := gfx.Decompress(got[259])
		for s := 0; s < slots; s++ {
			if s == 1 {
				continue
			}
			sp := binary.LittleEndian.Uint16(d[0x20+4*s:]) & 0x7FF
			if !ok(uint16(10+s/2), sp) {
				t.Fatalf("%+v : case %d, %d remplacé par %d (stade %d)", o, s, 10+s/2, sp, st[sp])
			}
		}
	}
	check(Options{Stage: "base"}, func(orig, sp uint16) bool { return st[sp] == 0 && !legendary[sp] })
	check(Options{Stage: "stade"}, func(orig, sp uint16) bool { return st[sp] == st[orig] })
	if _, _, err := RandomizeWith(in, 42, Options{Stage: "base"}, nil); err == nil {
		t.Fatal("option base sans table des évolutions acceptée")
	}
	// Par défaut : même résultat qu'avant les options.
	a, _, _ := Randomize(in, 42)
	b, _, _ := RandomizeWith(in, 42, Options{}, st)
	if !bytes.Equal(a, b) {
		t.Fatal("options par défaut : tirage changé")
	}
}
