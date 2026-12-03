// Package app : relie le plugin (bridge), le réseau (peer) et, chez l'hôte, le serveur (hub).
package app

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azsetup"
	"image"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/bridge"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gametext"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/peer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/soullink"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/trace"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/zones"
)

var AppVersion = "0.9.36"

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
	probeSaid  string    // dernier état du crochet de boucle du plugin écrit dans le journal
	pcalls     pcalls    // appels faits par le plugin (étape 3b)
	started    time.Time // lancement : un run Soul Link plus ancien attend d'être repris (fenêtre)
	Name       string
	URL        string
	UseBridge  bool
	BridgeAddr string // défaut 127.0.0.1:47810
	Log        *log.Logger
	Dir        string // dossier de données (défaut DataDir()), pour plusieurs joueurs dans un même processus
	SoulBlock  bool   // Soul Link : le pilote met à 0 PV les Pokémon d'un lien rompu (expérimental)
	// Randomize : pose les rencontres tirées avec cette graine pour Azahar (vrai si le fichier a changé).
	// Donné par le programme coop, qui connaît le jeu du joueur ; nil = pas de randomiseur.
	Randomize func(seed uint64, opts string, algo int) (bool, error) // algo : version du tirage du run
	// RandomInstalled : graine du tirage en place (0 : jeu normal) ; Unrandomize le retire. Un tirage
	// posé par un run est retiré quand ce run est arrêté (sinon il restait pour le run suivant).
	RandomInstalled func() uint64
	Unrandomize     func() (bool, error)
	QuitOnEOF       bool // s'arrêter quand l'entrée standard se ferme (coop lancé par la fenêtre)
	Window          bool // lancé par la fenêtre Coop XY : état du Soul Link écrit en « @soullink <json> »
	// Guest : joueur qui a rejoint (pas l'organisateur). Seul l'organisateur commence, recommence ou
	// reprend un Soul Link et choisit le hasard (décision du 02/12) ; arrêter reste possible pour chacun.
	Guest bool
	// Icon : clé et icône d'un Pokémon lue dans le jeu du joueur (nil = pas d'icônes, le plugin dessine
	// une pastille). UI : images d'interface du jeu (cartes, barres, pastilles), par nom.
	Icon func(m proto.TeamMon) (string, *image.NRGBA)
	UI   map[string]*image.NRGBA
	// Text : texte rendu avec la police du jeu du joueur (nil = police du plugin).
	Text func(text string, height, outline int) *image.NRGBA
	// ExtraPilot : à 3 ou 4 joueurs, lance le pilote qui affiche l'ami k (1 ou 2) en plus de l'ami
	// principal, relié au lien local link (donné par coop). nil = un seul ami affiché.
	ExtraPilot func(ctx context.Context, friend int, link string)

	client *peer.Client
	br     *bridge.Bridge
	mu     sync.Mutex
	noteMu sync.Mutex // NOTE et NOTIFY envoyés ensemble
	names  map[string]string
	friend string // peer_id de l'ami (le premier autre joueur)
	// Autres joueurs présents (à 3 ou 4) : leur dernier état, pour prendre le relais de l'ami affiché
	// s'il part. Leurs positions ne vont jamais au personnage de l'ami (il sautait de l'un à l'autre).
	present            map[string]*peerState
	nearMain           bool                // le pilote principal : devant l'ami principal
	nearExtra          [maxShown]bool      // pilotes en plus : devant l'ami k
	nearPeer           string              // ami devant lequel on est ("" = personne)
	teamShown          string              // joueur dont le plugin a l'équipe (menu A, écran d'équipe)
	extras             [maxShown]extraSlot // amis affichés en plus de l'ami principal (indices 1 et 2)
	runCtx             context.Context
	myZone, friendZone int    // zone courante de chacun, -1 = inconnue
	friendTeam         string // équipe de l'ami, déjà mise en texte
	lastWindowState    string // dernier « @etat » écrit pour la fenêtre
	// Étape 2 : dernier état connu de chacun (renvoyé à la (re)connexion et toutes les 10 s).
	myLook, friendLook   *proto.Look
	mySpeed, friendSpeed float64 // vitesses des jeux (SPEED), 0 = inconnue
	myTeam, friendMons   []proto.TeamMon
	iconsSent            map[string]bool // icônes déjà envoyées au plugin dans cette session
	near                 bool
	friendFolHidden      bool         // l'ami a caché son Pokémon qui suit
	ghostFol             string       // dernière ligne GHOSTFOL envoyée au pilote
	topKind              string       // dernier état de connexion montré en jeu (« off », « wait », « ami <id> »)
	folNone              atomic.Int32 // réglage « aucun Pokémon qui suit » : 0 à relire, 1 non, 2 oui
	ffolMemSaid          time.Time
	chat                 chatHistory
	helpOnce             sync.Once
	rtt                  time.Duration
	game                 string
	sl                   soulState
}

