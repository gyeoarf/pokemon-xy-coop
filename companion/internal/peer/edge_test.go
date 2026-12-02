package peer

// Cas limites de connexion, sans jeu ni émulateur : un hôte (hub) et des joueurs (Client)
// reliés par un faux réseau (faultProxy) qui peut couper net, avaler les données sans rien
// fermer (Wi-Fi perdu, box qui redémarre, tunnel figé) ou ajouter de la latence.

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// faultProxy : relais TCP entre un joueur et l'hôte, avec pannes à la demande.
type faultProxy struct {
	target string
	ln     net.Listener
	black  atomic.Bool  // avale tout, sans fermer (connexion « à moitié morte »)
	delay  atomic.Int64 // latence ajoutée à chaque paquet, en ns, dans chaque sens
	mu     sync.Mutex
	conns  []net.Conn
}

func newFaultProxy(t *testing.T, target string) *faultProxy {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &faultProxy{target: target, ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if p.black.Load() { // réseau coupé : rien ne répond (mais on n'est pas refusé)
				p.track(c)
				go io.Copy(io.Discard, c)
				continue
			}
			s, err := net.Dial("tcp", p.target)
			if err != nil {
				c.Close()
				continue
			}
			p.track(c, s)
			go p.pipe(c, s)
			go p.pipe(s, c)
		}
	}()
	t.Cleanup(func() { ln.Close(); p.cut() })
	return p
}

func (p *faultProxy) track(cs ...net.Conn) {
	p.mu.Lock()
	p.conns = append(p.conns, cs...)
	p.mu.Unlock()
}

func (p *faultProxy) pipe(dst, src net.Conn) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 && !p.black.Load() {
			if d := p.delay.Load(); d > 0 {
				time.Sleep(time.Duration(d))
			}
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			if !p.black.Load() { // coupure silencieuse : l'autre bout ne voit pas la fermeture
				dst.Close()
			}
			return
		}
	}
}

// cut ferme net toutes les connexions en cours (l'hôte ou le tunnel tombe).
func (p *faultProxy) cut() {
	p.mu.Lock()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
	p.mu.Unlock()
}

func (p *faultProxy) url() string { return "ws://" + p.ln.Addr().String() + "/ws" }

var quietLog = log.New(io.Discard, "", 0)

