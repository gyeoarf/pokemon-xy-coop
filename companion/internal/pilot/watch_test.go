package pilot

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

type fakeGate struct {
	g    azrpc.GateState
	err  error
	gfps float64
}

func (f *fakeGate) Gate() (azrpc.GateState, error) { return f.g, f.err }
func (f *fakeGate) PerfStats() (float64, float64, float64, error) {
	return 60, f.gfps, 1, nil
}

func TestFreezeWatch(t *testing.T) {
	var w freezeWatch
	f := &fakeGate{g: azrpc.GateState{Installed: true, Frames: 1}}
	var reports []string
	rep := func(s string) { reports = append(reports, s) }
	now := time.Unix(1000, 0)
	step := func(d time.Duration) { now = now.Add(d); w.step(f, now, rep) }
	// Le jeu tourne : rien.
	for i := 0; i < 20; i++ {
		f.g.Frames++
		step(500 * time.Millisecond)
	}
	if len(reports) != 0 {
		t.Fatalf("rapport sans gel : %v", reports)
	}
	// Compteur arrêté mais le jeu affiche des images (combat ?) : rien.
	f.gfps = 30
	for i := 0; i < 20; i++ {
		step(500 * time.Millisecond)
	}
	if len(reports) != 0 {
		t.Fatalf("rapport alors que le jeu affiche des images : %v", reports)
	}
	// Plus aucune image, le jeu est dans un appel de coop : un seul rapport, qui le dit.
	f.gfps = 0
	f.g.Flag, f.g.Fn = 2, 0x003D41D8
	for i := 0; i < 20; i++ {
		step(500 * time.Millisecond)
	}
	if len(reports) != 1 || !strings.Contains(reports[0], "créer-perso") {
		t.Fatalf("rapports : %v", reports)
	}
	// Le jeu repart puis se fige de nouveau : un second rapport.
	f.g.Flag = 0
	f.g.Frames++
	step(500 * time.Millisecond)
	for i := 0; i < 12; i++ {
		step(500 * time.Millisecond)
	}
	if len(reports) != 2 || !strings.Contains(reports[1], "ne bouge plus") {
		t.Fatalf("rapports : %v", reports)
	}
	// Azahar ne répond plus : un rapport, une seule fois.
	f.err = errors.New("pas de réponse")
	for i := 0; i < 20; i++ {
		step(500 * time.Millisecond)
	}
	if len(reports) != 3 || !strings.Contains(reports[2], "Azahar ne répond plus") {
		t.Fatalf("rapports : %v", reports)
	}
	// Jeu relancé (porte pas encore posée) : rien.
	f.err = nil
	f.g = azrpc.GateState{}
	f.gfps = 30 // le jeu relancé affiche des images
	for i := 0; i < 20; i++ {
		step(500 * time.Millisecond)
	}
	if len(reports) != 3 {
		t.Fatalf("rapport pendant la relance : %v", reports)
	}
	// Porte absente et aucune image (relance du jeu, écran titre) : pas de rapport.
	f.g = azrpc.GateState{Installed: true, Frames: 9}
	step(500 * time.Millisecond)
	f.g = azrpc.GateState{}
	f.gfps = 0
	for i := 0; i < 20; i++ {
		step(500 * time.Millisecond)
	}
	if len(reports) != 3 {
		t.Fatalf("rapport pendant une relance : %v", reports)
	}
}

func TestClosedAzahar(t *testing.T) {
	for _, c := range []struct {
		before, now int
		want        bool
	}{{1, 0, true}, {2, 1, true}, {2, 2, false}, {1, 1, false}, {-1, 1, false}, {-1, 0, true}, {2, -1, false}} {
		if got := closedAzahar(c.before, c.now); got != c.want {
			t.Errorf("closedAzahar(%d, %d) = %v", c.before, c.now, got)
		}
	}
}
