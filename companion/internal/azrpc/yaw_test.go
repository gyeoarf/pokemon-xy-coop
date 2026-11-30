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
