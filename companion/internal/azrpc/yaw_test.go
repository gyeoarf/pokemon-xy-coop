package azrpc

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestYawFromEuler(t *testing.T) {
	for _, c := range []struct{ rx, ry, want float32 }{
		{0, 0, 0},                       // vers le bas
		{math.Pi, 0, math.Pi},           // vers le haut : (pi, 0, pi) dans le jeu
		{-math.Pi, 0, math.Pi},          // idem, signe opposé
		{0, math.Pi / 2, math.Pi / 2},   // côté
		{0, -math.Pi / 2, -math.Pi / 2}, // autre côté
	} {
		if got := yawFromEuler(c.rx, c.ry); math.Abs(float64(got-c.want)) > 1e-5 {
			t.Errorf("yawFromEuler(%v, %v) = %v, attendu %v", c.rx, c.ry, got, c.want)
		}
	}
}

// Extérieur d'Illumis (rail) : la position vient de la matrice de l'acteur ; ailleurs, de l'emplacement.
func TestWorldPos(t *testing.T) {
	a := make([]byte, 0x11C)
	put := func(off int, v float32) { putF(a[off-0x4C:], v) }
	slot := [3]float32{477, 3, 387}
	if p, rail := worldPos(slot, a); rail || p != slot {
		t.Fatal("matrice vide prise")
	}
	put(0x9C, 478)
	put(0xAC, 3)
	put(0xBC, 386)
	if p, rail := worldPos(slot, a); rail || p != slot {
		t.Fatal("hors rail, l'emplacement doit rester la référence")
	}
	put(0x9C, 1696.9)
	put(0xAC, 12)
	put(0xBC, 2307.5)
	if p, rail := worldPos([3]float32{0, 0, 18}, a); !rail || p != [3]float32{1696.9, 12, 2307.5} {
		t.Fatalf("rail : %v %v", p, rail)
	}
}

// Rues d'Illumis : fiches de rail reconnues au même identifiant en +0x68 et +0xEC, reculées d'une case.
func TestRail(t *testing.T) {
	b := make([]byte, 0x120-RailStart)
	put32 := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off-RailStart:], v) }
	putf := func(off int, v float32) { putF(b[off-RailStart:], v) }
	putf(0xEC, 477) // hors rail : positions ordinaires
	putf(0x68, 12)
	if RailOf(b) != nil {
		t.Fatal("position ordinaire prise pour un rail")
	}
	put32(0xEC, 0x0001E048) // la 1re fiche peut porter un autre identifiant
	putf(0x70, 12)
	putf(0x9C, 12)
	putf(0xC8, 12)
	putf(0xF4, 216)
	r := RailOf(b)
	if len(r) != RailEnd-RailStart {
		t.Fatalf("rail non reconnu : %d", len(r))
	}
	s := RailShift(r, -2)
	if f32(s[0x70-RailStart:]) != 10 || f32(s[0x9C-RailStart:]) != 10 || f32(s[0xC8-RailStart:]) != 10 || f32(s[0xF4-RailStart:]) != 180 {
		t.Fatal("décalage le long du rail")
	}
	if f32(r[0x70-RailStart:]) != 12 {
		t.Fatal("l'original a changé")
	}
	// Zone 67 : grand identifiant, repris par les quatre fiches.
	for _, off := range []int{0x68, 0x94, 0xC0, 0xEC} {
		put32(off, 0x0203E3CD)
	}
	if RailOf(b) == nil {
		t.Fatal("rail de la zone 67 non reconnu")
	}
	put32(0x68, 0x42BA0000) // une case (93,0) : position ordinaire
	if RailOf(b) != nil {
		t.Fatal("grand identifiant sans les quatre fiches égales pris pour un rail")
	}
	if RailShift(nil, -1) != nil || RailOf(b[:10]) != nil {
		t.Fatal("fiches absentes ou tronquées : rien attendu")
	}
}
