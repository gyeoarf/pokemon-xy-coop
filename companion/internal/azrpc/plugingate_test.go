package azrpc

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func pluginGateFake(t *testing.T, f *Fake, wanted bool) *Client {
	old := PluginGateWanted
	PluginGateWanted = wanted
	plugScratch.Store(0)
	t.Cleanup(func() { PluginGateWanted = old; plugScratch.Store(0) })
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	time.Sleep(60 * time.Millisecond) // quelques tours de boucle : le plugin s'est annoncé
	return c
}

func siteWord(t *testing.T, c *Client) uint32 {
	w, err := c.Read(gateSite, 4)
	if err != nil {
		t.Fatal(err)
	}
	return u32(w)
}

// Porte du plugin : celle du compagnon n'est pas posée, la création passe par la place du plugin
// (aucun octet de la zone touché, même quand la place lointaine est occupée sur la carte).
func TestPluginGateSpawn(t *testing.T) {
	f := &Fake{Zone: 67, PlayerModel: 1, NPCModel: 2, PluginGate: true, ZoneFull: true}
	c := pluginGateFake(t, f, true)
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	if s := siteWord(t, c); s != gateOrigBL {
		t.Fatalf("porte du compagnon posée (%08X) alors que le plugin est prêt", s)
	}
	if g, err := c.Gate(); err != nil || !g.Installed || !g.Plugin {
		t.Fatalf("porte : %+v %v", g, err)
	}
	if plugScratch.Load() != fakePlugScratch {
		t.Fatalf("place du plugin non prise : %08X", plugScratch.Load())
	}
	player := fakePlayer(t, c)
	if _, err := c.SpawnGhost(player, 67, 1); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	calls := f.PluginCalls
	zone := f.read(scratchFar, scratchSize)
	f.mu.Unlock()
	if calls == 0 {
		t.Fatal("aucun appel exécuté par le plugin")
	}
	if !bytes.Equal(zone, zoneScript) {
		t.Fatal("données de la zone touchées")
	}
	if b, _ := c.Read(fakePlugScratch, scratchSize); !bytes.Equal(b, make([]byte, scratchSize)) {
		t.Fatalf("place du plugin pas remise à zéro : %x", b)
	}
	// Carte chargée il y a moins de 2 s : le plugin refuse ce qui crée, pas le reste.
	f.SetLoadRecent(true)
	if _, err := c.CallCalm(fnSetAnim, 0, 2); !errors.Is(err, ErrNotCalm) {
		t.Fatalf("création juste après un chargement : %v", err)
	}
	if _, err := c.Call(fnSetAnim, 0, 2); err != nil {
		t.Fatal(err)
	}
	f.SetLoadRecent(false)
	if _, err := c.CallCalm(fnSetAnim, 0, 2); err != nil {
		t.Fatal(err)
	}
	// Retour de menu : le jeu relit la zone, intacte.
	f.SetBusy(true)
	f.SetBusy(false)
	if f.Frozen() {
		t.Fatal("jeu figé au retour du menu")
	}
}

// Kit mis à jour pendant la partie : la porte du compagnon déjà posée est retirée quand le plugin
// s'annonce ; sans le réglage, ou sans plugin prêt, rien ne change.
func TestPluginGateTakesOver(t *testing.T) {
	f := &Fake{Zone: 67, PlayerModel: 1, NPCModel: 2, PluginGate: true}
	c := pluginGateFake(t, f, false)
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	if s := siteWord(t, c); s != gateNewBL {
		t.Fatalf("sans le réglage, porte du compagnon attendue : %08X", s)
	}
	PluginGateWanted = true
	time.Sleep(60 * time.Millisecond) // la pose de la porte a vidé la boîte : le plugin s'y réannonce
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	if s := siteWord(t, c); s != gateOrigBL {
		t.Fatalf("porte du compagnon pas retirée : %08X", s)
	}
	if _, err := c.Call(fnSetAnim, 0, 2); err != nil {
		t.Fatal(err)
	}
}

func TestPluginGateAbsent(t *testing.T) {
	f := &Fake{Zone: 67, PlayerModel: 1, NPCModel: 2}
	c := pluginGateFake(t, f, true)
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	if s := siteWord(t, c); s != gateNewBL || plugScratch.Load() != 0 {
		t.Fatalf("plugin absent : site %08X, place %08X", s, plugScratch.Load())
	}
	if g, _ := c.Gate(); !g.Installed || g.Plugin {
		t.Fatalf("porte : %+v", g)
	}
}

func fakePlayer(t *testing.T, c *Client) Slot {
	sl, err := c.Slots()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sl {
		if s.EventID == 0xFF {
			return s
		}
	}
	t.Fatal("joueur introuvable")
	return Slot{}
}
