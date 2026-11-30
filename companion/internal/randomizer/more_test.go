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
