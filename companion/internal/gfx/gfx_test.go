package gfx

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"
	"unicode/utf16"
)

func TestLZ11(t *testing.T) {
	// "ABCABCABCABC" : 3 littéraux puis un renvoi de 9 octets à distance 3 (forme courte).
	d := []byte{0x11, 12, 0, 0, 0x10, 'A', 'B', 'C', 0x80, 0x02}
	got, err := Decompress(d)
	if err != nil || string(got) != "ABCABCABCABC" {
		t.Fatalf("LZ11 = %q, %v", got, err)
	}
	// forme à 3 octets : 0x11 + 3 = 20 octets répétés.
	d = []byte{0x11, 21, 0, 0, 0x40, 'Z', 0x00, 0x30, 0x00}
	got, err = Decompress(d)
	if err != nil || !bytes.Equal(got, bytes.Repeat([]byte("Z"), 21)) {
		t.Fatalf("LZ11 long = %q, %v", got, err)
	}
	if _, err := Decompress([]byte{0x11, 50, 0, 0, 0x80, 0x20, 0x09}); err == nil {
		t.Fatal("renvoi avant le début accepté")
	}
}

func TestLZ10(t *testing.T) {
	d := []byte{0x10, 8, 0, 0, 0x20, 'x', 'y', 0x30, 0x01}
	got, err := Decompress(d)
	if err != nil || string(got) != "xyxyxyxy" {
		t.Fatalf("LZ10 = %q, %v", got, err)
	}
}

// encode : inverse du rangement en tuiles, pour vérifier le décodage.
func encodeRGBA8(w, h int, px func(x, y int) color.NRGBA) []byte {
	var out []byte
	for ty := 0; ty < h; ty += 8 {
		for tx := 0; tx < w; tx += 8 {
			for k := 0; k < 64; k++ {
				c := px(tx+mortonX(k), ty+mortonY(k))
				out = append(out, c.A, c.B, c.G, c.R)
			}
		}
	}
	return out
}

func TestTilesRGBA8(t *testing.T) {
	px := func(x, y int) color.NRGBA { return color.NRGBA{uint8(x), uint8(y), uint8(x ^ y), 200} }
	data := encodeRGBA8(16, 16, px)
	img, err := DecodeRaw(data, 12, 10, 16, 16, RGBA8, false)
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Dx() != 12 || img.Rect.Dy() != 10 {
		t.Fatalf("taille %v", img.Rect)
	}
	for y := 0; y < 10; y++ {
		for x := 0; x < 12; x++ {
			if got := img.NRGBAAt(x, y); got != px(x, y) {
				t.Fatalf("(%d,%d) = %v, attendu %v", x, y, got, px(x, y))
			}
		}
	}
	flipped, _ := DecodeRaw(data, 16, 16, 16, 16, RGBA8, true)
	if flipped.NRGBAAt(3, 0) != px(3, 15) {
		t.Fatal("retournement vertical faux")
	}
	if _, err := DecodeRaw(data[:100], 16, 16, 16, 16, RGBA8, false); err == nil {
		t.Fatal("données trop courtes acceptées")
	}
}

func TestPixelFormats(t *testing.T) {
	le16 := func(v uint16) []byte { return []byte{byte(v), byte(v >> 8)} }
	for _, c := range []struct {
		f    int
		d    []byte
		want color.NRGBA
	}{
		{RGB565, le16(0xF800), color.NRGBA{255, 0, 0, 255}},
		{RGB565, le16(0x07E0), color.NRGBA{0, 255, 0, 255}},
		{RGBA5551, le16(0x003F), color.NRGBA{0, 0, 255, 255}},
		{RGBA4, le16(0xF00F), color.NRGBA{255, 0, 0, 255}},
		{RGB8, []byte{1, 2, 3}, color.NRGBA{3, 2, 1, 255}},
		{LA8, []byte{9, 200}, color.NRGBA{200, 200, 200, 9}},
		{LA4, []byte{0xF0}, color.NRGBA{255, 255, 255, 0}},
		{A4, []byte{0x0F}, color.NRGBA{255, 255, 255, 255}},
	} {
		if got := pixel(c.d, 0, c.f); got != c.want {
			t.Errorf("%s : %v, attendu %v", FormatNames[c.f], got, c.want)
		}
	}
	if got := pixel([]byte{0xF0}, 1, L4); got.R != 255 {
		t.Errorf("L4 pixel impair : %v", got)
	}
}

