package azrpc

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestFriendIDs(t *testing.T) {
	seen := map[uint16]bool{}
	for k := 0; k < MaxFriends; k++ {
		ids := FriendIDs(k)
		for _, id := range []uint16{ids.Ghost, ids.GhostLook, ids.Follower} {
			if !Ours(id) || seen[id] || id == 0xFF {
				t.Fatalf("ami %d : identifiant %02X", k, id)
			}
			seen[id] = true
		}
	}
	if FriendIDs(0) != (IDs{GhostID, GhostIDLook, FollowerID}) {
		t.Fatal("ami 0 : les identifiants de toujours doivent rester")
	}
	for _, id := range []uint16{0xEF, 0xF3, 0xF7, 0xFB, 0xFC, 0xFF, 0} {
		if Ours(id) {
			t.Fatalf("%02X pris pour un personnage de coop", id)
		}
	}
	var c Client
	if c.IDs() != FriendIDs(0) {
		t.Fatal("client neuf : ami 0")
	}
}

// À 3 joueurs, deux pilotes (un par ami) créent en même temps sur la même carte : chacun obtient son
// personnage sous ses identifiants, la place empruntée n'est jamais prise par les deux à la fois et
// les données de la zone restent intactes.
func TestTwoFriendsSpawnTogether(t *testing.T) {
	f := &Fake{Zone: 12, Multi: true}
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var cs [2]*Client
	for k := range cs {
		if cs[k], err = Dial(addr); err != nil {
			t.Fatal(err)
		}
		defer cs[k].Close()
		cs[k].SelectGame()
		cs[k].SetFriend(k)
	}
	if err := cs[0].InstallGate(); err != nil {
		t.Fatal(err)
	}
	sl, _ := cs[0].Slots()
	var player Slot
	for _, s := range sl {
		if s.EventID == 0xFF {
			player = s
		}
	}
	var got [2]Slot
	var errs [2]error
	for round := 0; round < 3; round++ {
		var wg sync.WaitGroup
		for k := range cs {
			wg.Add(1)
			go func(k int) {
				defer wg.Done()
				got[k], errs[k] = cs[k].SpawnGhost(player, 12, player.Model)
			}(k)
		}
		wg.Wait()
		for k := range cs {
			if errs[k] != nil {
				t.Fatalf("tour %d, ami %d : %v", round, k, errs[k])
			}
			if got[k].EventID != FriendIDs(k).Ghost {
				t.Fatalf("ami %d : identifiant %02X", k, got[k].EventID)
			}
		}
		if got[0].Addr == got[1].Addr {
			t.Fatal("les deux amis sur le même emplacement")
		}
		// Chacun ne retire que les siens : les suiveurs en trop de l'ami 1 ne touchent pas l'ami 0.
		if n := cs[1].DropStrayFollowers(); n != 0 {
			t.Fatalf("%d suiveur(s) retiré(s) alors qu'il n'y en a pas", n)
		}
		for k := range cs {
			if err := cs[k].DestroyGhost(got[k]); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.SetBusy(true)
	f.SetBusy(false)
	if f.Frozen() {
		t.Fatal("données de la zone abîmées")
	}
}

// À 3 joueurs, deux amis de l'autre sexe : le jeu n'a qu'une place de tenue d'ami par carte. Le premier
// a la sienne, le second est refusé (repli sur la tenue locale) sans rien demander au jeu, sauf si son
// apparence est identique ; après un changement de carte (table vidée), la place est de nouveau libre.
func TestTwoFriendsOneOutfit(t *testing.T) {
	f := &Fake{Zone: 12, Multi: true, PlayerModel: 1, NPCModel: 0x30}
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var cs [2]*Client
	for k := range cs {
		if cs[k], err = Dial(addr); err != nil {
			t.Fatal(err)
		}
		defer cs[k].Close()
		cs[k].SelectGame()
		cs[k].SetFriend(k)
	}
	if err := cs[0].InstallGate(); err != nil {
		t.Fatal(err)
	}
	sl, _ := cs[0].Slots()
	var player Slot
	for _, s := range sl {
		if s.EventID == 0xFF {
			player = s
		}
	}
	mk := func(seed byte) []byte {
		look := make([]byte, LookSize)
		copy(look, []byte{0, 1, 0xFF, 1, 0xFF, 0xFF, 0xFF, 0xFF})
		look[2] = seed // en-tête différent d'un ami à l'autre (tenue, coiffure)
		for i := lookHead; i < LookSize; i += 2 {
			look[i] = byte(i) + seed
		}
		return look
	}
	a, b := mk(1), mk(2)
	g0, err := cs[0].SpawnGhostOutfit(player, 12, 2, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs[1].SpawnGhostOutfit(player, 12, 2, b); !errors.Is(err, ErrOutfitTaken) {
		t.Fatalf("seconde tenue sur la même carte : %v", err)
	}
	if asked, _ := f.Outfits(); len(asked) != 1 {
		t.Fatalf("%d tenues demandées au jeu (une seule place)", len(asked))
	}
	g1, err := cs[1].SpawnGhostOutfit(player, 12, 2, a) // même apparence : même tenue
	if err != nil {
		t.Fatal(err)
	}
	if asked, _ := f.Outfits(); len(asked) != 1 {
		t.Fatal("tenue identique demandée deux fois")
	}
	cs[0].DestroyGhost(g0)
	cs[1].DestroyGhost(g1)
	cs[0].Write(fakeResMgr+outfitTable, make([]byte, outfitEntries*outfitEntrySize)) // nouvelle carte
	g1, err = cs[1].SpawnGhostOutfit(player, 12, 2, b)
	if err != nil {
		t.Fatalf("place libre après changement de carte : %v", err)
	}
	if g1.EventID != FriendIDs(1).GhostLook || f.Frozen() {
		t.Fatalf("identifiant %02X, figé %v", g1.EventID, f.Frozen())
	}
}

// friendsGame : faux jeu à plusieurs amis, n clients (ami 0 à n-1) et le joueur.
func friendsGame(t *testing.T, n int) (*Fake, []*Client, Slot) {
	t.Helper()
	f := &Fake{Zone: 12, Multi: true, PlayerModel: 1, NPCModel: 0x30}
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	cs := make([]*Client, n)
	for k := range cs {
		if cs[k], err = Dial(addr); err != nil {
			t.Fatal(err)
		}
		c := cs[k]
		t.Cleanup(c.Close)
		c.SelectGame()
		c.SetFriend(k)
	}
	if err := cs[0].InstallGate(); err != nil {
		t.Fatal(err)
	}
	sl, _ := cs[0].Slots()
	var player Slot
	for _, s := range sl {
		if s.EventID == 0xFF {
			player = s
		}
	}
	return f, cs, player
}

// Un pilote qui attend son tour (un autre charge ou crée) revérifie que le joueur a toujours la main :
// s'il a ouvert un menu entre-temps, rien n'est créé (gel vu à quatre sur le Mac le 02/12).
func TestWaitingPilotRechecksCalm(t *testing.T) {
	f, cs, player := friendsGame(t, 2)
	unlock := cs[0].lockGame() // l'ami 0 charge un modèle…
	done := make(chan error, 1)
	go func() {
		_, err := cs[1].SpawnGhost(player, 12, player.Model)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("création pendant l'opération d'un autre pilote (%v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	f.SetBusy(true) // …et le joueur ouvre un menu pendant ce temps
	unlock()
	if err := <-done; !errors.Is(err, ErrNotCalm) {
		t.Fatalf("création après l'attente : %v (attendu ErrNotCalm)", err)
	}
	f.SetBusy(false)
	if f.Frozen() {
		t.Fatal("jeu figé")
	}
	if ok, _ := f.Created(); ok {
		t.Fatal("personnage créé malgré le menu")
	}
}

// Ménage des emplacements sans personnage affiché : chaque pilote ne prend que les siens, jamais un
// personnage qu'un autre pilote en marche vient de créer ; le pilote principal reprend ceux d'un ami
// en plus dont le pilote est arrêté.
func TestDropForeignOnlyOwn(t *testing.T) {
	f, cs, player := friendsGame(t, 3)
	g, err := cs[1].SpawnGhost(player, 12, f.NPCModel)
	if err != nil {
		t.Fatal(err)
	}
	cs[1].Write(g.Addr+0x97C, []byte{0, 0, 0, 0}) // pas encore affiché
	fl, _ := cs[1].Read(g.Addr+4, 4)
	fl[0] |= 1 // emplacement en service (le faux jeu ne le marque pas)
	cs[1].Write(g.Addr+4, fl)
	alive := func() bool { h, _ := cs[0].Read(g.Addr+4, 1); return h[0]&1 != 0 }
	if n := cs[0].DropForeignGhostSlots(player); n != 0 || !alive() {
		t.Fatal("le pilote principal a pris le personnage d'un pilote en marche")
	}
	if n := cs[2].DropForeignGhostSlots(player); n != 0 || !alive() {
		t.Fatal("un ami en plus a pris le personnage d'un autre")
	}
	cs[1].Close() // pilote de l'ami 1 arrêté
	if n := cs[0].DropForeignGhostSlots(player); n != 1 || alive() {
		t.Fatal("emplacement d'un ami parti laissé")
	}
}