// connected : relié à l'hôte (sûr depuis un autre fil d'exécution, tests).
func (p *Player) connected() bool {
	p.mu.Lock()
	c := p.client
	p.mu.Unlock()
	return c != nil && c.Connected()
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

// showTop : panneau et ligne d'état en jeu, seulement si l'état de connexion kind n'a pas encore été
// montré (retenu une fois le panneau envoyé : sans la police du jeu, on réessaie au prochain état).
func (p *Player) showTop(kind, top, line1, line2, friendName string) bool {
	p.mu.Lock()
	same := kind == p.topKind
	p.mu.Unlock()
	if same || messageLevel() == "aucun" { // aucun message en jeu : l'état est dans la fenêtre
		return false
	}
	p.br.Send("TOP " + top)
	if p.sendBanner(line1, line2, friendName) {
		p.mu.Lock()
		p.topKind = kind
		p.mu.Unlock()
	}
	return true
}

func (p *Player) status() {
	p.windowState()
	if p.br == nil {
		return
	}
	p.mu.Lock()
	friend, rtt := p.friend, p.rtt
	myZone, friendZone := p.myZone, p.friendZone
	friendTeam := p.friendTeam
	subject := p.nearPeer // à 3 ou 4 : le nom du menu A est celui de l'ami devant soi
	if subject == "" {
		subject = friend
	}
	p.mu.Unlock()
	// Panneau en jeu seulement quand la connexion change (hors ligne, en attente, ami arrivé), jamais
	// quand l'ami change de carte ou arrive sur la nôtre : dans Azahar, tout dessin du plugin fait
	// tomber le jeu de 30 à 12-20 images/s pendant qu'il est affiché (mesuré sur le Mac le 02/12 :
	// 4 à 6 s à 12 images/s à chaque arrivée sur la même carte). Le lieu de l'ami reste dans le menu A
	// et dans la fenêtre Coop XY.
	if !p.client.Connected() {
		p.showTop("off", "Hors ligne : reconnexion...", "Coop", "Hors ligne : reconnexion…", "")
		return
	}
	if friend == "" {
		p.showTop("wait", "En ligne, en attente de l'ami", "Coop", "En ligne, en attente de l'ami", "")
	} else {
		name, where := p.nameOf(friend), ""
		switch {
		case friendZone < 0:
			where = "en ligne"
		case friendZone == myZone:
			where = "sur la meme carte"
		default: // pas sur la même carte : on dit où il est
			where = zones.Name(uint16(friendZone))
		}
		if where == "sur la meme carte" {
			where = "Sur la même carte"
		} else if where == "en ligne" {
			where = "En ligne"
		}
		if !p.showTop("ami "+friend, name+" : en ligne", name, "En ligne", p.nameOf(subject)) {
			if k := p.textImage(p.nameOf(subject), 19, 0); k != "" { // nom du menu A, sans panneau
				p.br.Send("UITXT ami " + k)
			}
		}
		side := where
		if side == "Sur la même carte" {
			side = "Même carte"
		}
		p.sendSide(side)
	}
	if friend != "" && friendTeam != "" {
		p.br.Send("BOT " + p.nameOf(friend) + " : " + friendTeam)
	} else {
		p.br.Send(fmt.Sprintf("BOT Réseau : %d ms aller-retour vers l'hôte", rtt.Milliseconds()))
	}
}

func (p *Player) Run(ctx context.Context) error {
	p.started = time.Now()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	p.runCtx = ctx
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
	p.present = map[string]*peerState{}
	if n, err := zones.Load(filepath.Join(DataDir(), "zones.json")); err == nil {
		p.Log.Printf("noms des lieux : %d zones lues dans zones.json", n)
	} else {
		p.Log.Printf("noms des lieux absents : lancez « zonenames <votre dump> » une fois pour afficher « Route 2 » au lieu de « zone 259 »")
	}
	if n, err := gametext.Load(filepath.Join(DataDir(), "names.json")); err == nil {
		p.Log.Printf("noms du jeu : %d listes (attaques, talents, objets...)", n)
	}
	if n, err := zones.LoadPlaces(filepath.Join(DataDir(), "places.json"), filepath.Join(DataDir(), "zoneplaces.json")); err == nil {
		p.Log.Printf("Soul Link : %d cartes reliées à leur lieu de rencontre", n)
	}
	p.myZone, p.friendZone = -1, -1
	id := peerIDIn(dir)
	p.mu.Lock()
	p.client = &peer.Client{URL: p.URL, Journal: j, Log: p.Log,
		Hello: proto.Hello{App: "coop/" + AppVersion, PeerID: id, Name: p.Name}}
	p.mu.Unlock()

	if p.UseBridge {
		// Gels et plantages des amis du 02/12 : l'un avait Azahar 2127.1, le kit n'est vérifié qu'avec
		// 2127.0.1. Prévenu dans la fenêtre (bandeau), sans rien bloquer.
		if a, err := azsetup.Find(); err == nil {
			if v := a.Version(); v != "" && v != azsetup.TestedVersion {
				p.Log.Printf("Azahar %s : Coop X/Y est vérifié avec Azahar %s", v, azsetup.TestedVersion)
				p.Log.Printf("@alerte Vous avez Azahar %s. Coop X/Y est vérifié avec Azahar %s : installez cette version pour éviter des gels.", v, azsetup.TestedVersion)
			}
		}
		p.br = &bridge.Bridge{Log: p.Log}
		p.br.OnHello = func(h bridge.PluginHello) {
			p.mu.Lock()
			p.game = h.Game()
			p.mu.Unlock()
			p.client.SetGame(h.Game(), h.GameVer) // pris en compte à la prochaine (re)connexion
			if h.GameVer != 0 {                   // adresses du jeu relevées sur la 1.0 seulement (X et Y)
				p.alert(fmt.Sprintf("Mise à jour du jeu détectée (version %d) : Coop X/Y ne marche qu'avec la 1.0. Retirez la mise à jour dans Azahar.", h.GameVer))
				defer p.notify("Coop : seule la version 1.0 du jeu est prise en charge")
			}
			if azrpc.PluginGateWanted && azrpc.PluginCreate {
				azrpc.PluginCall = p.pluginCall // pris à la prochaine pose de la porte (changement de carte)
			}
			p.status()
			p.replayToLocal()
			p.notifyInfo("Coop XY est prêt") // après les images du jeu : la fenêtre de la notification est là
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
			case "LOOK": // LOOK <modèle> [sexe] [tenue hex] [suite de la tenue hex]
				if len(args) >= 1 {
					l := &proto.Look{}
					fmt.Sscan(args[0], &l.Model)
					if len(args) >= 2 && args[1] != "-" {
						var g uint8
						fmt.Sscan(args[1], &g)
						l.Gender = &g
					}
					if len(args) >= 3 && args[2] != "-" {
						l.Outfit = args[2]
						if len(args) >= 4 && args[3] != "-" {
							l.OutfitEnd = args[3]
						}
					}
					p.mu.Lock()
					p.myLook = l
					p.mu.Unlock()
					p.client.SendState(proto.State{Look: l})
				}
			case "SPEED": // SPEED <vitesse du jeu, 1 = 100 %> (pilote 0.9.9)
				if len(args) >= 1 {
					if v, err := strconv.ParseFloat(args[0], 64); err == nil && v > 0 && v < 100 {
						p.mu.Lock()
						p.mySpeed = v
						p.mu.Unlock()
						p.client.SendState(proto.State{Speed: v})
					}
				}
			case "TEAMJ": // TEAMJ <json> : équipe complète (pilote 0.6)
				var team []proto.TeamMon
				if json.Unmarshal([]byte(strings.Join(args, " ")), &team) == nil {
					p.mu.Lock()
					p.myTeam = team
					p.mu.Unlock()
					p.client.SendState(teamState(team))
					p.soulLinkUpdate(true)
				}
			case "SLAPPLIED": // pilote : Pokémon d'un lien rompu mis à 0 PV
				if len(args) >= 1 {
					hp := ""
					if len(args) >= 2 {
						hp = args[1]
					}
					p.soulApplied(args[0], hp)
				}
			case "SLLAST": // pilote : Pokémon d'un lien rompu non bloqué, c'est le dernier valide
				if len(args) >= 1 {
					var ec uint32
					fmt.Sscanf(args[0], "%X", &ec)
					name := args[0]
					p.mu.Lock()
					for _, m := range p.myTeam {
						if m.EC == ec {
							name = m.Name
						}
					}
					p.mu.Unlock()
					p.showChat("Soul Link : "+name+" n'est pas bloqué, c'est votre dernier Pokémon valide", true)
				}
			case "BATTLE": // BATTLE <zone> <genre> <sp>:<niv>... : début de combat (pilote 0.9.10)
				if len(args) >= 2 {
					zone, _ := strconv.Atoi(args[0])
					p.Log.Printf("Combat : %s (zone %d)", strings.Join(args[1:], " "), zone)
					p.soulBattle(zone, args[1], args[2:])
				}
			case "BOXNEW": // BOXNEW <json> : Pokémon arrivés dans le PC (capture avec l'équipe pleine)
				var mons []proto.TeamMon
				if json.Unmarshal([]byte(strings.Join(args, " ")), &mons) == nil {
					p.soulBox(mons)
				}
			case "BFAINT": // BFAINT <ec> : un Pokémon du joueur tombe à 0 PV en combat
				if len(args) >= 1 {
					p.soulFaint(args[0])
				}
			case "BATTLEEND": // BATTLEEND <issue> ... : fin du combat (capture, ko, perdu, fuite)
				if len(args) >= 1 {
					p.soulBattleEnd(args[0])
				}
			case "PCALLED": // réponse du plugin à une ligne PCALL (étape 3b)
				p.pcallDone(args)
			case "LOOPPROBE": // LOOPPROBE <état> <tours> <tours occupés> <code> [<porte> <chargements> ...]
				// Toutes les 5 s : dans le journal au premier relevé et quand l'état ou le nombre de
				// chargements change, sinon seulement dans les traces.
				key := ""
				if len(args) >= 7 {
					key = args[0] + " " + args[5] + " " + args[6]
				} else if len(args) >= 1 {
					key = args[0]
				}
				if key != p.probeSaid {
					p.probeSaid = key
					p.Log.Printf("crochet de boucle du plugin : %s", strings.Join(args, " "))
				} else {
					trace.Printf("crochet de boucle du plugin : %s", strings.Join(args, " "))
				}
			case "SLREFUSED": // SLREFUSED <ec> : le plugin a refusé un soin (détours du Soul Link)
				if len(args) >= 1 {
					p.soulRefused(args[0])
				}
			case "FFOLMEM": // le Pokémon qui suit l'ami ne tient pas en mémoire avec le nôtre sur cette carte
				p.friendFolTooBig()
			case "FOLLOWTOGGLE": // menu Coop du plugin : cacher ou montrer son Pokémon qui suit
				p.setFollower(!FollowerHidden(p.Dir))
			case "SLMISS": // menu Soul Link du plugin : rencontre ratée ici
				p.notify(p.soulLinkMiss())
			case "NEAR": // NEAR 1|0 du pilote : le joueur est devant l'ami ; relayé au plugin avec le nom de l'ami
				if len(args) >= 1 {
					p.setNear(args[0] == "1")
				}
			case "EMOTE": // EMOTE <id> : choisie dans le menu du plugin
				if len(args) >= 1 {
					p.emote(args[0])
				}
			case "TEAM": // TEAM <n> <espèce>,<niveau>,<pv>,<pvmax>,<statut>,<objet>,<nom> ... (ancien format)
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
				p.mu.Lock()
				p.myTeam = team
				p.mu.Unlock()
				p.client.SendState(teamState(team))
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
					st := proto.State{Zone: &zone, Pos: &pos, Dir: &dir, Anim: &anim}
					if len(args) >= 7 { // fiches de rail (rues d'Illumis)
						st.Rail = args[6]
					}
					p.client.SendState(st)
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
	lastLost := ""  // dernier message de coupure affiché (appels depuis la seule goroutine du client)
	lastRefus := "" // dernier refus de l'hôte affiché
	cb.OnConnected = func(w proto.Welcome) {
		// Revenu après une coupure : ceux qui sont partis pendant ce temps n'ont pas pu nous le dire.
		// Sans ça, un ami parti resterait l'ami affiché pour toujours et les autres ne seraient plus montrés.
		here := map[string]bool{}
		for _, pi := range w.Peers {
			here[pi.PeerID] = true
		}
		p.mu.Lock()
		var gone []proto.PeerInfo
		for gid := range p.present {
			if !here[gid] {
				gone = append(gone, proto.PeerInfo{PeerID: gid, Name: p.names[gid]})
			}
		}
		p.mu.Unlock()
		for _, pi := range gone {
			cb.OnPeerLeave(pi)
		}
		p.mu.Lock()
		for _, pi := range w.Peers {
			p.names[pi.PeerID] = pi.Name
			if pi.PeerID != id {
				p.addPresent(pi.PeerID)
			}
			if pi.PeerID != id && p.friend == "" {
				p.friend = pi.PeerID
			}
		}
		p.mu.Unlock()
		lastLost, lastRefus = "", ""
		p.Log.Printf("connecté (%d joueur(s) déjà là)", len(w.Peers)-1)
		p.helpOnce.Do(func() { p.Log.Printf("Discussion : tapez un message puis Entrée. Emotes et commandes : /aide") })
		p.status()
		p.resendMine()
	}
	cb.OnDisconnected = func(err error) {
		// Phrase simple (pas l'erreur technique), une fois tant que rien ne change.
		if msg := lostMessage(err); msg != lastLost {
			lastLost = msg
			if msg != "" {
				p.Log.Printf("%s", msg)
			}
		}
		if p.br != nil {
			p.br.Send("GHOST -") // l'ami réapparaîtra dès la reconnexion
		}
		p.extraAllGone()
		p.setNear(false)
		p.status()
	}
	cb.OnReject = func(r proto.Reject) {
		// Partie pleine, identité occupée : on réessaie toutes les 10 s, le refus n'est dit qu'une fois.
		if r.Message == lastRefus {
			return
		}
		lastRefus = r.Message
		p.Log.Printf("REFUSÉ par l'hôte : %s", r.Message)
		if p.Window {
			p.Log.Printf("@refus %s", r.Message) // bandeau de la fenêtre, partie marquée « refusée »
		}
	}
	cb.OnPeerJoin = func(pi proto.PeerInfo) {
		p.mu.Lock()
		p.names[pi.PeerID] = pi.Name
		p.addPresent(pi.PeerID)
		if p.friend == "" {
			p.friend = pi.PeerID
		}
		p.mu.Unlock()
		if pi.Game != "" {
			p.Log.Printf("%s a rejoint la partie (jeu %s)", pi.Name, pi.Game)
		} else {
			p.Log.Printf("%s a rejoint la partie (jeu pas encore lancé)", pi.Name)
		}
		if p.br != nil {
			p.notifyInfo(pi.Name + " a rejoint la partie")
		}
		p.status()
		p.resendMine() // le nouveau venu ne connaît pas encore notre apparence ni notre équipe
	}
	cb.OnPeerLeave = func(pi proto.PeerInfo) {
		p.Log.Printf("%s a quitté la partie", pi.Name)
		p.extraLeave(pi.PeerID)
		p.mu.Lock()
		delete(p.present, pi.PeerID)
		wasFriend := p.friend == pi.PeerID
		if p.teamShown == pi.PeerID {
			p.teamShown = "" // l'équipe de l'ami principal (ou du suivant) revient dans le plugin
		}
		var next string
		var nextState *peerState
		if wasFriend {
			p.friend = ""
			p.friendZone = -1
			p.friendTeam = ""
			p.friendLook, p.friendMons = nil, nil
			p.friendSpeed = 0
			// À 3 ou 4 : un autre joueur encore là devient l'ami affiché.
			next, nextState = p.nextFriend()
			p.friend = next
		}
		p.mu.Unlock()
		if next != "" {
			p.extraLeave(next) // il était affiché par un pilote en plus : c'est le principal qui l'affiche
		}
		if p.br != nil && wasFriend {
			p.br.Send("MARK -")
			p.br.Send("GHOST -")
			p.br.Send("FTEAM 0")
		}
		if p.br != nil {
			p.notifyInfo(pi.Name + " est parti")
		}
		if wasFriend {
			p.setNear(false)
			if nextState != nil && cb.OnState != nil {
				cb.OnState(next, nextState.state()) // son apparence, son équipe et sa position, tout de suite
			}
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
		p.mu.Lock()
		if ps := p.present[from]; ps != nil {
			ps.merge(s)
		}
		main := p.friend == "" || p.friend == from
		if p.friend == "" {
			p.friend = from
		}
		p.mu.Unlock()
		if !main {
			p.extraState(from, s) // un autre joueur (3 ou 4) : son propre pilote s'il y en a un
			return
		}
		if s.Look != nil {
			p.mu.Lock()
			p.friendLook = s.Look
			p.mu.Unlock()
			p.br.Send(s.Look.GhostLookLine())
		}
		if s.Speed > 0 {
			p.mu.Lock()
			changed := p.friendSpeed != s.Speed
			p.friendSpeed = s.Speed
			p.mu.Unlock()
			if changed {
				p.br.Send(fmt.Sprintf("GHOSTSPEED %.2f", s.Speed))
			}
		}
		if s.Follow != nil {
			p.mu.Lock()
			p.friendFolHidden = !*s.Follow
			p.mu.Unlock()
			p.sendGhostFol(false)
		}
		if s.NoTeam && s.Team == nil {
			s.Team = []proto.TeamMon{}
		}
		if s.Team != nil {
			line := teamSummary(s.Team)
			p.mu.Lock()
			changed := p.friendTeam != line || p.friendMons == nil
			p.friendTeam = line
			p.friendMons = s.Team
			// À 3 ou 4 : le plugin peut montrer l'équipe d'un autre ami (on est devant lui).
			shown := p.teamShown == "" || p.teamShown == from
			if shown {
				p.teamShown = from
			}
			p.mu.Unlock()
			if changed {
				if shown {
					p.sendTeamToPlugin(s.Team)
				}
				p.status()
				p.sendGhostFol(false)
				go p.soulLinkUpdate(false) // règle des paires : le partenaire est peut-être parti ou revenu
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
			line := fmt.Sprintf("GHOST %d %.2f %.2f %.2f %.4f %d", *s.Zone, s.Pos[0], s.Pos[1], s.Pos[2], dir, anim)
			if s.Rail != "" && !strings.ContainsAny(s.Rail, " \n") {
				line += " " + s.Rail
			}
			p.br.Send(line)

		}
		if s.Touch != nil {
			p.br.Send(fmt.Sprintf("MARK %d %d %s", s.Touch[0], s.Touch[1], p.nameOf(from)))
		} else if s.TouchUp {
			p.br.Send("MARK -")
		}
	}
	cb.OnEvent = func(ev proto.Event) {
		if strings.HasPrefix(ev.Kind, "sl_") {
			p.soulLinkUpdate(ev.Kind == soullink.KindRun) // nouveau run : on y inscrit tout de suite l'équipe
		}
		switch ev.Kind {
		case "chat":
			var c proto.Chat
			json.Unmarshal(ev.Data, &c)
			p.Log.Printf("[%s] %s", p.nameOf(ev.Origin), c.Text)
			p.showChat(p.nameOf(ev.Origin)+" : "+c.Text, recent(ev.At))
		case "emote":
			var e proto.Emote
			json.Unmarshal(ev.Data, &e)
			if t := proto.EmoteText(e.ID); t != "" {
				p.Log.Printf("* %s %s", p.nameOf(ev.Origin), t)
				p.showChat("* "+p.nameOf(ev.Origin)+" "+t, recent(ev.At))
				if p.br != nil && recent(ev.At) {
					p.br.Send("GHOSTEMOTE " + e.ID)
				}
			}
		}
	}

	go p.client.Run(ctx)
	go func() { // état renvoyé régulièrement : un message perdu ou un nouveau venu se rattrape vite
		tk := time.NewTicker(10 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
				p.resendMine()
			}
		}
	}()

	// Discussion depuis la console : chaque ligne tapée est envoyée à l'ami.
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			text := strings.TrimSpace(sc.Text())
			if text == "" {
				continue
			}
			if strings.HasPrefix(text, "/") {
				p.command(text[1:])
				continue
			}
			p.say(text)
		}
		if p.QuitOnEOF {
			p.Log.Printf("fenêtre fermée : arrêt")
			stop()
		}
	}()

	<-ctx.Done()
	return nil
}

// resendMine renvoie notre apparence et notre équipe (états non fiables : dernière valeur).
func (p *Player) resendMine() {
	p.mu.Lock()
	look, team, speed := p.myLook, p.myTeam, p.mySpeed
	p.mu.Unlock()
	if look != nil || team != nil || speed > 0 {
		st := teamState(team)
		st.Look = look
		st.Speed = speed
		shown := !FollowerHidden(p.Dir)
		st.Follow = &shown
		p.client.SendState(st)
	}
}

// replayToLocal : le plugin ou le pilote vient de se (re)connecter, on lui redonne tout.
func (p *Player) replayToLocal() {
	p.mu.Lock()
	look, mons, near, speed := p.friendLook, p.friendMons, p.near, p.friendSpeed
	lines := append([]string{}, p.chat.lines...)
	friend := p.friend
	p.topKind = "" // plugin (re)connecté : il n'a encore rien montré
	p.mu.Unlock()
	p.br.Send(followLine(FollowerHidden(p.Dir))) // pilote (re)lancé : réglage du joueur
	p.sendGhostFol(true)
	p.sl.mu.Lock()
	guard := p.sl.guard
	p.sl.mu.Unlock()
	if guard != "" && guard != "SLGUARD" { // plugin relancé : il a oublié la liste
		p.br.Send(guard)
	}
	if azrpc.PluginGateWanted { // porte d'appel tenue par le plugin (étape 3a, par défaut depuis 0.9.36)
		p.br.Send("PORTE")
	} else if os.Getenv("COOP_CROCHET_ESSAI") == "1" { // essai du crochet de boucle du plugin (plan « ami dans le plugin »)
		p.br.Send("LOOPPROBE")
	}
	if look != nil {
		p.br.Send(look.GhostLookLine())
	}
	if speed > 0 {
		p.br.Send(fmt.Sprintf("GHOSTSPEED %.2f", speed))
	}
	p.mu.Lock()
	p.iconsSent = nil // le plugin a oublié ses images
	p.mu.Unlock()
	p.sendUI()
	p.sendMenuLabels()
	p.mu.Lock()
	if p.teamShown != "" && p.teamShown != friend { // devant un autre ami (3 ou 4) : son équipe
		if ps := p.present[p.teamShown]; ps != nil {
			mons = ps.state().Team
		}
	}
	if p.nearPeer != "" {
		friend = p.nearPeer // nom de l'ami devant soi pour NEAR
	}
	p.mu.Unlock()
	if mons != nil {
		p.sendTeamToPlugin(mons)
	}
	for _, l := range lines {
		p.br.Send("CHAT " + l)
	}
	if near {
		p.br.Send("NEAR 1 " + p.nameOf(friend))
	}
	p.sl.mu.Lock()
	p.sl.sent = "" // le plugin a tout oublié
	p.sl.block, p.sl.restore = "", ""
	p.sl.mu.Unlock()
	go p.soulLinkUpdate(false)
}

// showChat ajoute une ligne à l'historique, l'envoie au plugin, et la notifie en jeu si notify.
func (p *Player) showChat(line string, notify bool) {
	p.mu.Lock()
	p.chat.add(line)
	p.mu.Unlock()
	if p.br != nil {
		p.br.Send("CHAT " + line)
		if notify {
			p.notify(line)
		}
	}
}

// emote envoie une emote à l'ami et l'affiche chez soi.
func (p *Player) emote(id string) bool {
	t := proto.EmoteText(id)
	if t == "" {
		return false
	}
	p.client.Emit("emote", proto.Emote{ID: id})
	p.showChat("* Moi : "+t, true)
	return true
}

// setNear : le pilote dit si le joueur est juste devant l'ami ; le plugin ouvre alors son menu sur A.
func (p *Player) setNear(near bool) {
	p.mu.Lock()
	p.nearMain = near
	p.mu.Unlock()
	p.updateNear()
}

// command : commandes tapées dans la fenêtre coop (« /salut », « /equipe »...).
// hostOnly : réponse à un invité qui tente de commencer ou de reprendre un Soul Link.
const hostOnly = "Seul l'organisateur commence un Soul Link et choisit le hasard : il s'applique ensuite chez tous."

func (p *Player) command(c string) {
	if p.soulFileCommand(strings.TrimSpace(c)) {
		return
	}
	c = strings.ToLower(strings.TrimSpace(c))
	switch c {
	case "equipe", "équipe":
		p.mu.Lock()
		mons := p.friendMons
		p.mu.Unlock()
		if mons == nil {
			fmt.Println("Équipe de l'ami : pas encore reçue.")
			return
		}
		for _, m := range mons {
			fmt.Println("  " + monLine(m))
		}
	case "soullink", "sl":
		fmt.Println(p.soulLinkStatus())
	case "soullink continuer", "sl continuer":
		fmt.Println(p.soulContinue())
	case "soullink reprendre", "sl reprendre":
		fmt.Println(p.soulResume())
	case "soullink arreter", "soullink arrêter", "sl arreter", "sl arrêter":
		fmt.Println(p.soulStop())
	case "soullink rate", "sl rate", "soullink raté", "sl raté":
		fmt.Println(p.soulLinkMiss())
	case "suiveur cacher", "suiveur montrer":
		fmt.Println(p.setFollower(c == "suiveur cacher"))
	case "suiveur aucun":
		fmt.Println(p.setFollowerMode("aucun"))
	case "suiveur":
		if FollowerHidden(p.Dir) {
			fmt.Println("Pokémon qui suit : caché (« /suiveur montrer » pour le faire revenir).")
		} else {
			fmt.Println("Pokémon qui suit : montré (« /suiveur cacher » pour le cacher).")
		}
	case "aide", "help", "?":
		fmt.Println(helpText())
	default:
		if f := strings.Fields(c); len(f) >= 2 && (f[0] == "soullink" || f[0] == "sl") && f[1] == "nouveau" {
			if p.Guest {
				fmt.Println(hostOnly)
				return
			}
			fmt.Println(p.newSoulLinkRun(f[2:]))
			p.soulLinkUpdate(true)
			return
		}
		if !p.emote(c) {
			fmt.Println("Commande inconnue. " + helpText())
		}
	}
}

// say envoie un message de discussion à l'ami (fiable : rattrapé après une coupure).
func (p *Player) say(text string) {
	p.client.Emit("chat", proto.Chat{Text: text})
	p.showChat("Moi : "+text, true)
}

// teamState : état réseau de l'équipe (vide signalée par no_team).
func teamState(team []proto.TeamMon) proto.State {
	if team != nil && len(team) == 0 {
		return proto.State{NoTeam: true}
	}
	return proto.State{Team: team}
}

// lostMessage : ce que le joueur lit quand la partie est coupée. L'hôte (« l'organisateur ») qui quitte
// ferme son tunnel : la connexion n'aboutit plus (« dial »).
func lostMessage(err error) string {
	var rej *peer.RejectedError
	if errors.As(err, &rej) {
		return "" // le refus a déjà été dit, avec sa raison
	}
	if err != nil && strings.Contains(err.Error(), "dial") {
		return "L'organisateur a quitté la partie (ou sa connexion est coupée). Reconnexion automatique dès qu'il revient. S'il a relancé Coop XY, son lien a changé : demandez-lui le nouveau."
	}
	return "Connexion à la partie perdue. Reconnexion automatique..."
}
