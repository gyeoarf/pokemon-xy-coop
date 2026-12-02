package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gametext"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/randomizer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/soullink"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/zones"
)

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// cutProxy : relais TCP entre un joueur et l'hôte, qu'on peut couper (panne réseau simulée).
type cutProxy struct {
	mu    sync.Mutex
	conns []net.Conn
	down  bool
}

func (c *cutProxy) start(t *testing.T, target string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			a, err := ln.Accept()
			if err != nil {
				return
			}
			c.mu.Lock()
			if c.down {
				c.mu.Unlock()
				a.Close()
				continue
			}
			b, err := net.Dial("tcp", target)
			if err != nil {
				c.mu.Unlock()
				a.Close()
				continue
			}
			c.conns = append(c.conns, a, b)
			c.mu.Unlock()
			go io.Copy(a, b)
			go io.Copy(b, a)
		}
	}()
	return ln.Addr().String()
}

func (c *cutProxy) set(down bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.down = down
	if down {
		for _, x := range c.conns {
			x.Close()
		}
		c.conns = nil
	}
}

// fakePlugin : client du lien local (joue le plugin et le pilote), garde les lignes reçues.
type fakePlugin struct {
	mu    sync.Mutex
	lines []string
	conn  net.Conn
}

func dialPlugin(t *testing.T, addr string) *fakePlugin {
	var c net.Conn
	var err error
	for i := 0; i < 50; i++ {
		if c, err = net.Dial("tcp", addr); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	f := &fakePlugin{conn: c}
	fmt.Fprintf(c, "HELLO 1 0004000000055D00 0\n")
	go func() {
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			f.mu.Lock()
			f.lines = append(f.lines, sc.Text())
			f.mu.Unlock()
		}
	}()
	return f
}

func (f *fakePlugin) send(l string) { fmt.Fprintln(f.conn, l) }

// wait attend une ligne reçue après la position from qui commence par prefix ; renvoie sa position.
func (f *fakePlugin) wait(t *testing.T, from int, prefix string, d time.Duration) int {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		f.mu.Lock()
		for i := from; i < len(f.lines); i++ {
			if strings.HasPrefix(f.lines[i], prefix) {
				f.mu.Unlock()
				return i
			}
		}
		f.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t.Fatalf("ligne %q jamais reçue (reçu : %q)", prefix, f.lines[from:])
	return -1
}

func (f *fakePlugin) line(i int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lines[i]
}

func (f *fakePlugin) n() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.lines)
}

