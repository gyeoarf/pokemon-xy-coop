package pilot

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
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
	t.Run("fantome-cree", func(t *testing.T) { runEndToEnd(t, false, [2]time.Duration{}) })
	// Sans porte d'appel (autre version du jeu) : aucun PNJ de la carte emprunté (avant le 02/12, un
	// vendeur ou Sannah suivait le joueur à la place de l'ami, vu sous Windows).
	t.Run("sans-porte-aucun-pnj", func(t *testing.T) { runEndToEnd(t, true, [2]time.Duration{}) })
}

// Vitesses de jeu différentes (turbo d'Azahar chez l'un, ralenti chez l'autre) : le joueur simulé fait
// son tour en 4 s d'un côté (200 %) et en 16 s de l'autre (50 %). Positions et fantôme suivent
// l'horloge réelle : chacun voit l'ami à sa vraie vitesse, sans retard qui s'accumule.
func TestGhostFollowsFriendAtDifferentSpeeds(t *testing.T) {
	runEndToEnd(t, false, [2]time.Duration{4 * time.Second, 16 * time.Second})
}

func runEndToEnd(t *testing.T, noGate bool, periods [2]time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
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
		f := &azrpc.Fake{Zone: 7, Center: [3]float32{float32(200 + 300*i), 0, 300}, NoGate: noGate,
			PlayerModel: uint16(1 + i), // côté 0 : héros modèle 1, côté 1 : modèle 2
			Team:        []azrpc.FakeMon{{EC: uint32(100 + i), Species: 656, Met: 12, Level: 5, HP: 19, HPMax: 19, Name: "Grenousse"}}}
		f.Period = periods[i]
		f.Speed = float64(1 + i) // côté 0 à 100 %, côté 1 à 200 % (vitesse d'émulation d'Azahar)
		if !noGate {
			// Côté 0 : le modèle de l'ami (2) est présent sur la carte (un PNJ l'utilise) ; côté 1, absent.
			// Dans les deux cas le fantôme doit prendre le modèle du joueur local (sécurité de la sauvegarde).
			f.NPCModel = []uint16{2, 0x30}[i]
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

	if noGate {
		time.Sleep(6 * time.Second)
		for i, s := range sides {
			if _, writes := s.fake.Ghost(); writes != 0 {
				t.Fatalf("côté %d : %d écritures dans un PNJ de la carte (emprunté à la place de l'ami)", i, writes)
			}
			if s.fake.Frozen() {
				t.Fatalf("côté %d : jeu figé", i)
			}
		}
		return
	}
	// Jusqu'à 10 s (machine lente : création après 0,5 s de carte stable + loadQuiet + quietDelay).
	for t0 := time.Now(); time.Since(t0) < 10*time.Second; time.Sleep(200 * time.Millisecond) {
		_, w0 := sides[0].fake.Ghost()
		_, w1 := sides[1].fake.Ghost()
		if w0 >= 50 && w1 >= 50 && time.Since(t0) > 6*time.Second {
			break
		}
	}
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
		// Animation du fantôme : vitesse de l'ami / vitesse locale (2 chez le côté 0, 0,5 chez le côté 1).
		if want := []float32{2, 0.5}[i]; !noGate && s.fake.AnimSpeed() != want {
			t.Fatalf("côté %d : vitesse d'animation du fantôme %.2f, attendu %.2f", i, s.fake.AnimSpeed(), want)
		}
		if m := s.fake.CreatedModel(); !noGate && m != uint16(1+i) {
			t.Fatalf("côté %d : fantôme créé avec le modèle %d, attendu celui du joueur local (%d)", i, m, 1+i)
		}
	}
	if !noGate {
		// Menu plein écran (écran d'équipe…) : rien n'est écrit pour nos personnages tant que le joueur n'a
		// pas la main, puis le fantôme repart après quietDelay (gel au retour de l'écran d'équipe, 01/12).
		f := sides[0].fake
		f.SetBusy(true)
		time.Sleep(300 * time.Millisecond)
		_, w0 := f.Ghost()
		time.Sleep(800 * time.Millisecond)
		if _, w1 := f.Ghost(); w1 != w0 {
			t.Fatalf("menu ouvert : %d écritures du fantôme, attendu aucune", w1-w0)
		}
		f.SetBusy(false)
		time.Sleep(3 * time.Second)
		if _, w2 := f.Ghost(); w2 == w0 {
			t.Fatal("retour du menu : le fantôme ne repart pas")
		}
		if f.Frozen() {
			t.Fatal("jeu figé après le retour du menu")
		}
	}
}