func startHub(t *testing.T, ctx context.Context, addr string, j *journal.Journal) (*hub.Hub, string) {
	if j == nil {
		j, _ = journal.Open("")
	}
	h := hub.New("host", j, quietLog)
	a, err := h.Listen(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	return h, a
}

type watched struct {
	*Client
	joins, leaves, events, rejects atomic.Int32
	present                        sync.Map // peer_id -> true
}

func newPlayer(url, id, name string) *watched {
	j, _ := journal.Open("")
	w := &watched{Client: &Client{URL: url, Journal: j, Log: quietLog, Hello: proto.Hello{PeerID: id, Name: name}}}
	w.CB.OnConnected = func(wl proto.Welcome) {
		for _, p := range wl.Peers {
			if p.PeerID != id {
				w.present.Store(p.PeerID, true)
			}
		}
	}
	w.CB.OnPeerJoin = func(p proto.PeerInfo) { w.joins.Add(1); w.present.Store(p.PeerID, true) }
	w.CB.OnPeerLeave = func(p proto.PeerInfo) { w.leaves.Add(1); w.present.Delete(p.PeerID) }
	w.CB.OnEvent = func(proto.Event) { w.events.Add(1) }
	w.CB.OnReject = func(proto.Reject) { w.rejects.Add(1) }
	return w
}

func (w *watched) sees(id string) bool { _, ok := w.present.Load(id); return ok }

func waitUntil(t *testing.T, d time.Duration, what string, cond func() bool) time.Duration {
	t.Helper()
	start := time.Now()
	for !cond() {
		if time.Since(start) > d {
			t.Fatalf("après %s : %s", d, what)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return time.Since(start)
}

// Wi-Fi de l'invité perdu sans que rien ne se ferme : l'invité doit le voir et se reconnecter,
// l'hôte et les autres doivent le voir partir, puis revenir quand le réseau revient.
func TestSilentNetworkLoss(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, addr := startHub(t, ctx, "127.0.0.1:0", nil)
	px := newFaultProxy(t, addr)
	a := newPlayer("ws://"+addr+"/ws", "A", "Hote")
	b := newPlayer(px.url(), "B", "Ami")
	go a.Run(ctx)
	go b.Run(ctx)
	waitUntil(t, 5*time.Second, "A voit B", func() bool { return a.sees("B") && b.Connected() })

	px.black.Store(true)
	d := waitUntil(t, 20*time.Second, "B voit qu'il est coupé", func() bool { return !b.Connected() })
	t.Logf("coupure vue par l'invité en %s", d.Round(100*time.Millisecond))
	d = waitUntil(t, 20*time.Second, "A voit B partir", func() bool { return !a.sees("B") })
	t.Logf("départ vu par l'hôte en %s", d.Round(100*time.Millisecond))

	b.Emit("chat", proto.Chat{Text: "pendant la coupure"})
	px.black.Store(false)
	d = waitUntil(t, 20*time.Second, "B revient", func() bool { return b.Connected() && a.sees("B") })
	t.Logf("retour en %s", d.Round(100*time.Millisecond))
	waitUntil(t, 5*time.Second, "A reçoit le message écrit pendant la coupure", func() bool { return a.events.Load() == 1 })
}

// Le tunnel tombe net (connexion fermée) puis revient : retour rapide, rien de perdu ni de doublé.
func TestHardCutsKeepEventsExactlyOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, addr := startHub(t, ctx, "127.0.0.1:0", nil)
	px := newFaultProxy(t, addr)
	a := newPlayer("ws://"+addr+"/ws", "A", "Hote")
	b := newPlayer(px.url(), "B", "Ami")
	go a.Run(ctx)
	go b.Run(ctx)
	waitUntil(t, 5*time.Second, "connectés", func() bool { return a.sees("B") && b.Connected() })

	const n = 200
	go func() {
		for i := 0; i < 6; i++ {
			time.Sleep(150 * time.Millisecond)
			px.cut()
		}
	}()
	for i := 0; i < n; i++ {
		b.Emit("sl_test", map[string]int{"i": i})
		a.Emit("sl_test", map[string]int{"i": i})
		time.Sleep(5 * time.Millisecond)
	}
	waitUntil(t, 40*time.Second, fmt.Sprintf("tous les événements arrivent (A %d, B %d)", a.events.Load(), b.events.Load()), func() bool {
		return a.events.Load() == n && b.events.Load() == n
	})
	time.Sleep(300 * time.Millisecond)
	if a.events.Load() != n || b.events.Load() != n {
		t.Fatalf("doublons : A %d, B %d", a.events.Load(), b.events.Load())
	}
	if a.Journal.Known()["B"] != n || b.Journal.Known()["A"] != n {
		t.Fatalf("journaux incomplets : %v / %v", a.Journal.Known(), b.Journal.Known())
	}
}

// Deux joueurs avec le même peer_id.txt ET le même pseudo (le « Dresseur » par défaut) :
// pas de va-et-vient sans fin, l'un des deux est refusé avec la marche à suivre.
func TestSameIDSameNameDoesNotFlap(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, addr := startHub(t, ctx, "127.0.0.1:0", nil)
	url := "ws://" + addr + "/ws"
	host := newPlayer(url, "H", "Hote")
	a := newPlayer(url, "Z", "Dresseur")
	b := newPlayer(url, "Z", "Dresseur")
	go host.Run(ctx)
	go a.Run(ctx)
	waitUntil(t, 5*time.Second, "A connecté", a.Connected)
	go b.Run(ctx)
	time.Sleep(6 * time.Second)
	if a.Reconnects.Load() != 0 || host.leaves.Load() != 0 {
		t.Fatalf("le joueur déjà là est chassé : %d reconnexions, %d départs vus par l'hôte", a.Reconnects.Load(), host.leaves.Load())
	}
	if b.rejects.Load() == 0 || b.Connected() {
		t.Fatal("le second n'a pas été prévenu")
	}
}

// Un joueur dont le compagnon a planté revient (nouveau processus, même peer_id, même pseudo)
// alors que l'hôte n'a pas encore vu l'ancienne connexion mourir : il doit être accepté.
func TestRelaunchAfterCrashIsAccepted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, addr := startHub(t, ctx, "127.0.0.1:0", nil)
	px := newFaultProxy(t, addr)
	host := newPlayer("ws://"+addr+"/ws", "H", "Hote")
	go host.Run(ctx)
	old := newPlayer(px.url(), "Z", "Dresseur")
	octx, ocancel := context.WithCancel(ctx)
	go old.Run(octx)
	waitUntil(t, 5*time.Second, "connecté", func() bool { return host.sees("Z") })
	px.black.Store(true) // la machine gèle : l'ancienne connexion reste ouverte côté hôte
	ocancel()
	time.Sleep(200 * time.Millisecond)
	px.black.Store(false)
	again := newPlayer(px.url(), "Z", "Dresseur")
	go again.Run(ctx)
	waitUntil(t, 20*time.Second, "le joueur relancé est accepté", again.Connected)
}

// Un 5e joueur est refusé (partie pleine) sans faire partir personne ; il entre dès qu'une place se libère.
func TestFifthPlayer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, addr := startHub(t, ctx, "127.0.0.1:0", nil)
	url := "ws://" + addr + "/ws"
	var ps []*watched
	cancels := map[string]context.CancelFunc{}
	for i := 1; i <= 4; i++ {
		p := newPlayer(url, fmt.Sprintf("P%d", i), fmt.Sprintf("J%d", i))
		c, cc := context.WithCancel(ctx)
		cancels[p.Hello.PeerID] = cc
		go p.Run(c)
		ps = append(ps, p)
	}
	waitUntil(t, 5*time.Second, "4 joueurs", func() bool {
		for _, p := range ps {
			if !p.Connected() {
				return false
			}
		}
		return true
	})
	fifth := newPlayer(url, "P5", "J5")
	go fifth.Run(ctx)
	waitUntil(t, 5*time.Second, "5e refusé", func() bool { return fifth.rejects.Load() > 0 })
	for _, p := range ps {
		if !p.Connected() || p.leaves.Load() != 0 {
			t.Fatalf("%s a été dérangé par le 5e", p.Hello.Name)
		}
	}
	cancels["P4"]()
	waitUntil(t, 20*time.Second, "le 5e entre quand une place se libère", fifth.Connected)
}

