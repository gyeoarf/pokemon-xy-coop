package azrpc

import (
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
