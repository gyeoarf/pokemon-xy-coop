package azrpc

import (
	"errors"
	"testing"
)

// Pas de création pendant un chargement de carte, un menu ou une scène : le faux jeu fige comme le vrai
// (Illumis, 01/12) si une création lui arrive à ce moment-là.
func TestSpawnWaitsForCalm(t *testing.T) {
	f := &Fake{Zone: 67, PlayerModel: 1, NPCModel: 2}
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.SelectGame(); err != nil {
		t.Fatal(err)
	}
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	sl, err := c.Slots()
	if err != nil {
		t.Fatal(err)
	}
	var player Slot
	for _, s := range sl {
		if s.EventID == 0xFF {
			player = s
		}
	}
	f.SetBusy(true)
	if _, err := c.SpawnGhost(player, 67, 1); !errors.Is(err, ErrNotCalm) {
		t.Fatalf("création acceptée pendant un chargement : %v", err)
	}
	if f.Frozen() {
		t.Fatal("jeu figé")
	}
	// Personnage du joueur disparu (carte en train de changer) : refus aussi.
	f.SetBusy(false)
	gone := player
	gone.Actor++
	if _, err := c.SpawnGhost(gone, 67, 1); !errors.Is(err, ErrNotCalm) {
		t.Fatalf("création acceptée avec un joueur disparu : %v", err)
	}
	if _, err := c.SpawnGhost(player, 67, 1); err != nil || f.Frozen() {
		t.Fatalf("création refusée une fois le jeu libre : %v (figé : %v)", err, f.Frozen())
	}
}
