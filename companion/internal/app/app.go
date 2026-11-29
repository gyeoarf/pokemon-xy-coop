// Package app : relie le plugin (bridge), le réseau (peer) et, chez l'hôte, le serveur (hub).
package app

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/bridge"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/peer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/zones"
)

var AppVersion = "0.5.0"

// DataDir : dossier des données du compagnon (identifiant, journal).
func DataDir() string {
	if d := os.Getenv("COOP_DATA_DIR"); d != "" { // deux compagnons sur une même machine (tests)
		os.MkdirAll(d, 0o755)
		return d
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	d = filepath.Join(d, "pokemon-xy-coop")
	os.MkdirAll(d, 0o755)
	return d
}

// PeerID : identifiant stable du joueur, créé au premier lancement.
func PeerID() string { return peerIDIn(DataDir()) }

func peerIDIn(dir string) string {
	p := filepath.Join(dir, "peer_id.txt")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) >= 8 {
		return strings.TrimSpace(string(b))
	}
	buf := make([]byte, 8)
	rand.Read(buf)
	id := hex.EncodeToString(buf)
	os.WriteFile(p, []byte(id+"\n"), 0o644)
	return id
}

type Player struct {
	Name       string
	URL        string
	UseBridge  bool
	BridgeAddr string // défaut 127.0.0.1:47810
	Log        *log.Logger
	Dir        string // dossier de données (défaut DataDir()), pour plusieurs joueurs dans un même processus

	client             *peer.Client
	br                 *bridge.Bridge
	mu                 sync.Mutex
	names              map[string]string
	friend             string // peer_id de l'ami (le premier autre joueur)
	myZone, friendZone int    // zone courante de chacun, -1 = inconnue
	friendTeam         string // équipe de l'ami, déjà mise en texte
	rtt                time.Duration
	game               string
}

func (p *Player) nameOf(id string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n, ok := p.names[id]; ok && n != "" {
		return n
	}
	if len(id) > 6 {
		return id[:6]
	}
	return id
}

func (p *Player) status() {
	if p.br == nil {
		return
	}
	p.mu.Lock()
	friend, rtt := p.friend, p.rtt
	myZone, friendZone := p.myZone, p.friendZone
	friendTeam := p.friendTeam
	p.mu.Unlock()
	if !p.client.Connected() {
		p.br.Send("TOP Hors ligne : reconnexion...")
		return
	}
	if friend == "" {
		p.br.Send("TOP En ligne, en attente de l'ami")
	} else {
		switch {
		case friendZone < 0:
			p.br.Send("TOP " + p.nameOf(friend) + " : en ligne")
		case friendZone == myZone:
			p.br.Send("TOP " + p.nameOf(friend) + " : sur la meme carte")
		default: // pas sur la même carte : on dit où il est
			p.br.Send("TOP " + p.nameOf(friend) + " : " + zones.Name(uint16(friendZone)))
		}
	}
	if friend != "" && friendTeam != "" {
		p.br.Send("BOT " + p.nameOf(friend) + " : " + friendTeam)
	} else {
		p.br.Send(fmt.Sprintf("BOT Réseau : %d ms aller-retour vers l'hôte", rtt.Milliseconds()))
	}
}

