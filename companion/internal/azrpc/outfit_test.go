package azrpc

import (
	"testing"
)

// Ami garçon chez une joueuse : tenue demandée en mode léger (octet 3 à 0), attendue, puis personnage
// créé avec le modèle du héros. Le faux jeu fige si l'une des étapes manque, comme le vrai.
func TestSpawnGhostOutfit(t *testing.T) {
	f := &Fake{Zone: 12, PlayerModel: 1, NPCModel: 0x30}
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
	look := make([]byte, LookSize)
	copy(look, []byte{0, 1, 0xFF, 1, 0xFF, 0xFF, 0xFF, 0xFF}) // en-tête d'un héros tel que lu chez le joueur
	for i := lookHead; i < LookSize; i += 2 {
		look[i] = byte(i)
	}

	// Refus sans rien demander au jeu : apparence courte (kit 0.9.x), sexe incohérent, même sexe.
	if _, err := c.SpawnGhostOutfit(player, 12, 2, look[:LookSizeOld]); err == nil {
		t.Fatal("apparence courte acceptée")
	}
	if _, err := c.SpawnGhostOutfit(player, 12, 1, look); err == nil {
		t.Fatal("garçon créé avec le modèle de l'héroïne")
	}
	if asked, _ := f.Outfits(); len(asked) != 0 {
		t.Fatalf("%d tenue(s) demandée(s) pour rien", len(asked))
	}

	g, err := c.SpawnGhostOutfit(player, 12, 2, look)
	if err != nil {
		t.Fatal(err)
	}
	if f.Frozen() || f.CreatedModel() != 2 || g.EventID != GhostIDLook {
		t.Fatalf("figé %v, modèle %d, identifiant %#x", f.Frozen(), f.CreatedModel(), g.EventID)
	}
	asked, _ := f.Outfits()
	if len(asked) != 1 || asked[0][3] != 0 || asked[0][1] != 1 {
		t.Fatalf("tenue demandée : %x", asked)
	}
	if look[3] != 1 {
		t.Fatal("apparence de l'appelant modifiée")
	}
	if err := c.ReleaseOutfit(2, look); err != nil {
		t.Fatal(err)
	}
	if _, freed := f.Outfits(); len(freed) != 1 || freed[0][3] != 0 {
		t.Fatalf("tenue libérée : %x", freed)
	}
}
