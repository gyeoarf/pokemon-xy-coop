package azrpc

import (
	"testing"
	"time"
)

// Azahar oublie le processus choisi à chaque lancement du jeu : le client le choisit de nouveau tout
// seul (journaux des amis du 02/12, pleins de « No target process selected »).
func TestReselectsGameAfterRelaunch(t *testing.T) {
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
	// Coop lancé avant le jeu : aucune sélection faite, la première lecture la fait.
	if _, err := c.Read(saveSit, 4); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	sel, un := f.Selected, f.Unselected
	f.mu.Unlock()
	if sel != fakePID || un != 0 {
		t.Fatalf("première lecture : processus %d, %d lecture(s) sans processus", sel, un)
	}
	// Jeu relancé : Azahar a oublié le choix ; refait au plus tard 3 s après.
	f.mu.Lock()
	f.Selected = 0
	f.mu.Unlock()
	c.selAt = time.Now().Add(-4 * time.Second)
	if _, err := c.Read(saveSit, 4); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	sel, un = f.Selected, f.Unselected
	f.mu.Unlock()
	if sel != fakePID || un != 0 {
		t.Fatalf("après relance : processus %d, %d lecture(s) sans processus", sel, un)
	}
}
