package randomizer

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

func TestTrainers(t *testing.T) {
	td, tp := make([][]byte, 785), make([][]byte, 785)
	for i := range td {
		td[i], tp[i] = make([]byte, 20), nil
	}
	// Dresseur 37 : format 0, Zigzaton N.5. Dresseur 40 : format 3 (objet + attaques), 2 Pokémon.
	td[37][0], td[37][3] = 0, 1
	tp[37] = []byte{0, 0, 5, 0, 7, 1, 0, 0}
	td[40][0], td[40][3] = 3, 2
	for k := 0; k < 2; k++ {
		m := make([]byte, 18)
		m[1] = 0x12
		binary.LittleEndian.PutUint16(m[2:], uint16(20+k))
		binary.LittleEndian.PutUint16(m[4:], 448)
		binary.LittleEndian.PutUint16(m[6:], 1)
		binary.LittleEndian.PutUint16(m[8:], 99) // objet
		binary.LittleEndian.PutUint16(m[10:], 33)
		tp[40] = append(tp[40], m...)
	}
	a, b, n, err := RandomizeTrainers(garcOf(td), garcOf(tp), 5, Options{}, nil)
	if err != nil || n != 3 {
		t.Fatalf("%v %d", err, n)
	}
	gd, _ := romread.Garc(a)
	gp, _ := romread.Garc(b)
	if gd[37][0] != 0 || len(gp[37]) != 8 || binary.LittleEndian.Uint16(gp[37][2:]) != 5 {
		t.Fatalf("dresseur 37 : %x %x", gd[37], gp[37])
	}
	if gd[40][0] != 2 || len(gp[40]) != 20 {
		t.Fatalf("dresseur 40 : format %d, %d octets (attaques retirées, objet gardé)", gd[40][0], len(gp[40]))
	}
	for k := 0; k < 2; k++ {
		m := gp[40][10*k:]
		sp := binary.LittleEndian.Uint16(m[4:])
		if binary.LittleEndian.Uint16(m[2:]) != uint16(20+k) || binary.LittleEndian.Uint16(m[8:]) != 99 || m[1] != 0 ||
			binary.LittleEndian.Uint16(m[6:]) != 0 || sp == 0 || legendary[sp] {
			t.Fatalf("Pokémon %d : %x", k, m[:10])
		}
	}
}

