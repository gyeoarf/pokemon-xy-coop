package azrpc

import (
	"encoding/binary"
	"testing"
)

// Table des modèles de la carte pleine (32 entrées, des villes en ont déjà 28 ou 29) : suiveur, héros de
// l'autre sexe et modèle converti refusés proprement, sans rien écrire ni appeler le jeu.
func TestModelTableFull(t *testing.T) {
	f := &Fake{Zone: 53, PlayerModel: 1, NPCModel: 2}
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
	cnt := make([]byte, 4)
	binary.LittleEndian.PutUint32(cnt, 32)
	if err := c.Write(modelCount, cnt); err != nil {
		t.Fatal(err)
	}
	entry := make([]byte, 0x18)
	binary.LittleEndian.PutUint16(entry, 0x197F)
	if added, err := c.EnsureModel(0x197F, entry); err == nil || added {
		t.Fatal("modèle ajouté à une table pleine")
	}
	if ok, err := c.EnsureHeroModel(2); ok || err != nil {
		t.Fatalf("héros ajouté à une table pleine : %v %v", ok, err)
	}
	if err := c.LoadModelAt(32, entry); err == nil {
		t.Fatal("33e place acceptée")
	}
	if nb, _ := c.Read(modelCount, 4); binary.LittleEndian.Uint32(nb) != 32 || f.Frozen() {
		t.Fatalf("compteur %d, figé %v", binary.LittleEndian.Uint32(nb), f.Frozen())
	}
}
