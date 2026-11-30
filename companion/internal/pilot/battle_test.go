package pilot

import (
	"bufio"
	"context"
	"io"
	"log"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

func TestBattleKindAndOutcome(t *testing.T) {
	if battleKind("?", 1) != "?" || battleKind("?", 5) != "horde" || battleKind("?", 2) != "dresseur" || battleKind("?", 3) != "dresseur" ||
		battleKind("sauvage", 1) != "sauvage" || battleKind("dresseur", 1) != "dresseur" || battleKind("sauvage", 5) != "horde" {
		t.Fatal("genre de combat")
	}
	a := []azrpc.BattleMon{{Species: 653, HPMax: 21, HP: 10, Level: 7}}
	ko := []azrpc.BattleMon{{Species: 13, HPMax: 14, HP: 0, Level: 3}}
	up := []azrpc.BattleMon{{Species: 13, HPMax: 14, HP: 5, Level: 3}}
	dead := []azrpc.BattleMon{{Species: 653, HPMax: 21, HP: 0, Level: 7}}
	for _, c := range []struct {
		caught     bool
		mine, foes []azrpc.BattleMon
		want       string
	}{{true, a, up, "capture"}, {false, a, ko, "ko"}, {false, dead, up, "perdu"}, {false, a, up, "fuite"}} {
		if got := battleOutcome(c.caught, c.mine, c.foes); got != c.want {
			t.Errorf("issue %q, attendu %q", got, c.want)
		}
	}
	team := []azrpc.Mon{{EC: 1, Species: 653, Level: 7, HPMax: 21}, {EC: 2, Species: 661, Level: 4, HPMax: 16}}
	if partyEC(team, a[0]) != 1 || partyEC(team, ko[0]) != 0 {
		t.Fatal("Pokémon de combat retrouvé dans l'équipe")
	}
	if partyEC(append(team, azrpc.Mon{EC: 3, Species: 653, Level: 7, HPMax: 21}), a[0]) != 0 {
		t.Fatal("deux Pokémon identiques : aucun ne doit être choisi")
	}
}

// Combat simulé : début, K.O. d'un Pokémon du joueur pendant le combat, fuite.
func TestPilotReportsBattle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	f := &azrpc.Fake{Zone: 259, Center: [3]float32{200, 0, 300}, PlayerModel: 1,
		Team: []azrpc.FakeMon{{EC: 0xCAFE, Species: 653, Met: 8, Level: 7, HP: 21, HPMax: 21, Name: "Feunnec"},
			{EC: 0xBEEF, Species: 661, Met: 259, Level: 4, HP: 16, HPMax: 16, Name: "Passerouge"}}}
	raddr, err := azrpc.StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go Run(ctx, Options{RPCAddr: raddr, Link: ln.Addr().String(), Log: log.New(io.Discard, "", 0)})
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	lines := make(chan string, 1000)
	go func() {
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	wait := func(prefix string) string {
		t.Helper()
		end := time.After(5 * time.Second)
		for {
			select {
			case l := <-lines:
				if strings.HasPrefix(l, prefix) {
					return l
				}
			case <-end:
				t.Fatalf("pas de ligne %q", prefix)
			}
		}
	}
	wait("TEAMJ ") // équipe lue : le pilote peut relier les Pokémon de combat
	time.Sleep(700 * time.Millisecond)
	f.SetBattleFlags(0x126) // sauvage (relevé du 30/11)
	f.SetBattle([]azrpc.BattleMon{{Species: 653, HPMax: 21, HP: 21, Level: 7}, {Species: 661, HPMax: 16, HP: 16, Level: 4}},
		[]azrpc.BattleMon{{Species: 13, HPMax: 14, HP: 14, Level: 3}})
	if l := wait("BATTLE "); l != "BATTLE 259 sauvage 13:3" {
		t.Fatalf("début : %q", l)
	}
	f.SetBattle([]azrpc.BattleMon{{Species: 653, HPMax: 21, HP: 0, Level: 7}, {Species: 661, HPMax: 16, HP: 16, Level: 4}},
		[]azrpc.BattleMon{{Species: 13, HPMax: 14, HP: 9, Level: 3}})
	if l := wait("BFAINT "); l != "BFAINT 0000CAFE" {
		t.Fatalf("K.O. : %q", l)
	}
	f.SetBattle(nil, nil)
	if l := wait("BATTLEEND "); l != "BATTLEEND fuite 13 3" {
		t.Fatalf("fin : %q", l)
	}
}
