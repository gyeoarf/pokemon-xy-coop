package pilot

import (
	"bufio"
	"context"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

func TestBattleKindAndOutcome(t *testing.T) {
	if battleKind(0x3D1, 1) != "?" || battleKind(0, 5) != "horde" || battleKind(0, 2) != "dresseur" || battleKind(0xFFFF, 3) != "dresseur" ||
		battleKind(0x100, 1) != "sauvage" || battleKind(0x102, 1) != "dresseur" || battleKind(0x100, 5) != "horde" || battleKind(0x102, 5) != "dresseur" {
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
	}{{true, a, up, "capture"}, {false, a, ko, "ko"}, {false, dead, up, "perdu"}, {true, dead, up, "perdu"}, {true, a, ko, "ko"}, {false, a, up, "fuite"}} {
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
	f.SetBattleMode(0x100) // sauvage (relevé du 30/11)
	f.SetBattle([]azrpc.BattleMon{{Species: 653, HPMax: 21, HP: 21, Level: 7}, {Species: 661, HPMax: 16, HP: 16, Level: 4}},
		[]azrpc.BattleMon{{Species: 13, HPMax: 14, HP: 14, Level: 3}})
	if l := wait("BATTLE "); l != "BATTLE 259 sauvage 13:3 mode:100 balls:10" {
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
	// Capture avec l'équipe pleine : le Pokémon arrive dans le PC, signalé par BOXNEW.
	f.SetBattle([]azrpc.BattleMon{{Species: 653, HPMax: 21, HP: 21, Level: 7}}, []azrpc.BattleMon{{Species: 16, HPMax: 15, HP: 3, Level: 3}})
	wait("BATTLE ")
	f.SetCatchScreen()
	time.Sleep(400 * time.Millisecond)
	f.SetBoxMon(0, azrpc.FakeMon{EC: 0x77, Species: 16, Met: 12, Name: "Roucool"})
	f.SetBattle(nil, nil)
	if l := wait("BATTLEEND "); l != "BATTLEEND capture 16 3" {
		t.Fatalf("fin : %q", l)
	}
	if l := wait("BOXNEW "); !strings.Contains(l, `"name":"Roucool"`) || !strings.Contains(l, `"met":12`) {
		t.Fatalf("PC : %q", l)
	}
}

// Erreur interne du pilote (plantage du 01/12 sur les rails) : coop ne meurt pas, le pilote repart et
// se relie de nouveau au compagnon.
func TestPilotRecoversFromPanic(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	f := &azrpc.Fake{Zone: 12, Center: [3]float32{200, 0, 300}, PlayerModel: 1}
	raddr, err := azrpc.StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var once sync.Once
	testPanic = func() { once.Do(func() { panic("essai") }) }
	defer func() { testPanic = nil }()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan error, 1)
	var logb strings.Builder
	var lmu sync.Mutex
	go func() {
		done <- Run(ctx, Options{RPCAddr: raddr, Link: ln.Addr().String(), Log: log.New(writerFunc(func(p []byte) (int, error) {
			lmu.Lock()
			defer lmu.Unlock()
			return logb.Write(p)
		}), "", 0)})
	}()
	// Après la reprise, le pilote se relie de nouveau au compagnon et envoie des positions.
	pos := make(chan struct{}, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					if strings.HasPrefix(sc.Text(), "POS ") {
						pos <- struct{}{}
						return
					}
				}
			}(c)
		}
	}()
	select {
	case <-pos:
	case <-time.After(10 * time.Second):
		t.Fatal("aucune position après la reprise")
	}
	select {
	case err := <-done:
		t.Fatalf("pilote arrêté : %v", err)
	default:
	}
	lmu.Lock()
	defer lmu.Unlock()
	if !strings.Contains(logb.String(), "erreur interne du pilote, il repart") {
		t.Fatalf("journal : %s", logb.String())
	}
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(p []byte) (int, error) { return w(p) }