// Synchros de l'étape 2 de bout en bout (sans le jeu) : apparence, équipe complète, discussion,
// emotes, proximité de l'ami, puis coupure réseau et reconnexion propre.
func TestStep2Syncs(t *testing.T) {
	names := make([]string, 700)
	names[1] = "Ecras'Face"
	species := make([]string, 722)
	species[656] = "Grenousse"
	abilities := make([]string, 190)
	abilities[67] = "Torrent"
	gametext.Set(map[string][]string{"attaques": names, "especes": species, "talents": abilities})
	defer gametext.Set(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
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
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var px cutProxy
	paddr := px.start(t, haddr)

	a := &Player{Name: "Lea", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	b := &Player{Name: "Tom", URL: "ws://" + paddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	icons := 0
	b.Icon = func(m proto.TeamMon) (string, *image.NRGBA) { // icône lue dans le jeu de Tom (simulée)
		if m.Species != 656 {
			return "", nil
		}
		icons++
		return "icon:812", image.NewNRGBA(image.Rect(0, 0, 40, 30))
	}
	b.UI = map[string]*image.NRGBA{"pokelist_0": image.NewNRGBA(image.Rect(0, 0, 160, 60))}
	b.Text = func(text string, h, o int) *image.NRGBA { return image.NewNRGBA(image.Rect(0, 0, 8*len(text), h)) }
	go a.Run(ctx)
	go b.Run(ctx)
	pa, pb := dialPlugin(t, a.BridgeAddr), dialPlugin(t, b.BridgeAddr)
	for !a.connected() || !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	b.say("rien") // attendre que chacun connaisse l'autre
	pa.wait(t, 0, "CHAT Tom : rien", 5*time.Second)

	// Équipe vide de Tom (début de partie) : Léa le sait (« aucun Pokémon » et non « pas reçue »).
	pb.send("TEAMJ []")
	pa.wait(t, 0, "FTEAM 0", 5*time.Second)

	// Apparence et équipe complète de Léa, vues chez Tom.
	pa.send("LOOK 1 1 -")
	pa.send(`TEAMJ [{"sp":656,"lv":12,"hp":0,"hpmax":34,"name":"Grenousse","ec":7,"moves":[1,45],"nature":3,"met":12,"ability":67}]`)
	pb.wait(t, 0, "GHOSTLOOK 1", 5*time.Second)
	// Tenue en deux morceaux (0.9.7) : les deux sont relayés tels quels, dans le même ordre.
	pa.send("LOOK 1 1 a1b2 c3d4")
	pb.wait(t, 0, "GHOSTLOOK 1 a1b2 c3d4", 5*time.Second)
	i := pb.wait(t, 0, "FTEAM 1", 5*time.Second)
	if j := pb.wait(t, 0, "IMG icon:812 40 30", 2*time.Second); j > i {
		t.Fatal("icône envoyée après l'équipe")
	}
	pb.wait(t, 0, "IMGE icon:812", 2*time.Second)
	if j := pb.wait(t, i, "FMONI 0 icon:812", 2*time.Second); j < pb.wait(t, i, "FMONX 0", time.Second) {
		t.Fatal("FMONI avant la fin de l'équipe")
	}
	pb.wait(t, 0, "IMGE ui:pokelist_0", 2*time.Second)
	pb.wait(t, 0, "UITXT equipe txt:15:0:", 2*time.Second) // libellés du menu A, police du jeu
	pb.wait(t, 0, "TOPI txt:19:0:", 5*time.Second)         // panneau de lieu : nom de l'ami, puis lieu
	pb.wait(t, 0, "UITXT ami txt:19:0:"+fmt.Sprintf("%x", "Lea"), 5*time.Second)
	pb.wait(t, 0, "UITXT lieu txt:15:0:", 5*time.Second)                    // petite fenêtre du menu A
	pb.wait(t, 0, "NOTE txt:15:0:", 5*time.Second)                          // notification rendue avec la police du jeu
	pb.wait(t, i, "FMONT 0 nom txt:19:0:4772656e6f75737365", 2*time.Second) // « Grenousse »
	pb.wait(t, i, "FMONT 0 pvmax txt:16:1:3334", 2*time.Second)
	pb.wait(t, i, "FMONT 0 talent txt:15:0:", 2*time.Second) // écran du haut
	pb.wait(t, i, "FMONT 0 att2 txt:15:0:", 2*time.Second)
	pb.wait(t, 0, "IMGE txt:19:0:4772656e6f75737365", 2*time.Second)
	if l := pb.line(pb.wait(t, i, "FMON 0 ", 2*time.Second)); l != "FMON 0 Grenousse N12 PV 0/34 KO, Rigide, 2 attaque(s)" {
		t.Fatalf("ligne d'équipe : %q", l)
	}
	if l := pb.line(pb.wait(t, i, "FMOND 0 ", 2*time.Second)); l != "FMOND 0 656 12 0 34 0 KO 0 0 Grenousse" {
		t.Fatalf("carte de l'écran d'équipe : %q", l)
	}
	if l := pb.line(pb.wait(t, i, "FMONX 0 ", 2*time.Second)); l != "FMONX 0 Grenousse | N. 12   PV 0 / 34 | Nature : Rigide | Talent : Torrent | Objet : - | - Ecras'Face | - attaque 45" {
		t.Fatalf("détail : %q", l)
	}

	// Discussion et emote (depuis la fenêtre de Tom, puis depuis le menu du plugin de Léa).
	b.say("salut Lea")
	pa.wait(t, 0, "CHAT Tom : salut Lea", 5*time.Second)
	pa.wait(t, 0, "NOTIFY Tom : salut Lea", 5*time.Second)
	pa.send("EMOTE bravo")
	pb.wait(t, 0, "CHAT * Lea applaudit", 5*time.Second)
	pb.wait(t, 0, "GHOSTEMOTE bravo", 5*time.Second)

	// Proximité : le pilote de Tom dit qu'il est devant Léa ; le plugin reçoit le nom de l'ami.
	pb.send("NEAR 1")
	pb.wait(t, 0, "NEAR 1 Lea", 5*time.Second)
	pb.send("NEAR 0")
	pb.wait(t, 0, "NEAR 0", 5*time.Second)

	// Rues d'Illumis : les fiches de rail de Léa arrivent avec sa position chez Tom.
	pa.send("POS 69 637.80 3.00 1014.90 0.5000 4 a1b2c3")
	pb.wait(t, 0, "GHOST 69 637.80 3.00 1014.90 0.5000 4 a1b2c3", 5*time.Second)

	// Coupure réseau de Tom : le fantôme disparaît, un message envoyé pendant la coupure arrive
	// à la reconnexion, et l'apparence de Léa est renvoyée.
	px.set(true)
	k := pb.n()
	pb.wait(t, k, "GHOST -", 5*time.Second)
	b.say("pendant la coupure")
	time.Sleep(500 * time.Millisecond)
	px.set(false)
	pa.wait(t, 0, "CHAT Tom : pendant la coupure", 15*time.Second)
	pb.wait(t, k, "GHOSTLOOK 1", 15*time.Second)

	// Un plugin qui se reconnecte reçoit tout de suite l'apparence, l'équipe et l'historique.
	pc := dialPlugin(t, b.BridgeAddr)
	pc.wait(t, 0, "GHOSTLOOK 1 a1b2 c3d4", 3*time.Second)
	pc.wait(t, 0, "FMON 0 Grenousse", 3*time.Second)
	pc.wait(t, 0, "IMGE icon:812", 3*time.Second) // le plugin a oublié ses images : renvoyées
	pc.wait(t, 0, "FMONI 0 icon:812", 3*time.Second)
	pc.wait(t, 0, "IMGE ui:pokelist_0", 3*time.Second)
	pc.wait(t, 0, "CHAT * Lea applaudit", 3*time.Second)
}

// Soul Link relié à l'équipe lue (sans le jeu) : run créé par Léa, captures notées toutes seules chez
// chacun, K.O. de Léa annoncé chez Tom avec le Pokémon à mettre au PC, rencontre ratée depuis le menu.
func TestSoulLinkFromTeams(t *testing.T) {
	guardHooks = true // détours du jeu (COOP_SOULLINK_CROCHETS=1)
	defer func() { guardHooks = false }()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	if testing.Verbose() {
		quiet = log.Default()
	}
	zones.SetForTest(nil, []string{"", "", "", "", "", "", "", "", "Bourg Croquis", "Route 3", "Route 4", "", "Route 2"},
		map[uint16]uint16{5: 8, 6: 12, 7: 9, 8: 10})
	defer zones.SetForTest(nil, nil, nil)
	hj, err := journal.Open(filepath.Join(t.TempDir(), "hub.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer hj.Close()
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := &Player{Name: "Lea", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	win := &lockedBuf{}
	b := &Player{Name: "Tom", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: log.New(win, "", log.Ltime), Dir: t.TempDir(), SoulBlock: true, Window: true}
	go a.Run(ctx)
	go b.Run(ctx)
	pa, pb := dialPlugin(t, a.BridgeAddr), dialPlugin(t, b.BridgeAddr)
	for !a.connected() || !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	b.say("rien")
	pa.wait(t, 0, "CHAT Tom : rien", 5*time.Second)
	pa.wait(t, 0, "SLL 0 Aucun run", 5*time.Second)

	// Chacun a déjà son starter (Bourg Croquis, reçu sans combat : lien « Don ») ; Léa crée le run : les deux starters sont liés.
	pa.send(`TEAMJ [{"sp":650,"lv":5,"hp":20,"hpmax":20,"name":"Marisson","ec":11,"met":8}]`)
	pb.send(`TEAMJ [{"sp":653,"lv":5,"hp":20,"hpmax":20,"name":"Feunnec","ec":21,"met":8},{"sp":1,"name":"Echange","ec":29,"met":12,"ht":true}]`)
	waitTeams(t, a, b) // CI lente (01/12) : le run arrivait avant l'équipe de Tom
	a.command("soullink nouveau")
	pb.wait(t, 0, "SLL 1 Gift : Bourg Croquis : vivant | Lea Marisson, Moi Feunnec", 5*time.Second)
	pa.wait(t, 0, "SLL 1 Gift : Bourg Croquis : vivant | Moi Marisson, Tom Feunnec", 5*time.Second)
	// Avant le tuto de capture (starter seul, aucune Ball) : la rencontre ne compte pas, le lieu reste libre.
	k0 := pa.n()
	pa.send("BATTLE 6 sauvage 16:3 mode:100 balls:0")
	pa.wait(t, k0, "NOTIFY Soul Link : pas encore de Poke Balls, cette rencontre de Route 2 ne compte pas", 5*time.Second)
	pa.send("BATTLEEND fuite 16 3")

	// K.O. de Marisson chez Léa : le lien rompt, Tom est prévenu en jeu et doit mettre Feunnec au PC.
	k := pb.n()
	// Léa garde un Pokémon valide (reçu en échange, hors run) : pas de fin du run.
	pa.send(`TEAMJ [{"sp":650,"lv":6,"hp":0,"hpmax":22,"name":"Marisson","ec":11,"met":8},{"sp":1,"lv":5,"hp":10,"hpmax":10,"name":"Bulbi","ec":14,"met":12,"ht":true}]`)
	pb.wait(t, k, "NOTIFY Soul Link : lien rompu a Bourg Croquis (gift) : K.O. de Marisson, Feunnec ne combat plus", 5*time.Second)
	pb.wait(t, k, "SLL 1 AU PC : Feunnec (lien rompu (K.O. de Marisson))", 5*time.Second)

	// Blocage expérimental (Tom l'a activé) : le pilote reçoit la liste, met Feunnec à 0 PV et le dit.
	pb.wait(t, k, "SLBLOCK 00000015", 5*time.Second)
	pb.wait(t, k, "SLGUARD 00000015", 5*time.Second) // même liste pour les détours du plugin
	g := pb.n()
	pb.send("SLREFUSED 00000015") // soin refusé au Centre : prévenu en jeu
	pb.wait(t, g, "NOTIFY Feunnec ne peut pas etre soigne (Soul Link)", 5*time.Second)
	if pa.n() > 0 {
		for i := 0; i < pa.n(); i++ {
			if strings.HasPrefix(pa.line(i), "SLBLOCK 0") {
				t.Fatalf("Léa n'a pas activé le blocage : %q", pa.line(i))
			}
		}
	}
	k = pb.n()
	pb.send("SLAPPLIED 00000015")
	pb.wait(t, k, "SLL 1 BLOQUE : Feunnec", 5*time.Second)
	if !strings.Contains(b.soulLinkStatus(), "Feunnec") {
		t.Fatal("état Soul Link de Tom incomplet")
	}

	// Second Pokémon du même lieu (déjà dans l'équipe, essai à quatre du 02/12) : il ne compte pas ; mis
	// à 0 PV, le joueur lit pourquoi.
	k = pb.n()
	pb.send(`TEAMJ [{"sp":653,"lv":5,"hp":0,"hpmax":20,"name":"Feunnec","ec":21,"met":8},{"sp":661,"lv":5,"hp":15,"hpmax":15,"name":"Passerouge","ec":22,"met":8},{"sp":1,"lv":5,"hp":10,"hpmax":10,"name":"Bulbi","ec":23,"met":12,"ht":true}]`)
	pb.wait(t, k, "SLBLOCK 00000015 00000016", 5*time.Second)
	k = pb.n()
	pb.send("SLAPPLIED 00000016 15")
	pb.wait(t, k, "NOTIFY Soul Link : Passerouge ne compte pas (pas la premiere rencontre du lieu), mis a 0 PV", 5*time.Second)

	// Tom rate sa rencontre sur la Route 2 (zone 6) depuis le menu du plugin.
	pb.send("POS 6 0 0 0 0 0")
	time.Sleep(200 * time.Millisecond)
	k = pb.n()
	pb.send("SLMISS")
	pb.wait(t, k, "NOTIFY Rencontre ratee notee a Route 2.", 5*time.Second)
	pa.wait(t, 0, "SLL 2 Route 2 : rompu | Moi -, Tom rate", 5*time.Second)
	k = pb.n()
	pb.send("SLMISS")
	pb.wait(t, k, "NOTIFY Vous avez deja une rencontre a Route 2.", 5*time.Second)

	// Le Pokémon échangé n'a jamais été noté.
	if r := a.soulLinkStatus(); strings.Contains(r, "Echange") {
		t.Fatalf("Pokémon échangé noté dans le run : %s", r)
	}

	// Combats lus par le pilote. Horde sur la Route 2 : 1re rencontre de Léa, elle fuit -> ratée.
	k = pa.n()
	pa.send("BATTLE 6 horde 16:3 16:3 16:3 16:3 16:3 mode:200 balls:10")
	pa.wait(t, k, "NOTIFY Soul Link : 1re rencontre de Route 2, c'est elle qui compte", 5*time.Second)
	pa.send("BATTLEEND fuite 16 3")
	pa.wait(t, k, "SLL 2 Route 2 : rompu | Moi rate, Tom rate", 5*time.Second)
	k = pa.n()
	pa.send("BATTLE 6 horde 16:3 16:3 16:3 16:3 16:3")
	pa.wait(t, k, "NOTIFY Soul Link : rencontre de Route 2 deja faite, celle-ci ne compte pas", 5*time.Second)
	pa.send("BATTLEEND ko 16 3")
	// Clause doublons (par défaut) : Marisson déjà capturé par Léa, la rencontre suivante comptera.
	k = pa.n()
	pa.send("BATTLE 7 horde 650:4 650:4 650:4 650:4 650:4")
	pa.wait(t, k, "NOTIFY Soul Link : n° 650 en double, la rencontre suivante comptera", 5*time.Second)
	pa.send("BATTLEEND fuite 650 4")
	time.Sleep(300 * time.Millisecond)
	if r := a.soulLinkStatus(); strings.Contains(r, "Route 3") {
		t.Fatalf("doublon noté comme rencontre : %s", r)
	}
	// Un seul adversaire (peut-être un dresseur) battu : rien n'est noté, le joueur est prévenu. Plus
	// aucune Ball, mais Léa en a déjà eu : la rencontre compte quand même.
	k = pa.n()
	pa.send("BATTLE 5 ? 263:3 balls:0")
	pa.wait(t, k, "NOTIFY Soul Link : 1re rencontre de Bourg Croquis (si sauvage), c'est elle qui compte", 5*time.Second)
	pa.send("BATTLEEND ko 263 3")
	pa.wait(t, k, "NOTIFY Soul Link : si c'etait un Pokemon sauvage, menu Soul Link > Rencontre ratee ici", 5*time.Second)
	// Capture en combat : lien du lieu (pas « Don »), en attente de Tom.
	k = pa.n()
	pa.send("BATTLE 5 ? 263:3")
	pa.send(`TEAMJ [{"sp":650,"lv":6,"hp":0,"hpmax":22,"name":"Marisson","ec":11,"met":8},{"sp":263,"lv":3,"hp":12,"hpmax":12,"name":"Zigzaton","ec":12,"met":8}]`)
	pa.send("BATTLEEND capture 263 3")
	pa.wait(t, k, "NOTIFY Soul Link : Zigzaton note a Bourg Croquis, en attente de l'ami", 5*time.Second)
	pa.wait(t, k, "SLL 2 Bourg Croquis : en attente | Moi Zigzaton, Tom -", 5*time.Second)
	// K.O. en combat (BFAINT) : le lien est rompu tout de suite chez Tom.
	k = pb.n()
	pa.send("BATTLE 6 dresseur 16:5 19:5")
	pa.send("BFAINT 0000000C")
	pb.wait(t, k, "NOTIFY Soul Link : lien rompu a Bourg Croquis : K.O. de Zigzaton", 5*time.Second)
	// Équipe lue toute à 0 PV en plein combat (copie de combat) : pas de fin du run avant la fin du combat.
	pa.send(`TEAMJ [{"sp":650,"lv":6,"hp":0,"hpmax":22,"name":"Marisson","ec":11,"met":8},{"sp":263,"lv":3,"hp":0,"hpmax":12,"name":"Zigzaton","ec":12,"met":8}]`)
	time.Sleep(500 * time.Millisecond)
	for i := k; i < pb.n(); i++ {
		if strings.Contains(pb.line(i), "fin du run") {
			t.Fatalf("fin du run annoncée pendant le combat : %q", pb.line(i))
		}
	}
	// Combat perdu : équipe entière K.O., fin du run annoncée aux deux ; on peut continuer.
	pa.send("BATTLEEND perdu 16 5")
	pb.wait(t, k, "NOTIFY Soul Link : toute l'equipe de Lea est K.O., fin du run (/soullink continuer pour poursuivre)", 5*time.Second)
	pb.wait(t, k, "SLL 1 RUN TERMINE : equipe de Lea K.O.", 5*time.Second)
	if msg := b.soulContinue(); msg != "Le run continue." {
		t.Fatal(msg)
	}
	pa.wait(t, 0, "NOTIFY Soul Link : le run continue", 5*time.Second)

	// Capture avec l'équipe pleine : le pilote signale le Pokémon arrivé au PC.
	k = pa.n()
	pa.send("BATTLE 7 ? 16:3")
	pa.send("BATTLEEND capture 16 3")
	pa.send(`BOXNEW [{"sp":16,"lv":0,"hp":0,"hpmax":0,"name":"Roucool","ec":119,"met":9}]`)
	pa.wait(t, k, "NOTIFY Soul Link : Roucool note a Route 3, en attente de l'ami (PC)", 5*time.Second)
	pa.wait(t, k, "SLL 4 Route 3 : en attente | Moi Roucool, Tom -", 5*time.Second)

	// Fuite vue comme une capture (même écran de fin, 30/11) : aucun Pokémon nouveau -> ratée.
	captureCheck = 300 * time.Millisecond
	defer func() { captureCheck = 20 * time.Second }()
	k = pa.n()
	pa.send("BATTLE 8 sauvage 13:3 mode:100")
	pa.send("BATTLEEND capture 13 3")
	pa.wait(t, k, "SLL 5 Route 4 : rompu | Moi rate, Tom -", 5*time.Second)

	// Dernier Pokémon valide de Tom dans un lien rompu (Feunnec bloqué, l'autre à 0 PV) : fin du run,
	// une seule fois, même après « continuer » et une nouvelle lecture de la même équipe.
	k = pa.n()
	pb.send(`TEAMJ [{"sp":653,"lv":5,"hp":0,"hpmax":20,"name":"Feunnec","ec":21,"met":8},{"sp":1,"hp":0,"hpmax":10,"name":"Echange","ec":29,"met":12,"ht":true}]`)
	pa.wait(t, k, "NOTIFY Soul Link : toute l'equipe de Tom est K.O., fin du run", 5*time.Second)
	if msg := a.soulContinue(); msg != "Le run continue." {
		t.Fatal(msg)
	}
	pb.wait(t, 0, "NOTIFY Soul Link : le run continue", 5*time.Second)
	pb.send(`TEAMJ [{"sp":653,"lv":5,"hp":0,"hpmax":20,"name":"Feunnec","ec":21,"met":8},{"sp":1,"hp":0,"hpmax":10,"name":"Echange","ec":29,"met":12,"ht":true}]`)
	time.Sleep(500 * time.Millisecond)
	if r := soullink.Build(a.client.Journal.All()); r.Runs[r.Last].Over {
		t.Fatal("fin du run annoncée deux fois pour la même équipe")
	}
	if w := win.String(); !strings.Contains(w, `@soullink {"actif":true,"nom":`) || !strings.Contains(w, `"termine":true`) {
		t.Fatalf("état du run pour la fenêtre absent : %.400s", w)
	}
}

// lockedBuf : journal d'un joueur lu par le test pendant qu'il écrit.
type lockedBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// waitTeams attend que chaque joueur ait reçu son équipe de son plugin.
func waitTeams(t *testing.T, ps ...*Player) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for _, p := range ps {
		for {
			p.mu.Lock()
			// À plusieurs : chacun doit aussi connaître l'équipe de l'autre (CI lente du 02/12 : le run
			// créé chez Léa avant l'arrivée de l'équipe de Tom ne liait pas son Feunnec).
			ok := p.myTeam != nil && (len(ps) < 2 || p.friendMons != nil)
			p.mu.Unlock()
			if ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("équipe de %s jamais reçue", p.Name)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	time.Sleep(100 * time.Millisecond)
}

// Tirage figé (01/12) : un run aléatoire note la version du tirage à sa création et les deux joueurs
// la reçoivent telle quelle (un kit plus récent refait donc le même tirage).
func TestRandomRunKeepsAlgo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, err := journal.Open(filepath.Join(t.TempDir(), "hub.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer hj.Close()
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	type call struct {
		seed uint64
		opts string
		algo int
	}
	got := make(chan call, 8)
	hook := func(seed uint64, opts string, algo int) (bool, error) {
		got <- call{seed, opts, algo}
		return false, nil
	}
	a := &Player{Name: "Lea", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir(), Randomize: hook}
	b := &Player{Name: "Tom", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir(), Randomize: hook}
	// Tirage en place : celui du run chez Léa, un tirage posé à la main chez Tom (connu une fois le run tiré).
	var runSeed atomic.Uint64
	removed := make(chan string, 4)
	a.RandomInstalled = func() uint64 { return runSeed.Load() }
	b.RandomInstalled = func() uint64 { return 12345 }
	for _, pl := range []*Player{a, b} {
		name := pl.Name
		pl.Unrandomize = func() (bool, error) { removed <- name; return true, nil }
	}
	go a.Run(ctx)
	go b.Run(ctx)
	dialPlugin(t, a.BridgeAddr)
	dialPlugin(t, b.BridgeAddr)
	for !a.connected() || !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	if len(removed) != 0 {
		t.Fatal("tirage retiré sans run arrêté")
	}
	a.command("soullink nouveau aleatoire stade dresseurs")
	var seen []call
	for len(seen) < 2 {
		select {
		case c := <-got:
			seen = append(seen, c)
		case <-ctx.Done():
			t.Fatalf("tirage demandé %d fois seulement : %v", len(seen), seen)
		}
	}
	for _, c := range seen {
		if c != seen[0] || c.seed == 0 || c.opts != "stade,dresseurs" || c.algo != randomizer.Algo {
			t.Fatalf("tirages : %+v", seen)
		}
	}

	// Run arrêté (pour remettre à zéro avant de jouer avec quelqu'un d'autre) : le tirage du run est
	// retiré ; un tirage posé à la main (autre graine) n'est jamais touché.
	runSeed.Store(seen[0].seed)
	a.command("soullink arreter")
	select {
	case who := <-removed:
		if who != "Lea" {
			t.Fatalf("tirage retiré chez %s", who)
		}
	case <-ctx.Done():
		t.Fatal("tirage du run laissé après l'arrêt")
	}
	time.Sleep(500 * time.Millisecond)
	if len(removed) != 0 {
		t.Fatal("tirage posé à la main retiré")
	}
}

// Pokémon qui suit caché depuis le menu Coop du jeu : réglage gardé, envoyé au pilote, et renvoyé à
// tout client local qui se (re)connecte.
func TestFollowerToggle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, err := journal.Open(filepath.Join(t.TempDir(), "hub.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer hj.Close()
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := &Player{Name: "Lea", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: dir}
	go a.Run(ctx)
	pl := dialPlugin(t, a.BridgeAddr)
	i := pl.wait(t, 0, "FOLLOW 1", 5*time.Second) // par défaut : montré
	pl.send("FOLLOWTOGGLE")
	i = pl.wait(t, i+1, "FOLLOW 0", 5*time.Second)
	if !FollowerHidden(dir) {
		t.Fatal("réglage non enregistré")
	}
	pilot := dialPlugin(t, a.BridgeAddr) // pilote relancé : il reçoit le réglage
	pilot.wait(t, 0, "FOLLOW 0", 5*time.Second)
	a.command("suiveur montrer")
	pl.wait(t, i+1, "FOLLOW 1", 5*time.Second)
	if FollowerHidden(dir) {
		t.Fatal("montré de nouveau : réglage resté caché")
	}
	// « aucun » : le sien caché et aucun Pokémon qui suit d'ami (GHOSTFOL 0 0), même pour un pilote relancé.
	a.command("suiveur aucun")
	i = pl.wait(t, i+1, "FOLLOW 0", 5*time.Second)
	pl.wait(t, 0, "GHOSTFOL 0 0", 5*time.Second)
	if FollowerMode(dir) != "aucun" || !NoFollowers(dir) || !FollowerHidden(dir) {
		t.Fatalf("aucun : mode %q", FollowerMode(dir))
	}
	a.command("suiveur montrer")
	pl.wait(t, i+1, "FOLLOW 1", 5*time.Second)
	if FollowerMode(dir) != "tous" || a.noFollowers() {
		t.Fatalf("tous : mode %q", FollowerMode(dir))
	}
}

// Pokémon qui suit de l'ami : sa tête d'équipe valide va au pilote (GHOSTFOL), et plus rien quand
// l'ami cache le sien.
func TestFriendFollower(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, err := journal.Open(filepath.Join(t.TempDir(), "hub.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer hj.Close()
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := &Player{Name: "Lea", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	b := &Player{Name: "Tom", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	go a.Run(ctx)
	go b.Run(ctx)
	pa, pb := dialPlugin(t, a.BridgeAddr), dialPlugin(t, b.BridgeAddr)
	for !a.connected() || !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	// Tête d'équipe K.O. : c'est le suivant qui suit (forme comprise).
	pa.send(`TEAMJ [{"sp":650,"lv":5,"hp":0,"hpmax":20,"name":"Marisson","ec":11,"met":8},{"sp":666,"form":3,"lv":5,"hp":9,"hpmax":9,"name":"Prismillon","ec":12,"met":8}]`)
	i := pb.wait(t, 0, "GHOSTFOL 666 3", 5*time.Second)
	pa.send("FOLLOWTOGGLE") // Léa cache le sien : chez Tom aussi
	i = pb.wait(t, i+1, "GHOSTFOL 0 0", 5*time.Second)
	a.command("suiveur montrer")
	pb.wait(t, i+1, "GHOSTFOL 666 3", 5*time.Second)
}

// À trois : chez Tom, seul l'ami affiché (Léa, arrivée la première) pilote le personnage de l'ami ; les
// positions de Zoé ne le font plus sauter. Léa partie, Zoé prend sa place avec son apparence et sa
// dernière position.
func TestThreePlayersOneFriendShown(t *testing.T) {
	t.Setenv("COOP_MESSAGES", "tous") // « Zoe a rejoint » affiché en jeu
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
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
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name string) *Player {
		return &Player{Name: name, URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	}
	a, b, c := mk("Lea"), mk("Tom"), mk("Zoe")
	actx, acancel := context.WithCancel(ctx)
	go a.Run(actx)
	pa := dialPlugin(t, a.BridgeAddr)
	for !a.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	go b.Run(ctx)
	pb := dialPlugin(t, b.BridgeAddr)
	for !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	go c.Run(ctx)
	pc := dialPlugin(t, c.BridgeAddr)
	for !c.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	pb.wait(t, 0, "NOTIFY Zoe a rejoint", 5*time.Second)

	pa.send("LOOK 1 1 -")
	pc.send("LOOK 2 1 -")
	pa.send("POS 12 100.00 0.00 200.00 0.0000 2")
	pc.send("POS 12 900.00 0.00 900.00 0.0000 2")
	pb.wait(t, 0, "GHOST 12 100.00", 5*time.Second)
	pb.wait(t, 0, "GHOSTLOOK 1", 5*time.Second)
	for k := 0; k < 5; k++ { // Zoé bouge encore : toujours rien chez Tom
		pc.send(fmt.Sprintf("POS 12 9%d0.00 0.00 900.00 0.0000 4", k))
		pa.send("POS 12 101.00 0.00 200.00 0.0000 4")
		time.Sleep(50 * time.Millisecond)
	}
	pb.wait(t, 0, "GHOST 12 101.00", 5*time.Second)
	for i := 0; i < pb.n(); i++ {
		if l := pb.line(i); strings.HasPrefix(l, "GHOST 12 9") || strings.HasPrefix(l, "GHOSTLOOK 2") {
			t.Fatalf("état de Zoé donné au personnage de Léa : %q", l)
		}
	}

	// Léa s'en va : Zoé devient l'ami affiché chez Tom, avec sa dernière position et son apparence.
	k := pb.n()
	acancel()
	pb.wait(t, k, "NOTIFY Lea est parti", 10*time.Second)
	pb.wait(t, k, "GHOSTLOOK 2", 5*time.Second)
	pb.wait(t, k, "GHOST 12 940.00", 5*time.Second)
	pc.send("POS 12 950.00 0.00 900.00 0.0000 4")
	pb.wait(t, k, "GHOST 12 950.00", 5*time.Second)
}

// À trois avec les pilotes en plus : chez Tom, Zoé a son propre pilote (ami 2), qui reçoit son
// apparence, son suiveur et ses positions, jamais celles de Léa. Léa partie, Zoé passe au pilote
// principal et disparaît du pilote en plus.
func TestThreePlayersExtraPilot(t *testing.T) {
	t.Setenv("COOP_MESSAGES", "tous") // « Zoe a rejoint » affiché en jeu
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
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
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name string) *Player {
		return &Player{Name: name, URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	}
	a, b, c := mk("Lea"), mk("Tom"), mk("Zoe")
	extra := make(chan *fakePlugin, 4)
	var friends []int
	var fmu sync.Mutex
	b.ExtraPilot = func(ctx context.Context, k int, link string) {
		fmu.Lock()
		friends = append(friends, k)
		fmu.Unlock()
		extra <- dialPlugin(t, link) // le pilote de l'ami k se relie
	}
	actx, acancel := context.WithCancel(ctx)
	go a.Run(actx)
	pa := dialPlugin(t, a.BridgeAddr)
	for !a.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	go b.Run(ctx)
	pb := dialPlugin(t, b.BridgeAddr)
	for !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	go c.Run(ctx)
	pc := dialPlugin(t, c.BridgeAddr)
	for !c.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	pb.wait(t, 0, "NOTIFY Zoe a rejoint", 5*time.Second)

	pa.send("LOOK 1 1 -")
	pc.send("LOOK 2 1 -")
	pc.send(`TEAMJ [{"sp":656,"lv":12,"hp":30,"hpmax":34,"name":"Grenousse","ec":7}]`)
	pa.send("POS 12 100.00 0.00 200.00 0.0000 2")
	pc.send("POS 12 900.00 0.00 900.00 0.0000 2")
	var px *fakePlugin
	select {
	case px = <-extra:
	case <-time.After(5 * time.Second):
		t.Fatal("pilote de Zoé jamais lancé")
	}
	px.wait(t, 0, "GHOSTLOOK 2", 5*time.Second)
	px.wait(t, 0, "GHOSTFOL 656 0", 5*time.Second)
	pc.send("POS 12 910.00 0.00 900.00 0.0000 4")
	px.wait(t, 0, "GHOST 12 910.00", 5*time.Second)
	pb.wait(t, 0, "GHOST 12 100.00", 5*time.Second)
	for i := 0; i < px.n(); i++ {
		if l := px.line(i); strings.HasPrefix(l, "GHOST 12 1") || strings.HasPrefix(l, "GHOSTLOOK 1") {
			t.Fatalf("état de Léa envoyé au pilote de Zoé : %q", l)
		}
	}
	fmu.Lock()
	if len(friends) != 1 || friends[0] != 1 {
		t.Fatalf("pilotes lancés : %v (attendu un seul, ami 1)", friends)
	}
	fmu.Unlock()

	// Devant Zoé (son pilote le dit) : menu A à son nom et avec son équipe ; puis retour à Léa.
	pa.send(`TEAMJ [{"sp":653,"lv":9,"hp":20,"hpmax":25,"name":"Feunnec","ec":3}]`)
	pb.wait(t, 0, "FMON 0 Feunnec", 5*time.Second)
	k0 := pb.n()
	px.send("NEAR 1")
	j := pb.wait(t, k0, "NEAR 1 Zoe", 5*time.Second)
	if g := pb.wait(t, k0, "FMON 0 Grenousse", 2*time.Second); g > j {
		t.Fatal("équipe de Zoé envoyée après NEAR")
	}
	k1 := pb.n()
	px.send("NEAR 0")
	pb.wait(t, k1, "NEAR 0", 5*time.Second)
	pb.wait(t, k1, "FMON 0 Feunnec", 2*time.Second)

	// Léa partie : Zoé passe au pilote principal, le pilote en plus la retire.
	k, kx := pb.n(), px.n()
	acancel()
	px.wait(t, kx, "GHOST -", 10*time.Second)
	pb.wait(t, k, "GHOSTLOOK 2", 5*time.Second)
	pc.send("POS 12 950.00 0.00 900.00 0.0000 4")
	pb.wait(t, k, "GHOST 12 950.00", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	for i := kx; i < px.n(); i++ {
		if strings.HasPrefix(px.line(i), "GHOST 12 950") {
			t.Fatal("Zoé encore envoyée au pilote en plus")
		}
	}
}

// Soul Link exporté dans un fichier, arrêté (pour jouer avec quelqu'un d'autre), puis repris depuis le
// fichier : le même run revient chez les deux, liens compris.
func TestSoulLinkExportImport(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	zones.SetForTest(nil, []string{"", "", "", "", "", "", "", "", "Bourg Croquis"}, nil)
	defer zones.SetForTest(nil, nil, nil)
	hj, err := journal.Open(filepath.Join(t.TempDir(), "hub.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer hj.Close()
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := &Player{Name: "Lea", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	b := &Player{Name: "Tom", URL: "ws://" + haddr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	go a.Run(ctx)
	go b.Run(ctx)
	pa, pb := dialPlugin(t, a.BridgeAddr), dialPlugin(t, b.BridgeAddr)
	for !a.connected() || !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	pa.send(`TEAMJ [{"sp":650,"lv":5,"hp":20,"hpmax":20,"name":"Marisson","ec":11,"met":8}]`)
	pb.send(`TEAMJ [{"sp":653,"lv":5,"hp":20,"hpmax":20,"name":"Feunnec","ec":21,"met":8}]`)
	waitTeams(t, a, b)
	a.command("soullink nouveau")
	pb.wait(t, 0, "SLL 1 Gift : Bourg Croquis : vivant | Lea Marisson, Moi Feunnec", 5*time.Second)

	file := filepath.Join(t.TempDir(), "Mon Run")
	a.command("SoulLink exporter " + file)
	var f soulFile
	if raw, err := os.ReadFile(file + ".json"); err != nil || json.Unmarshal(raw, &f) != nil {
		t.Fatalf("fichier exporté illisible : %v", err)
	}
	if f.Format != soulFileFormat || len(f.Events) < 3 || f.Players[b.client.Hello.PeerID] != "Tom" || !strings.Contains(f.Resume, "Marisson") {
		t.Fatalf("export : %+v", f)
	}
	txt, err := os.ReadFile(file + ".txt") // résumé lisible à côté
	if err != nil || !strings.Contains(string(txt), "Joueurs : Lea et Tom") || !strings.Contains(string(txt), "Gift : Bourg Croquis : vivant") ||
		!strings.Contains(string(txt), "  Tom : Feunnec") {
		t.Fatalf("résumé lisible : %v\n%s", err, txt)
	}

	k := pb.n()
	a.command("soullink arreter")
	pb.wait(t, k, "SLL 0 Aucun run", 5*time.Second)

	k, ka := pb.n(), pa.n()
	b.command("soullink importer " + file + ".json") // l'un ou l'autre peut le reprendre
	pb.wait(t, k, "SLL 1 Gift : Bourg Croquis : vivant | Lea Marisson, Moi Feunnec", 5*time.Second)
	pa.wait(t, ka, "SLL 1 Gift : Bourg Croquis : vivant | Moi Marisson, Tom Feunnec", 5*time.Second)

	// Fichier d'un run dont on ne fait pas partie : refusé, rien ne change.
	f.Events = []proto.Event{{Origin: "x", N: 1, Kind: soullink.KindRun, At: 1, Data: json.RawMessage(`{"run":"autre","players":["x","y"]}`)}}
	raw, _ := json.Marshal(f)
	other := filepath.Join(t.TempDir(), "autre.json")
	os.WriteFile(other, raw, 0o644)
	if _, err := b.soulImport(other); err == nil {
		t.Fatal("run d'autres joueurs repris")
	}
}

// Niveaux des messages en jeu : par défaut aucun (tout dans la fenêtre), « jeu » : Soul Link et
// discussion, « tous » ajoute les connexions et réglages.
func TestMessageLevel(t *testing.T) {
	for _, c := range []struct{ env, want string }{{"", "aucun"}, {"tous", "tous"}, {"jeu", "jeu"}, {"x", "aucun"}} {
		t.Setenv("COOP_MESSAGES", c.env)
		if got := messageLevel(); got != c.want {
			t.Fatalf("COOP_MESSAGES=%q : %q, attendu %q", c.env, got, c.want)
		}
	}
}

func TestPastFirstBall(t *testing.T) {
	run := &soullink.Run{Links: map[uint16]*soullink.Link{8: {Mons: map[string]*soullink.Mon{}, Missed: map[string]bool{}}}}
	if pastFirstBall(run, "a", 1) {
		t.Fatal("starter seul, rien noté : avant le tuto de capture")
	}
	run.Links[8].Mons["a"] = &soullink.Mon{Name: "starter"}
	if pastFirstBall(run, "a", 1) {
		t.Fatal("starter lié : pas une preuve du tuto")
	}
	if !pastFirstBall(run, "a", 2) {
		t.Fatal("deux Pokémon : tuto passé")
	}
	run.Links[8].Missed["a"] = true
	if !pastFirstBall(run, "a", 1) || pastFirstBall(run, "b", 1) {
		t.Fatal("rencontre ratée de a : tuto passé pour a seulement")
	}
}
