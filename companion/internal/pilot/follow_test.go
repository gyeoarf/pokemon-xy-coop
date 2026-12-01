package pilot

import (
	"encoding/binary"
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

// fakeRAM : table de la carte et modèles chargés, comme dans le jeu.
type fakeRAM struct {
	table    []uint16
	resident map[uint16]bool
	unloaded []uint16
}

func (f *fakeRAM) LoadedModels() ([]uint16, error) { return append([]uint16{}, f.table...), nil }
func (f *fakeRAM) ResidentModels() (map[uint16]bool, error) {
	out := map[uint16]bool{}
	for m := range f.resident {
		out[m] = true
	}
	return out, nil
}
func (f *fakeRAM) UnloadModel(m uint16) error {
	if f.resident[m] {
		delete(f.resident, m)
		f.unloaded = append(f.unloaded, m)
	}
	return nil
}

func TestPrepareConverted(t *testing.T) {
	cost := map[uint16]int{0x1800: 800 << 10, 0x1801: 900 << 10, 0x1802: 700 << 10, 0x1803: 3 << 20}
	g := &fakeRAM{table: []uint16{1, 0x1009, 0x1800}, resident: map[uint16]bool{1: true, 0x1009: true, 0x1800: true}}
	nolog := func(string, ...any) {}
	// 0x1801 voulu : 0x1800 est libéré, sa place (2) est réutilisée.
	at, ok, _, err := prepareConverted(g, cost, 0x1801, 2<<20, true, nolog)
	if err != nil || !ok || at != 2 || len(g.unloaded) != 1 || g.unloaded[0] != 0x1800 {
		t.Fatalf("at=%d ok=%v unloaded=%v err=%v", at, ok, g.unloaded, err)
	}
	g.table[2], g.resident[0x1801] = 0x1801, true // LoadModelAt
	// Le même encore : déjà chargé, rien à libérer.
	if at, ok, _, _ := prepareConverted(g, cost, 0x1801, 2<<20, true, nolog); at != -1 || !ok || len(g.unloaded) != 1 {
		t.Fatalf("déjà chargé : at=%d ok=%v", at, ok)
	}
	// Retour à un modèle du jeu : 0x1801 libéré, son entrée reste écrite.
	releaseConverted(g, cost, 0x1009, nolog)
	if g.resident[0x1801] || len(g.unloaded) != 2 {
		t.Fatal("0x1801 pas libéré")
	}
	// Un déjà libéré n'est pas « libéré » de nouveau.
	releaseConverted(g, cost, 0x1009, nolog)
	if len(g.unloaded) != 2 {
		t.Fatal("libéré deux fois")
	}
	// 0x1801 de nouveau : son entrée périmée est rechargée sur place (pas prise pour chargée).
	g.table = append(g.table, 0x1802) // une autre entrée périmée après
	if at, ok, used, _ := prepareConverted(g, cost, 0x1801, 2<<20, true, nolog); at != 2 || !ok || used != 0 {
		t.Fatalf("entrée périmée : at=%d ok=%v used=%d", at, ok, used)
	}
	// Un nouveau modèle : première entrée périmée.
	if at, _, _, _ := prepareConverted(g, cost, 0x1800, 2<<20, true, nolog); at != 2 {
		t.Fatalf("nouveau modèle : at=%d", at)
	}
	// Trop gros : refusé, rien chargé.
	if _, ok, _, _ := prepareConverted(g, cost, 0x1803, 2<<20, true, nolog); ok {
		t.Fatal("modèle trop gros accepté")
	}
	// Sans libération : rien n'est déchargé, la mémoire compte tout ce qui est chargé.
	g3 := &fakeRAM{table: []uint16{1, 0x1800, 0x1801}, resident: map[uint16]bool{1: true, 0x1800: true, 0x1801: true}}
	if at, ok, used, _ := prepareConverted(g3, cost, 0x1802, 2<<20, false, nolog); ok || at != -1 || used != 1700<<10 || len(g3.unloaded) != 0 {
		t.Fatalf("sans libération : at=%d ok=%v used=%d unloaded=%v", at, ok, used, g3.unloaded)
	}
	if _, ok, _, _ := prepareConverted(g3, cost, 0x1800, 2<<20, false, nolog); !ok {
		t.Fatal("modèle déjà chargé refusé sans libération")
	}
	// Table sans entrée convertie : ajout.
	g2 := &fakeRAM{table: []uint16{1}, resident: map[uint16]bool{1: true}}
	if at, ok, _, _ := prepareConverted(g2, cost, 0x1802, 2<<20, true, nolog); at != -1 || !ok {
		t.Fatalf("ajout : at=%d ok=%v", at, ok)
	}
}

// Réglage des modes sans recompiler (COOP_SUIVEUR_CACHE, COOP_SUIVEUR_COURSE) : valeurs invalides ignorées.
func TestParseAnims(t *testing.T) {
	m := parseAnims(" 12, 40,x,,300,7")
	if len(m) != 3 || !m[12] || !m[40] || !m[7] {
		t.Fatalf("%v", m)
	}
	if len(parseAnims("")) != 0 {
		t.Fatal("liste vide")
	}
}

// Sur les rails, le suiveur reçoit les fiches d'un point passé du héros, une case (18) derrière.
func TestRailModes(t *testing.T) {
	f := func(b []byte, off int) float32 {
		return math.Float32frombits(binary.LittleEndian.Uint32(b[off-azrpc.RailStart:]))
	}
	set := func(b []byte, off int, v float32) {
		binary.LittleEndian.PutUint32(b[off-azrpc.RailStart:], math.Float32bits(v))
	}
	now := make([]byte, azrpc.RailEnd-azrpc.RailStart)
	binary.LittleEndian.PutUint32(now[0xEC-azrpc.RailStart:], 0x1E048)
	set(now, 0x70, 12)
	set(now, 0xF4, 216)
	set(now, 0x74, 3)
	set(now, 0xF8, 54)
	var tr railTrail
	tr.push([3]float32{0, 0, 0}, now)
	back := tr.place(now, "")
	if f(back, 0x70) != 11 || f(back, 0xF4) != 198 || f(back, 0x74) != 3 {
		t.Fatalf("derrière : %v %v", f(back, 0x70), f(back, 0xF4))
	}
	side := tr.place(now, "cote")
	if f(side, 0x70) != 12 || f(side, 0x74) != 4 || f(side, 0xA0) != 1 || f(side, 0xF8) != 72 {
		t.Fatalf("à côté : %v %v %v", f(side, 0x70), f(side, 0x74), f(side, 0xF8))
	}
	if o := tr.place(now, "cote-autre"); f(o, 0x74) != 2 || f(o, 0xF8) != 36 {
		t.Fatal("de l'autre côté")
	}
	ahead := tr.place(now, "devant")
	if f(ahead, 0x70) != 13 || f(ahead, 0xF4) != 234 || f(ahead, 0x74) != 3 {
		t.Fatalf("devant : %v %v", f(ahead, 0x70), f(ahead, 0xF4))
	}
	// Point d'un autre rail derrière : pas de symétrique, il reste derrière.
	other := append([]byte{}, now...)
	binary.LittleEndian.PutUint32(other[0xEC-azrpc.RailStart:], 0x1E049)
	tr = railTrail{}
	for i := 0; i <= 6; i++ {
		d := now
		if i < 5 {
			d = other
		}
		tr.push([3]float32{float32(10 * i), 0, 0}, d)
	}
	if got := tr.place(now, "devant"); binary.LittleEndian.Uint32(got[0xEC-azrpc.RailStart:]) != 0x1E049 {
		t.Fatal("autre rail : le point derrière attendu")
	}
}

func TestRailTrail(t *testing.T) {
	var tr railTrail
	now := make([]byte, azrpc.RailEnd-azrpc.RailStart)
	for i := 0; i <= 6; i++ {
		tr.push([3]float32{float32(10 * i), 0, 0}, []byte{byte(i)})
	}
	if got := tr.behind(now); len(got) != 1 || got[0] != 4 {
		t.Fatalf("point derrière : %v", got)
	}
	tr = railTrail{}
	tr.push([3]float32{0, 0, 0}, []byte{9})
	if got := tr.behind(now); len(got) != len(now) {
		t.Fatal("sans chemin : fiches actuelles reculées d'une case attendues")
	}
}

func TestTrailPlaceModes(t *testing.T) {
	var tr trail
	for i := 0; i <= 4; i++ {
		tr.push([3]float32{0, 0, float32(10 * i)}, 0) // marche vers +z
	}
	near := func(p [3]float32, x, z float32) bool {
		return math.Abs(float64(p[0]-x)) < 0.01 && math.Abs(float64(p[2]-z)) < 0.01
	}
	b, _, _ := tr.place("")
	if !near(b, 0, 40-followDist) {
		t.Fatalf("derrière : %v", b)
	}
	if p, _, _ := tr.place("cote"); !near(p, -followDist, 40) {
		t.Fatalf("à côté : %v", p)
	}
	if p, _, _ := tr.place("cote-autre"); !near(p, followDist, 40) {
		t.Fatalf("autre côté : %v", p)
	}
	if p, _, _ := tr.place("devant"); !near(p, 0, 40+followDist) {
		t.Fatalf("devant : %v", p)
	}
}

func TestDefaultAnims(t *testing.T) {
	for _, v := range []uint16{6, 8, 9, 11, 140} {
		if !hideAnims[v] || runAnims[v] {
			t.Fatalf("vélo %d : caché attendu", v)
		}
	}
	for _, v := range []uint16{12, 17, 24} {
		if !runAnims[v] || hideAnims[v] {
			t.Fatalf("rollers %d : course attendue", v)
		}
	}
	if m := withAnims(map[uint16]bool{8: true}, "40, 41"); !m[8] || !m[40] || !m[41] {
		t.Fatalf("ajout : %v", m)
	}
}