// Un dresseur de X et son double de Y avec une exclusivité différente : mêmes Pokémon tirés.
func TestTrainersSameForXAndY(t *testing.T) {
	build := func(excl uint16) ([]byte, []byte) {
		td, tp := make([][]byte, 785), make([][]byte, 785)
		for i := range td {
			td[i] = make([]byte, 20)
		}
		td[12][3] = 2
		tp[12] = []byte{0, 0, 9, 0, byte(excl), byte(excl >> 8), 0, 0, 0, 0, 9, 0, 16, 0, 0, 0}
		return garcOf(td), garcOf(tp)
	}
	xd, xp := build(127)
	yd, yp := build(214)
	_, a, _, err := RandomizeTrainers(xd, xp, 5, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, b, _, _ := RandomizeTrainers(yd, yp, 5, Options{}, nil)
	if !bytes.Equal(a, b) {
		t.Fatal("même graine, X et Y : Pokémon de dresseur différents")
	}
}

// Dons de X et de Y : une espèce différente à la même place (statiques Xerneas/Yveltal compris).
func TestGiftsSameForXAndY(t *testing.T) {
	build := func(excl, legend uint16) ([]byte, []byte) {
		field := make([]byte, giftOff+giftN*giftSize+16)
		copy(field[0x80:], "CRO0")
		gifts := []uint16{650, 653, 656, 1, 4, 7, 345, 347, 138, 140, 142, 410, 408, 564, 566, 131, excl, 696, 698}
		for i, sp := range gifts {
			binary.LittleEndian.PutUint16(field[giftOff+i*giftSize:], sp)
		}
		for i, sp := range []uint16{143, legend, 150} {
			binary.LittleEndian.PutUint16(field[staticOff+i*staticSize:], sp)
		}
		sel := make([]byte, 0x400)
		binary.LittleEndian.PutUint32(sel[0xB8:], 0x40)
		for k := 0; k < 6; k++ {
			binary.LittleEndian.PutUint16(sel[0x50+k*0x54:], gifts[k])
		}
		return field, sel
	}
	bases := []uint16{1, 4, 7, 152, 155, 158, 252, 255, 258}
	xf, xs := build(127, 716)
	yf, ys := build(214, 717)
	fx, sx, _, err := RandomizeGifts(xf, xs, 9, Options{}, nil, bases)
	if err != nil {
		t.Fatal(err)
	}
	fy, sy, _, _ := RandomizeGifts(yf, ys, 9, Options{}, nil, bases)
	if !bytes.Equal(sx, sy) {
		t.Fatal("starters différents entre X et Y")
	}
	for i := 0; i < giftN; i++ {
		a, b := binary.LittleEndian.Uint16(fx[giftOff+i*giftSize:]), binary.LittleEndian.Uint16(fy[giftOff+i*giftSize:])
		if a != b {
			t.Fatalf("don %d : %d dans X, %d dans Y", i, a, b)
		}
	}
	for _, i := range []int{0, 2} { // Ronflex, Mewtwo ; Xerneas/Yveltal restent eux-mêmes
		a, b := binary.LittleEndian.Uint16(fx[staticOff+i*staticSize:]), binary.LittleEndian.Uint16(fy[staticOff+i*staticSize:])
		if a != b {
			t.Fatalf("statique %d : %d dans X, %d dans Y", i, a, b)
		}
	}
}

func TestGiftsStoryOption(t *testing.T) {
	field := make([]byte, giftOff+giftN*giftSize+16)
	copy(field[0x80:], "CRO0")
	for i := 0; i < giftN; i++ {
		binary.LittleEndian.PutUint16(field[giftOff+i*giftSize:], uint16(600+i))
	}
	binary.LittleEndian.PutUint16(field[staticOff:], 716)
	sel := make([]byte, 0x400)
	binary.LittleEndian.PutUint32(sel[0xB8:], 0x40)
	for k := 0; k < 6; k++ {
		binary.LittleEndian.PutUint16(sel[0x50+k*0x54:], uint16(600+k))
	}
	f, _, _, err := RandomizeGifts(field, sel, 3, Options{}, nil, nil)
	if err != nil || binary.LittleEndian.Uint16(f[staticOff:]) != 716 {
		t.Fatalf("sans option, Xerneas doit rester : %v", err)
	}
	o, _ := ParseOptions("starters,histoire")
	f, _, _, _ = RandomizeGifts(field, sel, 3, o, nil, nil)
	if v := binary.LittleEndian.Uint16(f[staticOff:]); v == 716 || legendary[v] {
		t.Fatalf("option histoire : Xerneas devenu %d", v)
	}
	if o.String() != "starters,histoire" {
		t.Fatalf("options : %s", o.String())
	}
}

func TestGifts(t *testing.T) {
	field := make([]byte, giftOff+giftN*giftSize+16)
	copy(field[0x80:], "CRO0")
	gifts := []uint16{650, 653, 656, 1, 4, 7, 345, 347, 138, 140, 142, 410, 408, 564, 566, 131, 448, 696, 698}
	for i, sp := range gifts {
		binary.LittleEndian.PutUint16(field[giftOff+i*giftSize:], sp)
		field[giftOff+i*giftSize+5] = 5
	}
	statics := []uint16{143, 717, 716}
	for i, sp := range statics {
		binary.LittleEndian.PutUint16(field[staticOff+i*staticSize:], sp)
	}
	sel := make([]byte, 0x400)
	binary.LittleEndian.PutUint32(sel[0xB8:], 0x40)
	for k := 0; k < 6; k++ {
		binary.LittleEndian.PutUint16(sel[0x50+k*0x54:], gifts[k])
	}
	bases := []uint16{1, 4, 7, 152, 155, 158, 252, 255, 258}
	f, s, n, err := RandomizeGifts(field, sel, 9, Options{}, nil, bases)
	if err != nil || n != 19+3 {
		t.Fatalf("%v %d", err, n)
	}
	seen := map[uint16]bool{}
	for i := range gifts {
		v := binary.LittleEndian.Uint16(f[giftOff+i*giftSize:])
		if seen[v] {
			t.Fatalf("don %d : %d en double", i, v)
		}
		seen[v] = true
		if i < 6 && !slices.Contains(bases, v) {
			t.Fatalf("starter %d : %d n'est pas une forme de base à deux évolutions", i, v)
		}
	}
	// starters-hasard : tirés comme les autres dons, plus seulement parmi les formes de base à trois stades.
	fa, sa, _, err := RandomizeGifts(field, sel, 9, Options{Gifts: true, StarterAny: true}, nil, bases)
	if err != nil {
		t.Fatal(err)
	}
	out := 0
	for k := 0; k < 6; k++ {
		v := binary.LittleEndian.Uint16(fa[giftOff+k*giftSize:])
		if v != binary.LittleEndian.Uint16(sa[0x50+k*0x54:]) || legendary[v] {
			t.Fatalf("starters-hasard %d : %d", k, v)
		}
		if !slices.Contains(bases, v) {
			out++
		}
	}
	if out == 0 {
		t.Fatal("starters-hasard : seulement des formes de base à trois stades")
	}
	if o, err := ParseOptions("starters-hasard"); err != nil || !o.Gifts || !o.StarterAny || o.String() != "starters,starters-hasard" {
		t.Fatalf("option starters-hasard : %+v %v", o, err)
	}
	for k := 0; k < 6; k++ {
		a, b := binary.LittleEndian.Uint16(f[giftOff+k*giftSize:]), binary.LittleEndian.Uint16(s[0x50+k*0x54:])
		if a != b || a == gifts[k] && a != 0 && k == 0 && false {
			t.Fatalf("starter %d : %d dans les dons, %d à l'écran", k, a, b)
		}
	}
	if f[giftOff+5] != 5 {
		t.Fatal("niveau changé")
	}
	if binary.LittleEndian.Uint16(f[staticOff+staticSize:]) != 717 || binary.LittleEndian.Uint16(f[staticOff+2*staticSize:]) != 716 {
		t.Fatal("Xerneas et Yveltal doivent rester")
	}
	if bytes.Equal(f, field) {
		t.Fatal("rien changé")
	}
}

func TestTMPatch(t *testing.T) {
	code := make([]byte, 0x2000)
	copy(code[0x1000:], tmSig)
	off := 0x1000 + len(tmSig)
	for k := 0; k < tmCount; k++ {
		binary.LittleEndian.PutUint16(code[off+2*k:], uint16(400+k))
	}
	hms := []uint16{15, 19, 57, 70, 127}
	for k, m := range hms {
		binary.LittleEndian.PutUint16(code[off+2*(hmFirst+k):], m)
	}
	ips, table, err := TMPatch(code, 3)
	if err != nil {
		t.Fatal(err)
	}
	if string(ips[:5]) != "PATCH" || string(ips[len(ips)-3:]) != "EOF" || int(ips[5])<<16|int(ips[6])<<8|int(ips[7]) != off {
		t.Fatalf("IPS : %x", ips[:10])
	}
	seen := map[uint16]bool{}
	for k, m := range table {
		if k >= hmFirst && k <= hmLast {
			if m != hms[k-hmFirst] {
				t.Fatal("CS changée")
			}
			continue
		}
		if m == 0 || m > maxMove || m == 165 || seen[m] {
			t.Fatalf("CT %d : %d", k, m)
		}
		seen[m] = true
	}
	if _, _, err := TMPatch(make([]byte, 100), 3); err == nil {
		t.Fatal("code sans table accepté")
	}
}

func TestGiftsFixedLegendaries(t *testing.T) {
	field := make([]byte, giftOff+giftN*giftSize+16)
	copy(field[0x80:], "CRO0")
	for i := 0; i < giftN; i++ {
		binary.LittleEndian.PutUint16(field[giftOff+i*giftSize:], uint16(600+i))
	}
	statics := []uint16{143, 150, 718, 144}
	for i, sp := range statics {
		binary.LittleEndian.PutUint16(field[staticOff+i*staticSize:], sp)
	}
	sel := make([]byte, 0x400)
	binary.LittleEndian.PutUint32(sel[0xB8:], 0x40)
	for k := 0; k < 6; k++ {
		binary.LittleEndian.PutUint16(sel[0x50+k*0x54:], uint16(600+k))
	}
	static := func(f []byte, i int) uint16 { return binary.LittleEndian.Uint16(f[staticOff+i*staticSize:]) }
	for _, c := range []struct {
		opts  string
		check func(i int, v uint16) bool
	}{
		{"starters", func(i int, v uint16) bool { return !legendary[v] && v != statics[i] }},
		{"starters,fixes-inchanges", func(i int, v uint16) bool { return i == 0 && v != 143 || i > 0 && v == statics[i] }},
		{"starters,fixes-legendaires", func(i int, v uint16) bool { return i == 0 && !legendary[v] || i > 0 && legendary[v] }},
	} {
		o, err := ParseOptions(c.opts)
		if err != nil || o.String() != c.opts {
			t.Fatalf("%q : %v %q", c.opts, err, o.String())
		}
		f, _, _, err := RandomizeGifts(field, sel, 4, o, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i := range statics {
			if v := static(f, i); !c.check(i, v) {
				t.Fatalf("%s : fixe %d (%d) devenu %d", c.opts, i, statics[i], v)
			}
		}
	}
}

func TestTrainersMega(t *testing.T) {
	td, tp := make([][]byte, 785), make([][]byte, 785)
	for i := range td {
		td[i] = make([]byte, 20)
	}
	// Dresseur 188 : format 3, Lucario tenant la Lucarite, puis un Pokémon ordinaire.
	td[188][0], td[188][3] = 3, 2
	for k, it := range []uint16{673, 99} {
		m := make([]byte, 18)
		binary.LittleEndian.PutUint16(m[2:], 32)
		binary.LittleEndian.PutUint16(m[4:], []uint16{448, 20}[k])
		binary.LittleEndian.PutUint16(m[8:], it)
		tp[188] = append(tp[188], m...)
	}
	poke := func(o Options, k int) (sp, item uint16) {
		_, b, _, err := RandomizeTrainers(garcOf(td), garcOf(tp), 11, o, nil)
		if err != nil {
			t.Fatal(err)
		}
		g, _ := romread.Garc(b)
		m := g[188][10*k:]
		return binary.LittleEndian.Uint16(m[4:]), binary.LittleEndian.Uint16(m[8:])
	}
	if sp, it := poke(Options{Mega: "gardees"}, 0); sp != 448 || it != 673 {
		t.Fatalf("méga gardée : %d %d", sp, it)
	}
	if sp, _ := poke(Options{Mega: "gardees"}, 1); sp == 20 {
		t.Fatal("Pokémon ordinaire non tiré")
	}
	for seed := 0; seed < 20; seed++ {
		o := Options{Mega: "echange"}
		_, b, _, _ := RandomizeTrainers(garcOf(td), garcOf(tp), uint64(seed), o, nil)
		g, _ := romread.Garc(b)
		sp, it := binary.LittleEndian.Uint16(g[188][4:]), binary.LittleEndian.Uint16(g[188][8:])
		if !slices.Contains(megaStones[sp], it) || legendary[sp] {
			t.Fatalf("échange : %d avec l'objet %d", sp, it)
		}
	}
	if sp, it := poke(Options{}, 0); megaStones[sp] != nil && slices.Contains(megaStones[sp], it) && sp == 448 {
		t.Fatal("par défaut, le Pokémon méga est tiré comme les autres")
	}
}
