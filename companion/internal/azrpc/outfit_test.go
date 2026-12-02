package azrpc

import (
	"testing"
)

// Ami garçon chez une joueuse : tenue demandée telle quelle (octet 3 à 1 comme chez l'ami), attendue,
// puis personnage créé avec le modèle du héros. Le faux jeu fige si l'une des étapes manque, comme le vrai.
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

	// Champs enregistrés du joueur, à retrouver dans le fantôme (déguisement pour la sauvegarde).
	mine := make([]byte, 0x40)
	for i := range mine {
		mine[i] = byte(0xA0 + i)
	}
	c.Write(player.Addr+0x87C, mine[:0x18])
	c.Write(player.Addr+0x998, mine[:8])
	c.Write(player.Addr+0x9A4, mine)
	g, err := c.SpawnGhostOutfit(player, 12, 2, look)
	if err != nil {
		t.Fatal(err)
	}
	if f.Frozen() || f.CreatedModel() != 2 || g.EventID != GhostIDLook {
		t.Fatalf("figé %v, modèle %d, identifiant %#x", f.Frozen(), f.CreatedModel(), g.EventID)
	}
	if g.Model != 1 {
		t.Fatalf("modèle du fantôme annoncé : %d", g.Model)
	}
	// Données de la zone empruntées (entrée de création et apparence) : remises à l'identique.
	if z, _ := c.Read(scratchOld, uint32(len(zoneScript))); string(z) != string(zoneScript) {
		t.Fatal("données de la zone non remises après la tenue et la création")
	}
	for _, fl := range savedFields {
		a, _ := c.Read(player.Addr+fl[0], fl[1])
		b, _ := c.Read(g.Addr+fl[0], fl[1])
		if string(a) != string(b) {
			t.Fatalf("champ %#x du fantôme non déguisé", fl[0])
		}
	}
	if err := c.DestroyGhost(g); err != nil {
		t.Fatal(err)
	}
	if h, _ := c.Read(g.Addr+4, 1); h[0]&1 != 0 || f.destroyed != 1 {
		t.Fatal("fantôme non retiré")
	}
	asked, _ := f.Outfits()
	if len(asked) != 1 || asked[0][3] != 1 || asked[0][1] != 1 {
		t.Fatalf("tenue demandée : %x", asked)
	}
	if err := c.ReleaseOutfit(2, look); err != nil {
		t.Fatal(err)
	}
	if _, freed := f.Outfits(); len(freed) != 1 || freed[0][3] != 1 {
		t.Fatalf("tenue libérée : %x", freed)
	}
	if z, _ := c.Read(scratchOld, uint32(len(zoneScript))); string(z) != string(zoneScript) {
		t.Fatal("données de la zone non remises à la fin")
	}
}

// Place empruntée par la création : la lointaine si elle est vide sur la carte, sinon l'ancienne ; dans
// les deux cas tout est rendu à l'identique (le faux jeu gèle au retour d'un menu sinon).
func TestScratchPlaces(t *testing.T) {
	for _, full := range []bool{false, true} {
		f := &Fake{Zone: 12, ZoneFull: full}
		addr, err := StartFake("127.0.0.1:0", f)
		if err != nil {
			t.Fatal(err)
		}
		c, err := Dial(addr)
		if err != nil {
			t.Fatal(err)
		}
		c.SelectGame()
		if err := c.InstallGate(); err != nil {
			t.Fatal(err)
		}
		if got, want := c.scratchBase(), map[bool]uint32{false: scratchFar, true: scratchOld}[full]; got != want {
			t.Fatalf("zone pleine %v : place %08X, attendu %08X", full, got, want)
		}
		sl, _ := c.Slots()
		var player Slot
		for _, s := range sl {
			if s.EventID == 0xFF {
				player = s
			}
		}
		if _, err := c.SpawnGhost(player, 12, player.Model); err != nil {
			t.Fatalf("zone pleine %v : %v", full, err)
		}
		f.SetBusy(true)
		f.SetBusy(false)
		if f.Frozen() {
			t.Fatalf("zone pleine %v : données de la zone abîmées", full)
		}
		c.Close()
		f.Close()
	}
}