// Le pilote lit l'apparence et l'équipe complète dans la mémoire (chiffrée) du jeu simulé.
func TestPilotSendsLookAndTeam(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f := &azrpc.Fake{Zone: 7, Center: [3]float32{200, 0, 300}, PlayerModel: 2,
		Team: []azrpc.FakeMon{{EC: 0xCAFE, Species: 656, Met: 12, Level: 5, HP: 19, HPMax: 19, Name: "Grenousse"},
			{EC: 0xBEEF, Species: 661, Met: 258, Level: 3, HP: 0, HPMax: 14, Name: "Passerouge"}}}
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
	c.SetReadDeadline(time.Now().Add(8 * time.Second))
	sc := bufio.NewScanner(c)
	gotLook, gotTeam := false, false
	for sc.Scan() && !(gotLook && gotTeam) {
		l := sc.Text()
		if l == "LOOK 2" || strings.HasPrefix(l, "LOOK 2 ") {
			gotLook = true
		}
		if strings.HasPrefix(l, "TEAMJ ") {
			var team []proto.TeamMon
			if err := json.Unmarshal([]byte(l[6:]), &team); err != nil {
				t.Fatal(err)
			}
			if len(team) != 2 || team[0].EC != 0xCAFE || team[0].Name != "Grenousse" || team[1].HP != 0 || team[1].MetLoc != 258 || len(team[0].Moves) != 1 {
				t.Fatalf("équipe relue : %+v", team)
			}
			gotTeam = true
		}
	}
	if !gotLook || !gotTeam {
		t.Fatalf("apparence %v, équipe %v", gotLook, gotTeam)
	}
}

// Soul Link, blocage expérimental : le pilote met à 0 PV un Pokémon de la liste SLBLOCK, seulement
// quand le joueur marche (jamais pendant un combat simulé), sans abîmer l'emplacement.
func TestPilotBlocksOnlyWhileWalking(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := &azrpc.Fake{Zone: 7, Center: [3]float32{200, 0, 300}, PlayerModel: 2,
		Team: []azrpc.FakeMon{{EC: 0xCAFE, Species: 656, Met: 12, Level: 5, HP: 19, HPMax: 19, Name: "Grenousse"},
			{EC: 0xBEEF, Species: 661, Met: 258, Level: 3, HP: 14, HPMax: 14, Name: "Passerouge"}}}
	raddr, err := azrpc.StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.SetStill(true) // en combat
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
	fmt.Fprintln(c, "SLBLOCK 0000BEEF")
	applied := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "SLAPPLIED ") {
				applied <- sc.Text()
			}
		}
	}()
	select {
	case l := <-applied:
		t.Fatalf("écriture pendant le combat : %s", l)
	case <-time.After(7 * time.Second): // au moins deux relectures de l'équipe
	}
	if hp, _ := f.MonHP(1); hp != 14 {
		t.Fatalf("PV changés pendant le combat : %d", hp)
	}
	f.SetStill(false) // fin du combat, le joueur repart
	select {
	case l := <-applied:
		if l != "SLAPPLIED 0000BEEF 14" { // PV d'avant, rendus si c'était la règle stricte des paires
			t.Fatalf("ligne : %q", l)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("jamais bloqué alors que le joueur marche")
	}
	time.Sleep(200 * time.Millisecond)
	if hp, ok := f.MonHP(1); !ok || hp != 0 {
		t.Fatalf("Passerouge : PV %d, emplacement intact %v", hp, ok)
	}
	if hp, ok := f.MonHP(0); !ok || hp != 19 {
		t.Fatalf("Grenousse ne devait pas changer : PV %d, intact %v", hp, ok)
	}
	// Soigné au Centre Pokémon : de nouveau mis à 0 au pas suivant.
	f.SetMon(1, azrpc.FakeMon{EC: 0xBEEF, Species: 661, Met: 258, Level: 3, HP: 14, HPMax: 14, Name: "Passerouge"})
	select {
	case <-applied:
	case <-time.After(10 * time.Second):
		t.Fatal("pas remis à 0 après un soin")
	}
	// Paires strictes : le partenaire revient, le Pokémon sort de la liste et retrouve ses PV (une fois,
	// jamais plus que son maximum).
	fmt.Fprintln(c, "SLBLOCK")
	fmt.Fprintln(c, "SLRESTORE 0000BEEF:99")
	deadline := time.Now().Add(10 * time.Second)
	for {
		if hp, ok := f.MonHP(1); ok && hp == 14 {
			break
		}
		if time.Now().After(deadline) {
			hp, _ := f.MonHP(1)
			t.Fatalf("PV non rendus : %d", hp)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Jamais le dernier Pokémon valide : le pilote le signale (SLLAST) au lieu de le mettre à 0 PV.
func TestPilotKeepsLastValidMon(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	f := &azrpc.Fake{Zone: 7, Center: [3]float32{200, 0, 300}, PlayerModel: 2,
		Team: []azrpc.FakeMon{{EC: 0xBEEF, Species: 661, Met: 258, Level: 3, HP: 14, HPMax: 14, Name: "Passerouge"},
			{EC: 0xCAFE, Species: 656, Met: 12, Level: 5, HP: 0, HPMax: 19, Name: "Grenousse"}}}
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
	fmt.Fprintln(c, "SLBLOCK 0000BEEF")
	c.SetReadDeadline(time.Now().Add(12 * time.Second))
	sc := bufio.NewScanner(c)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "SLAPPLIED") {
			t.Fatal("dernier Pokémon valide mis à 0 PV")
		}
		if sc.Text() == "SLLAST 0000BEEF" {
			if hp, _ := f.MonHP(0); hp != 14 {
				t.Fatalf("PV changés : %d", hp)
			}
			return
		}
	}
	t.Fatal("SLLAST jamais reçu")
}