// L'hôte ferme et relance (même adresse, journal sur disque) : les invités reviennent seuls,
// le Soul Link (journal) est entier, et ce qui a été joué pendant l'absence est échangé.
func TestHostRestartKeepsJournal(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	hj, _ := journal.Open(filepath.Join(dir, "hub.jsonl"))
	hctx, hcancel := context.WithCancel(ctx)
	_, addr := startHub(t, hctx, "127.0.0.1:0", hj)
	url := "ws://" + addr + "/ws"
	a := newPlayer(url, "A", "Hote")
	b := newPlayer(url, "B", "Ami")
	go a.Run(ctx)
	go b.Run(ctx)
	waitUntil(t, 5*time.Second, "connectés", func() bool { return a.sees("B") && b.sees("A") })
	a.Emit("sl_run", map[string]int{"x": 1})
	waitUntil(t, 5*time.Second, "B reçoit", func() bool { return b.events.Load() == 1 })

	hcancel()
	hj.Close()
	waitUntil(t, 5*time.Second, "B voit l'hôte parti", func() bool { return !b.Connected() })
	b.Emit("sl_catch", map[string]int{"x": 2}) // joué pendant l'absence de l'hôte
	hj2, _ := journal.Open(filepath.Join(dir, "hub.jsonl"))
	if hj2.Len() != 1 {
		t.Fatalf("journal de l'hôte relu : %d événements", hj2.Len())
	}
	var err error
	for i := 0; i < 50; i++ { // le port peut mettre un instant à se libérer
		h := hub.New("host", hj2, quietLog)
		if _, err = h.Listen(ctx, addr); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 20*time.Second, "tout le monde revient", func() bool { return a.Connected() && b.Connected() && b.sees("A") && a.sees("B") })
	waitUntil(t, 5*time.Second, "A reçoit la capture faite pendant l'absence", func() bool { return a.events.Load() == 1 })
	if hj2.Len() != 2 {
		t.Fatalf("journal de l'hôte : %d", hj2.Len())
	}
}

// Forte latence (400 ms par sens, comme un Wi-Fi saturé) : la connexion tient.
func TestHighLatencyHolds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, addr := startHub(t, ctx, "127.0.0.1:0", nil)
	px := newFaultProxy(t, addr)
	px.delay.Store(int64(400 * time.Millisecond))
	a := newPlayer("ws://"+addr+"/ws", "A", "Hote")
	b := newPlayer(px.url(), "B", "Ami")
	go a.Run(ctx)
	go b.Run(ctx)
	waitUntil(t, 10*time.Second, "connectés malgré la latence", func() bool { return a.sees("B") && b.Connected() })
	time.Sleep(12 * time.Second)
	if b.Reconnects.Load() != 0 || a.leaves.Load() != 0 {
		t.Fatalf("la latence fait tomber la connexion : %d reconnexions, %d départs", b.Reconnects.Load(), a.leaves.Load())
	}
}

// Un ami arrive en cours de longue partie (journal de 3000 événements) pendant que les autres jouent :
// il reçoit tout sans être coupé en boucle.
func TestLateJoinBigJournal(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, addr := startHub(t, ctx, "127.0.0.1:0", nil)
	url := "ws://" + addr + "/ws"
	a := newPlayer(url, "A", "Hote")
	go a.Run(ctx)
	waitUntil(t, 5*time.Second, "A connecté", a.Connected)
	const n = 3000
	for i := 0; i < n; i++ {
		a.Emit("sl_test", map[string]any{"i": i, "pad": "................................................................................................"})
	}
	stop := make(chan struct{})
	go func() { // A continue de jouer pendant l'arrivée
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if i%50 == 0 { // un message de temps en temps, des positions tout le temps
				a.Emit("chat", proto.Chat{Text: "x"})
			}
			z := uint16(1)
			a.SendState(proto.State{Zone: &z})
			time.Sleep(2 * time.Millisecond)
		}
	}()
	px := newFaultProxy(t, addr)
	px.delay.Store(int64(60 * time.Millisecond)) // tunnel lointain
	b := newPlayer(px.url(), "B", "Ami")
	go b.Run(ctx)
	waitUntil(t, 30*time.Second, fmt.Sprintf("B reçoit le journal (%d)", b.Journal.Len()), func() bool { return b.Journal.Known()["A"] >= n })
	close(stop)
	t.Logf("reconnexions de B : %d", b.Reconnects.Load())
	if b.Reconnects.Load() > 0 {
		t.Fatalf("B coupé %d fois pendant la remise à niveau", b.Reconnects.Load())
	}
}