func (p *Player) Run(ctx context.Context) error {
	dir := p.Dir
	if dir == "" {
		dir = DataDir()
	}
	j, err := journal.Open(filepath.Join(dir, "journal.jsonl"))
	if err != nil {
		return err
	}
	defer j.Close()
	p.names = map[string]string{}
	p.myZone, p.friendZone = -1, -1
	id := peerIDIn(dir)
	p.client = &peer.Client{URL: p.URL, Journal: j, Log: p.Log,
		Hello: proto.Hello{App: "coop/" + AppVersion, PeerID: id, Name: p.Name}}

	if p.UseBridge {
		p.br = &bridge.Bridge{Log: p.Log}
		p.br.OnHello = func(h bridge.PluginHello) {
			p.mu.Lock()
			p.game = h.Game()
			p.mu.Unlock()
			p.client.Hello.Game = h.Game() // pris en compte à la prochaine (re)connexion
			p.client.Hello.GameVer = h.GameVer
			p.br.Send("NOTIFY Compagnon connecte")
			p.status()
		}
		p.br.OnLine = func(cmd string, args []string) {
			switch cmd {
			case "TOUCH":
				if len(args) >= 2 {
					var x, y int
					fmt.Sscan(args[0], &x)
					fmt.Sscan(args[1], &y)
					p.client.SendState(proto.State{Touch: &[2]int{x, y}})
				}
			case "TOUCHUP":
				p.client.SendState(proto.State{TouchUp: true})
			case "NEAR": // NEAR 1|0 : le joueur est devant l'ami (pilote -> plugin, relayé tel quel)
				if len(args) >= 1 {
					p.br.Send("NEAR " + args[0])
				}
			case "TEAM": // TEAM <n> <espèce>,<niveau>,<pv>,<pvmax>,<statut>,<objet>,<nom> ...
				team := []proto.TeamMon{}
				for i, a := range args {
					f := strings.SplitN(a, ",", 7)
					if i == 0 || len(f) < 7 {
						continue
					}
					var m proto.TeamMon
					fmt.Sscan(f[0], &m.Species)
					fmt.Sscan(f[1], &m.Level)
					fmt.Sscan(f[2], &m.HP)
					fmt.Sscan(f[3], &m.HPMax)
					fmt.Sscan(f[4], &m.Status)
					fmt.Sscan(f[5], &m.Item)
					m.Name = strings.ReplaceAll(f[6], "_", " ")
					team = append(team, m)
				}
				p.client.SendState(proto.State{Team: team})
			case "POS": // POS <zone> <x> <y> <z> <dir radians> <anim>
				if len(args) >= 6 {
					var zone, anim uint16
					var pos [3]float32
					var dir float32
					fmt.Sscan(args[0], &zone)
					fmt.Sscan(args[1], &pos[0])
					fmt.Sscan(args[2], &pos[1])
					fmt.Sscan(args[3], &pos[2])
					fmt.Sscan(args[4], &dir)
					fmt.Sscan(args[5], &anim)
					p.client.SendState(proto.State{Zone: &zone, Pos: &pos, Dir: &dir, Anim: &anim})
					p.mu.Lock()
					changed := p.myZone != int(zone)
					p.myZone = int(zone)
					p.mu.Unlock()
					if changed {
						p.status()
					}
				}
			}
		}
		if p.BridgeAddr == "" {
			p.BridgeAddr = bridge.DefaultAddr
		}
		if err := p.br.Listen(ctx, p.BridgeAddr); err != nil {
			return err
		}
		p.Log.Printf("en attente du plugin sur %s (lancez le jeu dans Azahar)", p.BridgeAddr)
	}

	cb := &p.client.CB
	cb.OnConnected = func(w proto.Welcome) {
		p.mu.Lock()
		for _, pi := range w.Peers {
			p.names[pi.PeerID] = pi.Name
			if pi.PeerID != id && p.friend == "" {
				p.friend = pi.PeerID
			}
		}
		p.mu.Unlock()
		p.Log.Printf("connecté (%d joueur(s) déjà là)", len(w.Peers)-1)
		p.status()
	}
	cb.OnDisconnected = func(err error) {
		p.Log.Printf("déconnecté : %v (nouvelle tentative...)", err)
		p.status()
	}
	cb.OnReject = func(r proto.Reject) { p.Log.Printf("REFUSÉ par l'hôte : %s", r.Message) }
	cb.OnPeerJoin = func(pi proto.PeerInfo) {
		p.mu.Lock()
		p.names[pi.PeerID] = pi.Name
		if p.friend == "" {
			p.friend = pi.PeerID
		}
		p.mu.Unlock()
		p.Log.Printf("%s a rejoint la partie (jeu %s)", pi.Name, pi.Game)
		if p.br != nil {
			p.br.Send("NOTIFY " + pi.Name + " a rejoint la partie")
		}
		p.status()
	}
	cb.OnPeerLeave = func(pi proto.PeerInfo) {
		p.Log.Printf("%s a quitté la partie", pi.Name)
		p.mu.Lock()
		if p.friend == pi.PeerID {
			p.friend = ""
			p.friendZone = -1
			p.friendTeam = ""
		}
		p.mu.Unlock()
		if p.br != nil {
			p.br.Send("MARK -")
			p.br.Send("GHOST -")
			p.br.Send("NOTIFY " + pi.Name + " est parti")
		}
		p.status()
	}
	var lastStatus time.Time
	cb.OnRTT = func(d time.Duration) {
		p.mu.Lock()
		p.rtt = d
		p.mu.Unlock()
		if time.Since(lastStatus) > 2*time.Second {
			lastStatus = time.Now()
			p.status()
		}
	}
	cb.OnState = func(from string, s proto.State) {
		if p.br == nil {
			return
		}
		if s.Team != nil {
			line := ""
			for _, m := range s.Team {
				if line != "" {
					line += " | "
				}
				line += fmt.Sprintf("%s N%d %d/%d", m.Name, m.Level, m.HP, m.HPMax)
				if m.HP == 0 {
					line += " KO"
				}
			}
			p.mu.Lock()
			changed := p.friendTeam != line
			p.friendTeam = line
			p.mu.Unlock()
			if changed {
				p.status()
			}
		}
		if s.Zone != nil {
			p.mu.Lock()
			changed := p.friendZone != int(*s.Zone)
			p.friendZone = int(*s.Zone)
			p.mu.Unlock()
			if changed {
				p.status()
			}
		}
		if s.Zone != nil && s.Pos != nil {
			var dir float32
			var anim uint16
			if s.Dir != nil {
				dir = *s.Dir
			}
			if s.Anim != nil {
				anim = *s.Anim
			}
			p.br.Send(fmt.Sprintf("GHOST %d %.2f %.2f %.2f %.4f %d", *s.Zone, s.Pos[0], s.Pos[1], s.Pos[2], dir, anim))
		}
		if s.Touch != nil {
			p.br.Send(fmt.Sprintf("MARK %d %d %s", s.Touch[0], s.Touch[1], p.nameOf(from)))
		} else if s.TouchUp {
			p.br.Send("MARK -")
		}
	}
	cb.OnEvent = func(ev proto.Event) {
		if ev.Kind == "chat" {
			var c proto.Chat
			json.Unmarshal(ev.Data, &c)
			p.Log.Printf("[%s] %s", p.nameOf(ev.Origin), c.Text)
			if p.br != nil {
				p.br.Send("NOTIFY " + p.nameOf(ev.Origin) + " : " + c.Text)
			}
		}
	}

	go p.client.Run(ctx)

	// Discussion depuis la console : chaque ligne tapée est envoyée à l'ami.
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			text := strings.TrimSpace(sc.Text())
			if text == "" {
				continue
			}
			p.client.Emit("chat", proto.Chat{Text: text})
			if p.br != nil {
				p.br.Send("NOTIFY Moi : " + text)
			}
		}
	}()

	<-ctx.Done()
	return nil
}
