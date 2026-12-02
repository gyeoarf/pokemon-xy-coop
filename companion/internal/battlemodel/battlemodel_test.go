package battlemodel

import (
	"bytes"
	"math"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Données entièrement synthétiques : aucun fichier du jeu dans les tests.

func garcOf(files ...[]byte) []byte {
	out, _, err := AppendGarc(emptyGarc(), files)
	if err != nil {
		panic(err)
	}
	return out
}

func emptyGarc() []byte {
	h := make([]byte, 0x1C)
	copy(h, "CRAG")
	le.PutUint32(h[4:], 0x1C)
	le.PutUint32(h[8:], 0x0400FEFF)
	fato := append([]byte("OTAF"), le.AppendUint32(nil, 12)...)
	fato = append(fato, 0, 0, 0xFF, 0xFF)
	fatb := append([]byte("BTAF"), le.AppendUint32(nil, 12)...)
	fatb = le.AppendUint32(fatb, 0)
	fimb := append([]byte("BMIF"), le.AppendUint32(nil, 12)...)
	fimb = le.AppendUint32(fimb, 0)
	d := append(append(append(h, fato...), fatb...), fimb...)
	le.PutUint32(d[0x10:], uint32(len(d)))
	le.PutUint32(d[0x14:], uint32(len(d)))
	return d
}

func TestAppendGarc(t *testing.T) {
	g := garcOf([]byte("un"), []byte("deux!"))
	g2, first, err := AppendGarc(g, [][]byte{[]byte("trois"), bytes.Repeat([]byte{7}, 9)})
	if err != nil || first != 2 {
		t.Fatalf("first=%d err=%v", first, err)
	}
	subs, err := romread.Garc(g2)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"un", "deux!", "trois", string(bytes.Repeat([]byte{7}, 9))}
	if len(subs) != len(want) {
		t.Fatalf("%d entrées", len(subs))
	}
	for i, w := range want {
		if string(subs[i]) != w {
			t.Errorf("entrée %d = %q", i, subs[i])
		}
	}
	if le.Uint32(g2[0x14:]) != uint32(len(g2)) || le.Uint32(g2[0x18:]) != 9 {
		t.Error("en-tête GARC")
	}
}

