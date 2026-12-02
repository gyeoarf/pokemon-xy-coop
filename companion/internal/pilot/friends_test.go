package pilot

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

// fakeLink : le compagnon vu par un pilote (lien local) ; garde les lignes reçues du pilote.
type fakeLink struct {
	addr  string
	mu    sync.Mutex
	got   []string
	conns []net.Conn
}

func startLink(t *testing.T) *fakeLink {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	f := &fakeLink{addr: l.Addr().String()}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.conns = append(f.conns, c)
			f.mu.Unlock()
			go func() {
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					f.mu.Lock()
					f.got = append(f.got, sc.Text())
					f.mu.Unlock()
				}
			}()
		}
	}()
	return f
}

func (f *fakeLink) send(line string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		fmt.Fprintln(c, line)
	}
}

func (f *fakeLink) lines(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, l := range f.got {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// À 3 joueurs : le pilote principal (ami 0) et un pilote d'ami 1 sur le même jeu. Chacun crée le
// personnage de son ami, sous ses identifiants, sans gel ; le pilote d'ami 1 n'envoie ni position, ni
// apparence, ni équipe du joueur (le principal s'en charge).
func TestTwoFriendPilots(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	if testing.Verbose() {
		quiet = log.Default()
	}
	f := &azrpc.Fake{Zone: 7, Center: [3]float32{200, 0, 300}, Multi: true,
		Team: []azrpc.FakeMon{{EC: 100, Species: 656, Met: 12, Level: 5, HP: 19, HPMax: 19, Name: "Grenousse"}}}
	raddr, err := azrpc.StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	links := [2]*fakeLink{startLink(t), startLink(t)}
	for k := range links {
		go Run(ctx, Options{RPCAddr: raddr, Link: links[k].addr, Friend: k, Log: quiet})
	}
	c, err := azrpc.Dial(raddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SelectGame()

	found := map[uint16]bool{}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && !(found[azrpc.FriendIDs(0).Ghost] && found[azrpc.FriendIDs(1).Ghost]) {
		for k := range links { // chaque ami marche sur la même carte, à un endroit différent
			links[k].send(fmt.Sprintf("GHOST 7 %d.00 0.00 %d.00 0.0000 2", 150+100*k, 250))
		}
		time.Sleep(100 * time.Millisecond)
		if sl, err := c.Slots(); err == nil {
			for _, s := range sl {
				if azrpc.Ours(s.EventID) {
					found[s.EventID] = true
				}
			}
		}
	}
	if !found[azrpc.FriendIDs(0).Ghost] || !found[azrpc.FriendIDs(1).Ghost] {
		t.Fatalf("personnages créés : %v (attendu un par ami)", found)
	}
	if f.Frozen() {
		t.Fatal("jeu figé")
	}
	if links[0].lines("POS ") == 0 || links[0].lines("LOOK ") == 0 {
		t.Fatal("le pilote principal n'envoie plus la position ou l'apparence du joueur")
	}
	for _, p := range []string{"POS ", "LOOK ", "TEAMJ ", "SPEED "} {
		if n := links[1].lines(p); n != 0 {
			t.Fatalf("pilote d'ami 1 : %d ligne(s) %q envoyée(s)", n, p)
		}
	}
}
