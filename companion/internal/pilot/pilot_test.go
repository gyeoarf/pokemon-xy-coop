package pilot

import (
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
)

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func dist(a, b [3]float32) float64 {
	var s float64
	for i := range a {
		d := float64(a[i] - b[i])
		s += d * d
	}
	return math.Sqrt(s)
}

// Chaîne complète sans le jeu : faux Azahar A → pilote A → compagnon A → hub → compagnon B →
// pilote B → PNJ fantôme du faux Azahar B, et l'inverse.
func TestGhostFollowsFriendEndToEnd(t *testing.T) {
	t.Run("fantome-cree", func(t *testing.T) { runEndToEnd(t, false) })
	t.Run("pnj-emprunte", func(t *testing.T) { runEndToEnd(t, true) })
}

func runEndToEnd(t *testing.T, noGate bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	if testing.Verbose() {
		quiet = log.Default()
	}

	hj, err := journal.Open(filepath.Join(t.TempDir(), "hub.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer hj.Close()
	h := hub.New("hub", hj, quiet)
	haddr, err := h.Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	type side struct {
		fake *azrpc.Fake
	}
	var sides [2]side
	for i := range sides {
		f := &azrpc.Fake{Zone: 7, Center: [3]float32{float32(200 + 300*i), 0, 300}, NoGate: noGate}
		if !noGate {
			f.NPCModel = 0x30 // aucun PNJ au modèle du héros garçon : seul le modèle du joueur est sûr
		}
		raddr, err := azrpc.StartFake("127.0.0.1:0", f)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		sides[i].fake = f
		link := freePort(t)
		p := &app.Player{Name: fmt.Sprintf("J%d", i), URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: link, Log: quiet, Dir: t.TempDir()}
		go p.Run(ctx)
		go Run(ctx, Options{RPCAddr: raddr, Link: link, Log: quiet})
	}

	time.Sleep(6 * time.Second)
	for i, s := range sides {
		other := sides[1-i].fake
		if s.fake.Frozen() {
			t.Fatalf("côté %d : jeu figé (personnage créé avec un modèle non chargé sur la carte)", i)
		}
		g, writes := s.fake.Ghost()
		if writes < 50 {
			t.Fatalf("côté %d : seulement %d écritures du fantôme", i, writes)
		}
		// Le fantôme montre l'ami avec un retard de 150 ms plus le réseau : on accepte jusqu'à 0,6 s.
		best := math.MaxFloat64
		now := time.Now()
		for lag := 0; lag <= 600; lag += 10 {
			if d := dist(g, other.PlayerAt(now.Add(-time.Duration(lag)*time.Millisecond))); d < best {
				best = d
			}
		}
		t.Logf("côté %d : fantôme en %.1f %.1f %.1f, écart %.2f unités, %d écritures", i, g[0], g[1], g[2], best, writes)
		if best > 3 {
			t.Fatalf("côté %d : le fantôme ne suit pas l'ami (écart %.1f unités)", i, best)
		}
		created, anims := s.fake.Created()
		t.Logf("côté %d : fantôme créé par le jeu %v, animations demandées %v", i, created, anims)
		if created == noGate {
			t.Fatalf("côté %d : fantôme créé = %v, attendu %v", i, created, !noGate)
		}
		if !noGate && anims[4] == 0 {
			t.Fatalf("côté %d : l'animation de marche n'a jamais été demandée", i)
		}
	}
}