func TestMMContainer(t *testing.T) {
	a, b := bytes.Repeat([]byte{1}, 0x90), []byte{2, 3, 4}
	m := MM(a, b)
	if string(m[:2]) != "MM" || len(m)%0x80 != 0 {
		t.Fatal("en-tête MM")
	}
	c, err := Container(m)
	if err != nil || len(c) != 2 {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(c[0], a) || !bytes.HasPrefix(c[1], b) || le.Uint32(m[4:]) != 0x80 || le.Uint32(m[8:]) != 0x180 {
		t.Error("sous-fichiers du MM")
	}
}

func fl(v float32) []byte { return le.AppendUint32(nil, math.Float32bits(v)) }

func readF(b []byte, i int) float32 { return math.Float32frombits(le.Uint32(b[4*i:])) }

// Os 0 : translation (5 constante, 6 liste à 1 image clé, 0 zéro), rotation absente, échelle absente ;
// os 1 : translation constante (ne doit pas changer).
func TestMotionScaleCreatesScale(t *testing.T) {
	mo := &motion{frames: 10, octs: []int{0, 1, 5, 6, 0, 1, 1, 5, 0, 0, 1, 1}, kfl: [][]int{{4}}}
	mo.data = append(mo.data, fl(2)...)
	mo.data = append(mo.data, fl(1)...)
	mo.data = append(mo.data, fl(3)...)
	mo.data = append(mo.data, fl(5)...)
	mo.data = append(mo.data, fl(9)...) // os 1
	out, err := MotionScale(mo.build(), 0.5)
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseMotion(out)
	if err != nil {
		t.Fatal(err)
	}
	wantO := []int{0, 1, 5, 6, 0, 1, 5, 5, 5, 5, 0, 0, 1, 1}
	if len(p.octs) != len(wantO) {
		t.Fatalf("octals %v", p.octs)
	}
	for i := range wantO {
		if p.octs[i] != wantO[i] {
			t.Fatalf("octals %v", p.octs)
		}
	}
	want := []float32{1, 0.5, 1.5, 2.5, 0.5, 0.5, 0.5, 9}
	for i, w := range want {
		if readF(p.data, i) != w {
			t.Errorf("donnée %d = %v, attendu %v", i, readF(p.data, i), w)
		}
	}
	if len(p.kfl) != 1 || p.kfl[0][0] != 4 || p.frames != 10 {
		t.Error("images clés")
	}
}

func TestMotionScaleTruncated(t *testing.T) {
	mo := &motion{frames: 2, octs: []int{0, 1, 5, 5, 5}}
	if _, err := MotionScale(mo.build(), 2); err == nil {
		t.Error("animation tronquée acceptée")
	}
}

func TestPackRoundTrip(t *testing.T) {
	skel := []byte("squelette")
	idle := (&motion{frames: 1, octs: []int{0, 1, 5, 1, 1, 1, 1, 1, 1}, data: fl(4)}).build()
	p, err := PackMulti(map[int][]byte{0: skel, 1: idle}, []byte{9, 8, 7, 6}, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	items, extra, err := PackEntries(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(extra, []byte{9, 8, 7, 6}) || len(items) != 2 || !bytes.HasPrefix(items[0], skel) || !bytes.Equal(items[1], idle) {
		t.Fatalf("paquet relu : %v %v", extra, items)
	}
	p2, err := PackMulti(items, extra, 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	it2, _, _ := PackEntries(p2)
	if !bytes.HasPrefix(it2[0], skel) {
		t.Error("le squelette ne doit pas être mis à l'échelle")
	}
	m, _ := parseMotion(it2[1])
	if readF(m.data, 0) != 8 {
		t.Errorf("translation de l'os 0 = %v", readF(m.data, 0))
	}
	if _, _, err := PackEntries([]byte{200, 0, 0, 0}); err == nil {
		t.Error("table hors du fichier acceptée")
	}
}

// fakeBCH : contenu de 0x30 octets (dictionnaires), chaînes, une relocation contenu → chaînes.
func fakeBCH(strs string, models uint32, texDict bool) []byte {
	c := make([]byte, 0x40)
	le.PutUint32(c[4:], models)
	if texDict {
		le.PutUint32(c[0x24:], 0x30)
		le.PutUint32(c[0x28:], 1)
		le.PutUint32(c[0x2C:], 0x34)
	}
	h := &bch{ver: [4]byte{7, 0, 0, 0}}
	h.sec[secContents] = c
	h.sec[secStrings] = []byte(strs)
	h.sec[secCommands] = make([]byte, 8)
	h.sec[secRaw] = make([]byte, 0x80)
	le.PutUint32(c[0x38:], 0) // pointe sur la chaîne 0
	h.rel = []uint32{1<<25 | 0x38}
	if texDict {
		h.rel = append(h.rel, 0x24>>2, 0x2C>>2)
	}
	h.uninit = [2]uint32{0x11, 0x22}
	return h.build()
}

func TestMerge(t *testing.T) {
	model := fakeBCH("pm0653_00\x00", 1, false)
	tex := fakeBCH("tex\x00", 0, true)
	out, err := Merge(model, tex)
	if err != nil {
		t.Fatal(err)
	}
	h, err := parseBCH(out)
	if err != nil {
		t.Fatal(err)
	}
	c := h.sec[secContents]
	if le.Uint32(c[0x24:]) != 0x40+0x30 || le.Uint32(c[0x28:]) != 1 || le.Uint32(c[0x2C:]) != 0x40+0x34 {
		t.Errorf("dictionnaire des textures : %x %x %x", le.Uint32(c[0x24:]), le.Uint32(c[0x28:]), le.Uint32(c[0x2C:]))
	}
	// La relocation des textures vers « tex » pointe maintenant après les chaînes du modèle.
	if le.Uint32(c[0x40+0x38:]) != uint32(len("pm0653_00\x00")) {
		t.Errorf("chaîne des textures : %d", le.Uint32(c[0x40+0x38:]))
	}
	if h.uninit != [2]uint32{0x11, 0x22} {
		t.Error("champs UnInit du modèle perdus")
	}
	if _, err := Merge(tex, tex); err == nil {
		t.Error("modèle avec textures accepté")
	}
}

type fakeEntries [][]byte

func (f fakeEntries) Len() int { return len(f) }
func (f fakeEntries) Entry(i, n int) ([]byte, error) {
	if n > 0 && n < len(f[i]) {
		return f[i][:n], nil
	}
	return f[i], nil
}

func container(magic string, files ...[]byte) []byte {
	n := len(files)
	head := append([]byte(magic), byte(n), byte(n>>8))
	off := 4 + 4*(n+1)
	var body []byte
	for _, f := range files {
		head = le.AppendUint32(head, uint32(off+len(body)))
		body = append(body, f...)
	}
	head = le.AppendUint32(head, uint32(off+len(body)))
	return append(head, body...)
}

func TestIndex(t *testing.T) {
	// Table : espèce 1 rang 0 (1 modèle), espèce 2 rang 1, espèce 3 sans modèle, espèce 4 rang 2.
	table := []byte{0, 0, 1, 0, 1, 0, 1, 0, 0, 0, 0, 0, 2, 0, 3, 0}
	g := make(fakeEntries, 4+8*5)
	g[0] = table
	idx, err := Index(g, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx) != 3 || idx[Form{1, 0}] != 4 || idx[Form{2, 0}] != 12 || idx[Form{4, 0}] != 20 {
		t.Errorf("index %v", idx)
	}
	if _, err := Index(fakeEntries{{}}, nil); err == nil {
		t.Error("table vide acceptée")
	}
}

func TestEntries(t *testing.T) {
	tpl := make([]byte, 0x18)
	le.PutUint16(tpl, TemplateModel)
	le.PutUint32(tpl[0x14:], 260)
	tpl[8] = 0x42
	in := &Installed{Base: 286, Forms: map[Form]int{{653, 0}: 0, {6, 0}: 5}}
	e, m, err := in.Entries(tpl)
	if err != nil {
		t.Fatal(err)
	}
	x := e[m[Form{6, 0}]]
	if m[Form{6, 0}] != 0x1805 || le.Uint16(x) != 0x1805 || le.Uint32(x[0x14:]) != 291 || x[8] != 0x42 {
		t.Errorf("entrée %x", x)
	}
	if le.Uint16(tpl) != TemplateModel {
		t.Error("patron modifié")
	}
	if _, _, err := in.Entries(nil); err == nil {
		t.Error("patron absent accepté")
	}
}

// BCH de textures fabriqué : RGBA8 64×64 (réduite de f), ETC1 32×32 (gardée), RGB8 64×64 (réduite de body).
func TestTextureList(t *testing.T) {
	h := &bch{}
	copy(h.ver[:], []byte{7, 0, 0, 0})
	c := make([]byte, 0xA0)
	le.PutUint32(c[0x24:], 0x30) // table des textures
	le.PutUint32(c[0x28:], 3)
	var cmd []byte
	put := func(v ...uint32) int {
		o := len(cmd)
		for _, x := range v {
			cmd = le.AppendUint32(cmd, x)
		}
		return o
	}
	tex := []struct {
		f    byte
		w, h int
		addr uint32
	}{{0, 64, 64, 0}, {12, 32, 32, 64 * 64 * 4}, {1, 64, 64, 64*64*4 + 512}}
	for i, x := range tex {
		rec := 0x40 + i*0x20
		le.PutUint32(c[0x30+4*i:], uint32(rec))
		o := put(uint32(x.w)<<16|uint32(x.h), 0x82, x.addr, 0x85)
		for k := 0; k < 3; k++ {
			le.PutUint32(c[rec+8*k:], uint32(o))
			le.PutUint32(c[rec+8*k+4:], 4)
		}
		c[rec+24] = x.f
	}
	h.sec[secContents], h.sec[secCommands] = c, cmd
	h.sec[secRaw] = make([]byte, 64*64*4+32*32/2+64*64*3)
	for i := range h.sec[secRaw] {
		h.sec[secRaw][i] = byte(i * 7)
	}
	b := h.build()
	list, err := TextureList(b, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].Bytes != 16384 || list[0].Factor != 4 || list[1].Bytes != 512 || list[1].Factor != 1 || FormatName(list[1].Format) != "ETC1" || list[2].Factor != 2 || FormatName(list[2].Format) != "RGB8" {
		t.Fatalf("textures : %+v", list)
	}
	s, err := ShrinkTextures(b, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	// RGBA8 au quart de côté (1024), ETC1 gardée (512, alignée sur 0x80), RGB8 à la moitié (32×32×3).
	if sz, _, _ := SectionSizes(s); sz[secRaw] != 1024+512+32*32*3 {
		t.Fatalf("section brute après réduction : %d", sz[secRaw])
	}
}

// Une texture unie reste unie après réduction, quel que soit le nombre d'octets par pixel.
func TestShrinkTiledUniform(t *testing.T) {
	for _, bpp := range []int{1, 2, 3, 4} {
		px := make([]byte, 32*32*bpp)
		for i := range px {
			px[i] = byte(10 * (i%bpp + 1))
		}
		out := shrinkTiled(px, 32, 32, 4, bpp)
		if len(out) != 8*8*bpp {
			t.Fatalf("%d octets par pixel : taille %d", bpp, len(out))
		}
		for i, v := range out {
			if v != byte(10*(i%bpp+1)) {
				t.Fatalf("%d octets par pixel : octet %d = %d", bpp, i, v)
			}
		}
	}
}