func TestETC1Block(t *testing.T) {
	// Mode individuel, table 0 (2, 8). Base 1 = (0x8,0x8,0x8)*17 = 136, base 2 = (0x4,..)*17 = 68.
	// Indices : pixel (0,0) -> 0 (+2), pixel (0,1) -> lsb 1 (+8), pixel (0,2) -> msb 1 (-2),
	// pixel (3,3) -> msb+lsb (-8) dans le sous-bloc 2.
	var w uint64
	w |= 0x8<<60 | 0x4<<56 | 0x8<<52 | 0x4<<48 | 0x8<<44 | 0x4<<40
	w |= 1 << 1        // (0,1) lsb
	w |= 1 << (2 + 16) // (0,2) msb
	k := uint(3*4 + 3)
	w |= 1<<k | 1<<(k+16)
	b := etcBlock(w)
	for _, c := range []struct {
		x, y int
		v    uint8
	}{{0, 0, 138}, {0, 1, 144}, {0, 2, 134}, {3, 3, 60}, {2, 0, 70}} {
		if got := b[c.x][c.y]; got.R != c.v || got.G != c.v || got.B != c.v {
			t.Errorf("(%d,%d) = %v, attendu %d", c.x, c.y, got, c.v)
		}
	}
	// Mode différentiel : base 5 bits 16 -> 132, delta -1 -> 15 -> 123 ; flip : sous-bloc 2 si y >= 2.
	w = 1<<33 | 1<<32 | 16<<59 | 7<<56 | 16<<51 | 7<<48 | 16<<43 | 7<<40
	b = etcBlock(w)
	if b[3][0].R != 134 || b[0][3].R != 125 {
		t.Errorf("différentiel : %v %v", b[3][0], b[0][3])
	}
}

func TestETC1A4Tiles(t *testing.T) {
	// 8x8 : 4 blocs ETC1A4 ; alpha 0xF partout sauf le bloc 2 (en bas à gauche) à 0.
	var data []byte
	for blk := 0; blk < 4; blk++ {
		a := ^uint64(0)
		if blk == 2 {
			a = 0
		}
		data = binary.LittleEndian.AppendUint64(data, a)
		data = binary.LittleEndian.AppendUint64(data, uint64(blk)<<60)
	}
	img, err := DecodeRaw(data, 8, 8, 8, 8, ETC1A4, false)
	if err != nil {
		t.Fatal(err)
	}
	if img.NRGBAAt(0, 0).A != 255 || img.NRGBAAt(1, 5).A != 0 || img.NRGBAAt(5, 5).A != 255 {
		t.Fatal("alpha des blocs mal placé")
	}
	if img.NRGBAAt(5, 1).R != 1*17+2 { // bloc 1 = en haut à droite, base R 1
		t.Fatalf("bloc 1 : %v", img.NRGBAAt(5, 1))
	}
}

