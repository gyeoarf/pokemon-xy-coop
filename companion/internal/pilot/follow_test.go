package pilot

import (
	"math"
	"strings"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

func TestTrail(t *testing.T) {
	var tr trail
	tr.push([3]float32{100, 0, 100}, 0) // regarde vers le bas (+z) : suiveur au-dessus
	p, yaw, ok := tr.behind()
	if !ok || p[0] != 100 || math.Abs(float64(p[2]-82)) > 0.01 || math.Abs(float64(yaw)) > 0.01 {
		t.Fatalf("départ : %v %v", p, yaw)
	}
	// Marche de 3 cases vers la droite (+x) : le suiveur est une case derrière, tourné vers la droite.
	for x := float32(100); x <= 154; x += 2 {
		tr.push([3]float32{x, 0, 100}, math.Pi/2)
	}
	p, yaw, _ = tr.behind()
	if math.Abs(float64(p[0]-136)) > 0.01 || p[2] != 100 || math.Abs(float64(yaw)-math.Pi/2) > 0.01 {
		t.Fatalf("à droite : %v %v", p, yaw)
	}
	// Virage vers le bas : le suiveur reprend le chemin (il passe par le coin).
	for z := float32(100); z <= 110; z += 2 {
		tr.push([3]float32{154, 0, z}, 0)
	}
	p, _, _ = tr.behind()
	if math.Abs(float64(p[0]-146)) > 0.01 || p[2] != 100 {
		t.Fatalf("virage : %v", p)
	}
	// Porte ou changement de carte : repart une case derrière.
	tr.push([3]float32{500, 0, 500}, math.Pi)
	p, _, _ = tr.behind()
	if p[0] != 500 || math.Abs(float64(p[2]-518)) > 0.01 {
		t.Fatalf("saut : %v", p)
	}
	if len(tr.pts) > 10 {
		t.Fatal("chemin trop long gardé")
	}
}

func TestFollowerModel(t *testing.T) {
	team := []azrpc.Mon{{Species: 448, Egg: true, HP: 10}, {Species: 653, HP: 0}, {Species: 448, HP: 30}, {Species: 143, HP: 50}}
	if followerModel(team, nil) != 0x1009 {
		t.Fatal("premier valide : Lucario")
	}
	if followerModel([]azrpc.Mon{{Species: 653, HP: 20}, {Species: 448, HP: 30}}, nil) != 0 {
		t.Fatal("premier valide sans modèle de carte : personne ne suit")
	}
}

func TestFollowerConverted(t *testing.T) {
	conv := map[uint32]uint16{FormKey(653, 0): 0x1800, FormKey(666, 3): 0x1801, FormKey(666, 0): 0x1802, FormKey(448, 0): 0x1803}
	cases := []struct {
		m    azrpc.Mon
		want uint16
	}{
		{azrpc.Mon{Species: 653, HP: 1}, 0x1800},
		{azrpc.Mon{Species: 666, Form: 3, HP: 1}, 0x1801},
		{azrpc.Mon{Species: 666, Form: 9, HP: 1}, 0x1802}, // forme non convertie : forme normale
		{azrpc.Mon{Species: 448, HP: 1}, 0x1009},          // le modèle de carte du jeu passe d'abord
		{azrpc.Mon{Species: 25, HP: 1}, 0},
	}
	for _, c := range cases {
		if got := followerModel([]azrpc.Mon{c.m}, conv); got != c.want {
			t.Errorf("espèce %d forme %d : %04X, attendu %04X", c.m.Species, c.m.Form, got, c.want)
		}
	}
}

func TestFollowerWhy(t *testing.T) {
	models := map[uint16][]byte{0x1009: {1}}
	team := []azrpc.Mon{{Species: 448, HP: 0}, {Species: 25, HP: 10}}
	if w := followerWhy(team, followerModel(team, nil), models); !strings.Contains(w, "espèce 25") || !strings.Contains(w, "sans modèle") {
		t.Fatalf("%q", w)
	}
	team[0].HP = 5
	if w := followerWhy(team, followerModel(team, nil), models); w != "espèce 448 (modèle 1009)" {
		t.Fatalf("%q", w)
	}
}

func TestConvertedFits(t *testing.T) {
	cost := map[uint16]int{0x1800: 800 << 10, 0x1801: 900 << 10, 0x1802: 1 << 20, 0x1803: 0}
	const budget = 2 << 20
	if ok, _ := convertedFits([]uint16{1, 2, 0x1009}, cost, 0x1009, budget); !ok {
		t.Error("modèle du jeu refusé")
	}
	if ok, _ := convertedFits([]uint16{0x1800, 0x1801}, cost, 0x1800, budget); !ok {
		t.Error("modèle déjà chargé refusé")
	}
	if ok, _ := convertedFits([]uint16{0x1800}, cost, 0x1801, budget); !ok {
		t.Error("1,7 Mo refusé")
	}
	if ok, used := convertedFits([]uint16{0x1800, 0x1801, 0x100B}, cost, 0x1802, budget); ok || used != 1700<<10 {
		t.Errorf("2,7 Mo accepté (%d)", used)
	}
	if ok, _ := convertedFits(nil, cost, 0x1803, budget); !ok {
		t.Error("taille inconnue seule refusée")
	}
	if ok, _ := convertedFits([]uint16{0x1800}, cost, 0x1803, budget); ok {
		t.Error("taille inconnue comptée trop petite")
	}
}
