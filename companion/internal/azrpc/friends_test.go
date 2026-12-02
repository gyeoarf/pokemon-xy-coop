package azrpc

import (
	"sync"
	"testing"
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