func TestDarc(t *testing.T) {
	// racine, dossier « timg » (entrées 1..2), fichier « a.bclim » dedans, fichier « b » à la racine.
	name := func(s string) []byte {
		var b []byte
		for _, u := range utf16.Encode([]rune(s)) {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
		return append(b, 0, 0)
	}
	names := append(append(append(name(""), name("timg")...), name("a.bclim")...), name("b")...)
	offs := []uint32{0, 2, 12, 28}
	tab := 0x1C
	entries := [][3]uint32{{0x01000000 | offs[0], 0, 4}, {0x01000000 | offs[1], 0, 3}, {offs[2], 0, 3}, {offs[3], 0, 2}}
	dataOff := tab + 12*4 + len(names)
	entries[2][1] = uint32(dataOff)
	entries[3][1] = uint32(dataOff + 3)
	d := make([]byte, 0x1C)
	copy(d, "darc")
	binary.LittleEndian.PutUint32(d[0x10:], uint32(tab))
	for _, e := range entries {
		for _, v := range e {
			d = binary.LittleEndian.AppendUint32(d, v)
		}
	}
	d = append(d, names...)
	d = append(d, "xyzhi"...)
	files, err := Darc(d)
	if err != nil {
		t.Fatal(err)
	}
	if string(files["timg/a.bclim"]) != "xyz" || string(files["b"]) != "hi" || len(files) != 2 {
		t.Fatalf("fichiers : %q", files)
	}
}

func TestParseCLIM(t *testing.T) {
	pix := make([]byte, 16*8*2)
	foot := make([]byte, 0x28)
	copy(foot, "CLIM")
	binary.LittleEndian.PutUint16(foot[4:], 0xFEFF)
	binary.LittleEndian.PutUint16(foot[6:], 0x14)
	copy(foot[0x14:], "imag")
	binary.LittleEndian.PutUint16(foot[0x1C:], 13)
	binary.LittleEndian.PutUint16(foot[0x1E:], 7)
	binary.LittleEndian.PutUint32(foot[0x20:], RGB565)
	tex, err := ParseLIM(append(pix, foot...))
	if err != nil || tex.Width != 13 || tex.Height != 7 || tex.Format != RGB565 || len(tex.Data) != len(pix) {
		t.Fatalf("%+v %v", tex, err)
	}
	img, err := tex.Decode(false)
	if err != nil || img.Rect.Dx() != 13 {
		t.Fatal(err)
	}
}

// clim fabrique un BCLIM minimal : données puis pied « CLIM » + « imag ».
func clim(data []byte, w, h, format int) []byte {
	foot := make([]byte, 0x28)
	copy(foot, "CLIM")
	le.PutUint16(foot[4:], 0xFEFF)
	le.PutUint16(foot[6:], 0x14)
	le.PutUint32(foot[0x0C:], uint32(len(data)+0x28))
	copy(foot[0x14:], "imag")
	le.PutUint32(foot[0x18:], 0x10)
	le.PutUint16(foot[0x1C:], uint16(w))
	le.PutUint16(foot[0x1E:], uint16(h))
	le.PutUint32(foot[0x20:], uint32(format))
	le.PutUint32(foot[0x24:], uint32(len(data)))
	return append(append([]byte{}, data...), foot...)
}

func TestPackNomsEtImages(t *testing.T) {
	names := []string{"ecran.bclyt", "carte.bclim", "barre.bclim"}
	d := make([]byte, 4+0x40*len(names))
	le.PutUint32(d, uint32(len(names)))
	for i, n := range names {
		copy(d[4+0x40*i:], n)
	}
	d = append(d, make([]byte, 0x30)...) // table interne ignorée
	d = append(d, []byte("CLYT....mise en page")...)
	d = append(d, clim(make([]byte, 64), 8, 8, L8)...)
	d = append(d, 0, 0, 0, 0)
	d = append(d, clim(make([]byte, 128), 16, 8, L8)...)
	files, err := Pack(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Name != "carte.bclim" || files[1].Name != "barre.bclim" {
		t.Fatalf("fichiers inattendus : %+v", files)
	}
	tex, err := ParseLIM(files[1].Data)
	if err != nil || tex.Width != 16 || tex.Height != 8 || len(tex.Data) != 128 {
		t.Fatalf("seconde image mal découpée : %+v %v", tex, err)
	}
	if _, err := Pack([]byte("darc et autre chose")); err == nil {
		t.Fatal("un fichier quelconque ne doit pas passer pour un paquet")
	}
}

func TestIconeAPalette(t *testing.T) {
	// 2 couleurs : indice 0 transparent, indice 1 rouge opaque ; image 8x8, pixels 0 et 1 = 0 puis 1.
	data := make([]byte, 4+4+32)
	le.PutUint16(data, 2)
	le.PutUint16(data[2:], 2)
	le.PutUint16(data[4:], 0)
	le.PutUint16(data[6:], 0xF801)
	data[8] = 0x01 // demi-octet fort d'abord : pixel 0 = 0, pixel 1 = 1
	tex, err := ParseLIM(clim(data, 8, 8, RGBA5551))
	if err != nil || !tex.Paletted() {
		t.Fatalf("icône à palette non reconnue : %v", err)
	}
	img, err := tex.Decode(false)
	if err != nil {
		t.Fatal(err)
	}
	if a := img.NRGBAAt(0, 0); a.A != 0 {
		t.Fatalf("pixel 0 attendu transparent : %+v", a)
	}
	if b := img.NRGBAAt(1, 0); b.R != 255 || b.G != 0 || b.A != 255 {
		t.Fatalf("pixel 1 attendu rouge : %+v", b)
	}
	if plain, _ := ParseLIM(clim(make([]byte, 128), 8, 8, RGBA5551)); plain.Paletted() {
		t.Fatal("une image RGBA5551 ordinaire ne doit pas être prise pour une icône à palette")
	}
}

func TestTM(t *testing.T) {
	d := []byte{'T', 'M', 2, 0, 12, 0, 0, 0, 15, 0, 0, 0, 'a', 'b', 'c', 'd', 'e'}
	items, err := TM(d)
	if err != nil || len(items) != 2 || string(items[0]) != "abc" || string(items[1]) != "de" {
		t.Fatalf("%q %v", items, err)
	}
	if _, err := TM([]byte("TM\x05\x00\x00\x00")); err == nil {
		t.Fatal("conteneur tronqué accepté")
	}
}
