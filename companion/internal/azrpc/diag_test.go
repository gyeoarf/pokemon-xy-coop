package azrpc

import (
	"strings"
	"testing"
)

// Rapport de gel : l'état du jeu se lit même en partie (statistiques absentes du faux Azahar).
func TestSnapshotAfterCall(t *testing.T) {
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
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	g, err := c.Gate()
	if err != nil || !g.Installed {
		t.Fatalf("porte : %+v %v", g, err)
	}
	s := c.Snapshot()
	for _, want := range []string{"porte d'appel : drapeau 0", "zone 67", "personnages sur la carte", "(joueur)"} {
		if !strings.Contains(s, want) {
			t.Errorf("état sans %q :\n%s", want, s)
		}
	}
}
