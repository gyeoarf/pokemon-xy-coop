package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gametext"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/randomizer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/soullink"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/zones"
)

// Soul Link relié à l'équipe lue dans le jeu (kit 0.7) : captures et K.O. notés tout seuls, rupture
// d'un lien annoncée en jeu, Pokémon à mettre au PC signalés. Le jeu n'est pas encore modifié.

type soulState struct {
	mu        sync.Mutex      // une seule mise à jour à la fois (pas de capture annoncée deux fois)
	broken    map[uint16]bool // lieux rompus déjà annoncés (nil = pas encore initialisé)
	sent      string          // dernières lignes envoyées au plugin
	block     string          // dernière ligne SLBLOCK envoyée au pilote
	guard     string          // dernière ligne SLGUARD envoyée au plugin (détours du jeu, COOP_SOULLINK_CROCHETS=1)
	refusedAt map[uint32]time.Time
	over      *bool     // run terminé déjà annoncé (nil = pas encore initialisé)
	bt        *slBattle // combat en cours (BATTLE du pilote)
	hadBalls  bool      // une Ball vue dans le sac pendant cette session (tuto de capture passé)
	teamSize  int       // taille de l'équipe du joueur au début du combat
	btEnd     time.Time // fin du dernier combat
	lastCatch time.Time // dernière capture notée (équipe ou PC)
	randSeed  string    // graine et options du randomiseur déjà demandées
	window    string    // dernier état envoyé à la fenêtre
	resumed   bool      // run d'une session précédente repris par le joueur (fenêtre)
	// Règle des paires : depuis quand chaque Pokémon est séparé de son partenaire, séparations déjà
	// annoncées, Pokémon à tenir à 0 PV (strict, après le délai de grâce).
	apartSince  map[uint32]time.Time
	apartWarned map[uint32]bool
	apartBlock  map[uint32]bool
	told        map[uint32]bool // captures qui ne comptent pas, déjà expliquées au joueur
	restore     string          // dernière ligne SLRESTORE envoyée au pilote
}

// apartGrace : délai avant de bloquer un Pokémon séparé (règle stricte) : le temps que l'ami
// réorganise son équipe sans rien perdre.
const apartGrace = 30 * time.Second

// pairsUpdate : règle des paires (avertissement ou strict). Renvoie les Pokémon à tenir à 0 PV.
func (p *Player) pairsUpdate(run *soullink.Run, me string, team []proto.TeamMon) (sep []soullink.Warning, block map[uint32]bool) {
	p.mu.Lock()
	teams := p.teamsLocked()
	p.mu.Unlock()
	if p.sl.apartSince == nil {
		p.sl.apartSince, p.sl.apartWarned = map[uint32]time.Time{}, map[uint32]bool{}
	}
	sep = soullink.Separated(run, me, team, teams)
	now := map[uint32]bool{}
	block = map[uint32]bool{}
	for _, w := range sep {
		now[w.EC] = true
		if _, ok := p.sl.apartSince[w.EC]; !ok {
			p.sl.apartSince[w.EC] = time.Now()
		}
		if !p.sl.apartWarned[w.EC] {
			p.sl.apartWarned[w.EC] = true
			msg := "Soul Link : " + w.Name + " est seul, " + w.Reason
			p.Log.Printf("%s", msg)
			p.notify(msg)
		}
		if run.Pairs == "strict" && time.Since(p.sl.apartSince[w.EC]) >= apartGrace {
			block[w.EC] = true
		}
	}
	for ec := range p.sl.apartSince {
		if !now[ec] {
			delete(p.sl.apartSince, ec)
			delete(p.sl.apartWarned, ec)
		}
	}
	p.sl.apartBlock = block
	return sep, block
}

// paused : avec la fenêtre, un run créé avant le lancement de coop attend d'être repris (« Reprendre »
// ou « Arrêter ») : un vieux run oublié ne doit rien noter ni mettre à 0 PV en douce.
func (p *Player) paused(run *soullink.Run) bool {
	return p.Window && !p.sl.resumed && run != nil && !p.started.IsZero() && run.Created < p.started.UnixMilli() &&
		run.Resumed < p.started.UnixMilli() // repris par un ami pendant cette session : en cours
}

// activeRun : run en cours, ou nil s'il n'y en a pas ou s'il attend d'être repris.
func (p *Player) activeRun(reg *soullink.Registry) *soullink.Run {
	run := reg.Runs[reg.Last]
	if p.paused(run) {
		return nil
	}
	return run
}

// soulResume : « Reprendre » le run d'une session précédente.
func (p *Player) soulResume() string {
	p.sl.mu.Lock()
	p.sl.resumed = true
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
	return "Soul Link repris."
}

// soulStop : « Arrêter » le run en cours (pour les deux joueurs).
func (p *Player) soulStop() string {
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := reg.Runs[reg.Last]
	if run != nil {
		p.client.Emit(soullink.KindStop, soullink.MonRef{Run: run.ID})
	}
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
	if run == nil {
		return "Aucun Soul Link en cours."
	}
	return "Soul Link arrêté."
}

// captureCheck : délai pour voir arriver le Pokémon d'un combat terminé par « capture » (équipe relue
// toutes les 0,5 s, PC 1, 4 et 10 s après).
var captureCheck = 20 * time.Second

// slBattle : combat en cours, vu par le Soul Link.
type slBattle struct {
	loc   uint16
	first bool // première rencontre du joueur sur ce lieu
	sure  bool // sauvage certain (horde ou sauvage) ; sinon peut-être un dresseur
}

// giftWindow : une capture vue plus de 30 s après la fin du dernier combat est un don (œuf, fossile,
// Pokémon offert) : elle va dans le lien « Don » du lieu si le run le demande.
const giftWindow = 30 * time.Second

func init() {
	soullink.PlaceName = zones.Place
	soullink.SpeciesName = gametext.Species
}

// soulLinkUpdate : à chaque équipe reçue du pilote (fromTeam) et à chaque événement Soul Link.
func (p *Player) soulLinkUpdate(fromTeam bool) {
	p.sl.mu.Lock()
	defer p.sl.mu.Unlock()
	p.mu.Lock()
	team := p.myTeam
	p.mu.Unlock()
	me := p.client.Hello.PeerID
	reg := soullink.Build(p.client.Journal.All())
	if old := reg.Runs[reg.Last]; old != nil && p.paused(old) {
		// Run d'une session précédente : rien n'est noté ni bloqué tant que le joueur ne l'a pas repris.
		p.sendSoulLines([]string{"Soul Link en pause : reprenez-le ou arretez-le dans la fenetre Coop"})
		p.toWindow(old, me, team, nil)
		if p.SoulBlock && p.br != nil && p.sl.block != "SLBLOCK" {
			p.sl.block = "SLBLOCK"
			p.br.Send("SLBLOCK")
		}
		return
	}
	run := p.activeRun(reg)
	if fromTeam && run != nil && team != nil {
		outs := soullink.Observe(run, me, team)
		gift := p.sl.bt == nil && time.Since(p.sl.btEnd) > giftWindow
		var caught []soullink.CatchData
		for _, o := range outs {
			if d, ok := o.Data.(soullink.CatchData); ok && gift {
				d.Gift = true
				o.Data = d
			}
			p.client.Emit(o.Kind, o.Data)
			switch d := o.Data.(type) {
			case soullink.CatchData:
				p.Log.Printf("Soul Link : %s noté, rencontré à %s", d.Name, zones.Place(d.Loc))
				caught = append(caught, d)
				p.sl.lastCatch = time.Now()
			case soullink.MonRef:
				p.Log.Printf("Soul Link : K.O. noté (%08X)", d.EC)
			}
		}
		if len(outs) > 0 {
			reg = soullink.Build(p.client.Journal.All())
			run = p.activeRun(reg)
		}
		for _, d := range caught {
			if n := p.catchNote(run, d); n != "" {
				p.Log.Printf("%s", n) // aussi dans le journal (fenêtre, relevés), pas seulement en jeu
				p.notify(n)
			}
		}
	}
	if run == nil || run.SeedFor(me) == 0 {
		if p.sl.randSeed != "off" && p.Unrandomize != nil && p.RandomInstalled != nil {
			p.sl.randSeed = "off"
			go p.removeRandom(reg, me)
		}
	}
	if run == nil {
		p.sendSoulLines([]string{"Aucun run Soul Link. Dans la fenetre coop : /soullink nouveau"})
		p.toWindow(nil, "", nil, nil)
		return
	}
	if seed := run.SeedFor(me); seed != 0 && p.Randomize != nil {
		algo := run.Algo
		if algo == 0 {
			algo = randomizer.LegacyAlgo
		}
		if key := fmt.Sprint(seed, run.RandOpts, algo); key != p.sl.randSeed {
			p.sl.randSeed = key
			go p.applyRandom(seed, run.RandOpts, algo)
		}
	}
	now := run.Broken()
	if p.sl.broken == nil {
		p.sl.broken = now // au démarrage : rien de neuf à annoncer
	} else {
		for loc := range now {
			if p.sl.broken[loc] {
				continue
			}
			l := run.Links[loc]
			place := soullink.PlaceName(loc &^ soullink.GiftFlag)
			if loc&soullink.GiftFlag != 0 {
				place += " (gift)"
			}
			msg := fmt.Sprintf("Soul Link : lien rompu a %s : %s", place, l.Cause)
			if len(l.Mons) == 0 { // rien de perdu : personne n'avait de Pokémon ici
				msg = "Soul Link : " + place + " : rencontre ratee, pas de lien ici"
			}
			if m := l.Mons[me]; m != nil {
				if p.SoulBlock {
					msg += ", " + m.Name + " ne combat plus" // mis à 0 PV tout seul après le combat
				} else {
					msg += ", mets " + m.Name + " au PC"
				}
			}
			p.Log.Printf("%s", msg)
			p.showChat(msg, true)
		}
		p.sl.broken = now
	}
	// Plus aucun Pokémon valide dans l'équipe (le dernier vient de perdre son lien) : fin du run, comme
	// une équipe entière K.O. (règle de l'organisateur, 30/11). Une fois par équipe : après « continuer »,
	// rien n'est réannoncé tant que l'équipe ne change pas.
	// Jamais pendant un combat : l'équipe lue en mémoire y est une copie que le jeu réécrit à la fin (une
	// équipe vue K.O. en plein combat, essai du Mac du 01/12). Une défaite passe par BATTLEEND « perdu ».
	if dead, key := soullink.NoValid(run, me, team); dead && !run.Over && key != run.WipeKey[me] && fromTeam && p.sl.bt == nil {
		p.client.Emit(soullink.KindWipe, soullink.WipeData{Run: run.ID, Key: key})
		reg = soullink.Build(p.client.Journal.All())
		run = p.activeRun(reg)
	}
	if p.sl.over == nil {
		over := run.Over
		p.sl.over = &over
	} else if run.Over != *p.sl.over {
		*p.sl.over = run.Over
		msg := "Soul Link : le run continue"
		if run.Over {
			msg = "Soul Link : toute l'equipe de " + p.who(run.OverWhy, me) + " est K.O., fin du run (/soullink continuer pour poursuivre)"
			if run.OverWhy == me {
				msg = "Soul Link : toute votre equipe est K.O., fin du run (/soullink continuer pour poursuivre)"
			}
		}
		p.Log.Printf("%s", msg) // aussi dans le journal : un joueur sans plugin le voit
		p.showChat(msg, true)
	}
	lines := p.soulLines(run, me, team)
	p.sendSoulLines(lines)
	sep, apart := p.pairsUpdate(run, me, team)
	p.toWindow(run, me, team, sep)
	if p.SoulBlock && p.br != nil {
		line := "SLBLOCK"
		listed := map[uint32]bool{}
		for _, w := range soullink.Warnings(run, me, team) {
			line += fmt.Sprintf(" %08X", w.EC)
			listed[w.EC] = true
		}
		for _, m := range team { // paires strictes : dans l'ordre de l'équipe (ligne stable)
			if apart[m.EC] && !listed[m.EC] {
				line += fmt.Sprintf(" %08X", m.EC)
			}
		}
		if line != p.sl.block {
			p.sl.block = line
			p.br.Send(line)
		}
		// Détours du jeu (plugin) : même liste ; essai en cours, le 0 PV reste en secours.
		if guardHooks {
			if g := "SLGUARD" + strings.TrimPrefix(line, "SLBLOCK"); g != p.sl.guard {
				p.sl.guard = g
				p.br.Send(g)
			}
		}
		// Paires strictes : partenaire revenu, PV rendus (une fois ; le Pokémon redevient normal dès que
		// ses PV sont vus). Jamais pour un lien rompu entre-temps : il reste bloqué.
		rest := "SLRESTORE"
		for _, m := range team {
			if run.Apart[m.EC] && m.HP == 0 && !apart[m.EC] && !listed[m.EC] && !sepEC(sep, m.EC) && run.ApartHP[m.EC] > 0 {
				rest += fmt.Sprintf(" %08X:%d", m.EC, run.ApartHP[m.EC])
			}
		}
		if rest != p.sl.restore {
			p.sl.restore = rest
			if rest != "SLRESTORE" {
				p.br.Send(rest)
			}
		}
	}
}

// sepEC : ec fait partie des Pokémon séparés de leur partenaire.
func sepEC(sep []soullink.Warning, ec uint32) bool {
	for _, w := range sep {
		if w.EC == ec {
			return true
		}
	}
	return false
}

// soulApplied : le pilote a mis un Pokémon à 0 PV (SLAPPLIED <ec>) ; noté une fois dans le journal.
func (p *Player) soulApplied(ecHex, hpText string) {
	var ec uint32
	if _, err := fmt.Sscanf(ecHex, "%X", &ec); err != nil {
		return
	}
	hp, _ := strconv.ParseUint(hpText, 10, 16) // PV d'avant (pilote 0.9.25 et plus)
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	if run != nil && p.sl.apartBlock[ec] {
		if m := soullinkFind(run, ec); m != nil && !run.Apart[ec] {
			p.client.Emit(soullink.KindApart, soullink.MonRef{Run: run.ID, EC: ec, HP: uint16(hp)})
			p.Log.Printf("Soul Link : %s mis à 0 PV, son partenaire n'est pas dans l'équipe de l'ami", m.Name)
			p.notify("Soul Link : " + m.Name + " attend son partenaire, ses PV reviendront avec lui")
		}
	} else if run != nil {
		for _, l := range run.Links {
			for _, m := range l.Mons { // le sien, ou un Pokémon de l'ami reçu par échange
				if m.EC == ec && !m.Applied && l.State == soullink.Broken {
					p.client.Emit(soullink.KindApplied, soullink.MonRef{Run: run.ID, EC: ec})
					p.Log.Printf("Soul Link : %s rendu inutilisable dans le jeu (0 PV), lien rompu (%s)", m.Name, l.Cause)
					p.notify("Soul Link : " + m.Name + " bloque (0 PV), lien rompu : " + l.Cause)
				}
			}
		}
		// Capture qui ne compte pas (pas la première rencontre du lieu, doublon) : dire pourquoi, une fois.
		if run.Rejected[ec] == p.client.Hello.PeerID && !p.sl.told[ec] {
			if p.sl.told == nil {
				p.sl.told = map[uint32]bool{}
			}
			p.sl.told[ec] = true
			name := fmt.Sprintf("%08X", ec)
			p.mu.Lock()
			for _, m := range p.myTeam {
				if m.EC == ec {
					name = soullink.MonName(m)
				}
			}
			p.mu.Unlock()
			msg := "Soul Link : " + name + " ne compte pas (" + run.Why[ec] + "), mis à 0 PV"
			p.Log.Printf("%s", msg)
			p.notify(msg)
		}
	}
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
}

// soulLines : page Soul Link du plugin (à mettre au PC d'abord, puis chaque lieu).
func (p *Player) soulLines(run *soullink.Run, me string, team []proto.TeamMon) []string {
	alive, broken, waiting := 0, 0, 0
	for _, l := range run.Links {
		switch l.State {
		case soullink.Alive:
			alive++
		case soullink.Broken:
			broken++
		default:
			waiting++
		}
	}
	lines := []string{fmt.Sprintf("Run %s : %d lien(s), %d rompu(s), %d en attente", run.Name, alive, broken, waiting)}
	if run.Over {
		lines = append(lines, "RUN TERMINE : equipe de "+p.who(run.OverWhy, me)+" K.O.")
	}
	for _, w := range soullink.Warnings(run, me, team) {
		if w.Applied {
			lines = append(lines, fmt.Sprintf("BLOQUE : %s (%s)", w.Name, w.Reason))
		} else {
			lines = append(lines, fmt.Sprintf("AU PC : %s (%s)", w.Name, w.Reason))
		}
	}
	for _, loc := range run.Locs() {
		l := run.Links[loc]
		var who []string
		for _, pl := range run.Players {
			n := "Moi"
			if pl != me {
				n = p.nameOf(pl)
			}
			switch {
			case l.Mons[pl] != nil:
				who = append(who, n+" "+l.Mons[pl].Name)
			case l.Missed[pl]:
				who = append(who, n+" rate")
			default:
				who = append(who, n+" -")
			}
		}
		lines = append(lines, fmt.Sprintf("%s : %s | %s", soullink.Place(loc), l.State, strings.Join(who, ", ")))
	}
	return lines
}

// WindowSoul : état du run pour la fenêtre Coop X/Y (ligne « @soullink <json> » du journal).
type WindowSoul struct {
	Actif     bool         `json:"actif"`
	Nom       string       `json:"nom,omitempty"`
	Regles    string       `json:"regles,omitempty"`
	Aleatoire bool         `json:"aleatoire,omitempty"`
	Termine   bool         `json:"termine,omitempty"`
	Fin       string       `json:"fin,omitempty"`  // « l'équipe de Léa est K.O. »
	Ami       string       `json:"ami,omitempty"`  // « Léa », ou « Léa et Zoé » à 3 ou 4
	Amis      []string     `json:"amis,omitempty"` // à 3 ou 4 : chaque autre joueur, dans l'ordre des colonnes
	Paires    []WindowPair `json:"paires,omitempty"`
	Hors      []string     `json:"hors,omitempty"`  // mes Pokémon qui ne comptent plus (mis à 0 PV)
	Seuls     []string     `json:"seuls,omitempty"` // mes Pokémon dont le partenaire n'est pas dans l'équipe de l'ami
	Pause     bool         `json:"pause,omitempty"` // run d'une session précédente, à reprendre ou arrêter
	Cree      string       `json:"cree,omitempty"`  // date de création (« 30/11 22:45 »)
}

// WindowPair : un lieu du run. Moi/Ami : nom du Pokémon, « raté » ou vide (pas encore de rencontre) ;
// MoiEsp/AmiEsp : espèce (icône lue dans le jeu du joueur par la fenêtre).
type WindowPair struct {
	Lieu   string `json:"lieu"`
	Moi    string `json:"moi,omitempty"`
	Ami    string `json:"ami,omitempty"`
	MoiEsp uint16 `json:"moiEsp,omitempty"`
	AmiEsp uint16 `json:"amiEsp,omitempty"`
	Etat   string `json:"etat"` // « ok », « attente » ou « perdu »
	// À 3 ou 4 : le Pokémon de chaque autre joueur (même ordre que WindowSoul.Amis) ; Ami/AmiEsp
	// restent ceux du premier.
	Autres []WindowMon `json:"autres,omitempty"`
}

// WindowMon : un Pokémon d'un lien (nom, « raté » ou vide) et son espèce.
type WindowMon struct {
	Nom string `json:"nom,omitempty"`
	Esp uint16 `json:"esp,omitempty"`
}

// toWindow : envoie l'état du run à la fenêtre, seulement s'il a changé.
func (p *Player) toWindow(run *soullink.Run, me string, team []proto.TeamMon, sep []soullink.Warning) {
	if !p.Window {
		return
	}
	w := WindowSoul{}
	if run != nil {
		w = WindowSoul{Actif: true, Nom: run.Name, Regles: strings.Trim(run.Options(), " []"), Aleatoire: run.Seed != 0,
			Termine: run.Over, Pause: p.paused(run)}
		if run.Created > 0 {
			w.Cree = time.UnixMilli(run.Created).Format("02/01 15:04")
		}
		if run.Over {
			w.Fin = "l'équipe de " + p.who(run.OverWhy, me) + " est K.O."
			if run.OverWhy == me {
				w.Fin = "votre équipe est K.O."
			}
		}
		for _, pl := range run.Players {
			if pl != me {
				w.Amis = append(w.Amis, p.nameOf(pl))
			}
		}
		w.Ami = joinNames(w.Amis)
		many := len(w.Amis) > 1
		if !many {
			w.Amis = nil
		}
		for _, loc := range run.Locs() {
			l := run.Links[loc]
			wp := WindowPair{Lieu: soullink.Place(loc), Etat: [...]string{"attente", "ok", "perdu"}[l.State]}
			first := true
			for _, pl := range run.Players {
				n, sp := "", uint16(0)
				switch {
				case l.Mons[pl] != nil:
					n, sp = l.Mons[pl].Name, l.Mons[pl].Species
				case l.Missed[pl]:
					n = "raté"
				}
				if pl == me {
					wp.Moi, wp.MoiEsp = n, sp
					continue
				}
				if first {
					wp.Ami, wp.AmiEsp, first = n, sp, false
				}
				if many {
					wp.Autres = append(wp.Autres, WindowMon{n, sp})
				}
			}
			w.Paires = append(w.Paires, wp)
		}
		if !w.Pause { // en pause, rien n'est bloqué
			for _, x := range soullink.Warnings(run, me, team) {
				w.Hors = append(w.Hors, x.Name)
			}
			for _, x := range sep {
				w.Seuls = append(w.Seuls, x.Name)
			}
		}
	}
	b, _ := json.Marshal(w)
	if string(b) == p.sl.window {
		return
	}
	p.sl.window = string(b)
	p.Log.Printf("@soullink %s", b)
}

// sendSoulLines : SL <n> puis SLL <i> <texte>, seulement si la page a changé.
func (p *Player) sendSoulLines(lines []string) {
	if p.br == nil {
		return
	}
	if len(lines) > 24 {
		lines = append(lines[:23], fmt.Sprintf("... et %d autre(s) : /soullink dans la fenetre coop", len(lines)-23))
	}
	key := strings.Join(lines, "\n")
	if key == p.sl.sent {
		return
	}
	p.sl.sent = key
	p.br.Send(fmt.Sprintf("SL %d", len(lines)))
	for i, l := range lines {
		p.br.Send(fmt.Sprintf("SLL %d %s", i, l))
	}
}

// soulLinkMiss : rencontre ratée sur la carte où est le joueur (commande /soullink rate, ou menu du plugin).
func (p *Player) soulLinkMiss() string {
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	p.mu.Lock()
	zone := p.myZone
	p.mu.Unlock()
	me := p.client.Hello.PeerID
	var msg string
	switch {
	case run == nil:
		msg = "Aucun run Soul Link en cours."
	case zone < 0:
		msg = "Position inconnue : le jeu n'est pas encore relié."
	default:
		loc, ok := zones.PlaceOfZone(uint16(zone))
		switch {
		case !ok:
			msg = "Lieu inconnu : relancez coop et donnez votre fichier du jeu quand il le demande."
		case run.Links[loc] != nil && (run.Links[loc].Mons[me] != nil || run.Links[loc].Missed[me]):
			msg = "Vous avez deja une rencontre a " + zones.Place(loc) + "."
		default:
			p.client.Emit(soullink.KindMiss, soullink.MissData{Run: run.ID, Loc: loc})
			msg = "Rencontre ratee notee a " + zones.Place(loc) + "."
		}
	}
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
	return msg
}

// who : « Moi » ou le nom de l'ami.
func (p *Player) who(peer, me string) string {
	if peer == me {
		return "Moi"
	}
	return p.nameOf(peer)
}

// catchNote : notification d'une capture notée (le lien reste « en attente » tant que l'ami n'a pas
// sa rencontre au même lieu ; s'il la rate, le Pokémon devient inutilisable).
func (p *Player) catchNote(run *soullink.Run, d soullink.CatchData) string {
	if run == nil {
		return ""
	}
	me := p.client.Hello.PeerID
	if run.Bonus[d.EC] == me && run.Why[d.EC] == soullink.WhyBefore {
		return "Soul Link : " + d.Name + " etait la avant le run, garde hors lien (utilisable)"
	}
	if run.Bonus[d.EC] == me {
		return "Soul Link : " + d.Name + " chromatique, garde hors lien"
	}
	if run.Rejected[d.EC] == me {
		return "Soul Link : " + d.Name + " ne compte pas (" + run.Why[d.EC] + ")"
	}
	for _, loc := range run.Locs() {
		l := run.Links[loc]
		if m := l.Mons[me]; m == nil || m.EC != d.EC {
			continue
		}
		for _, pl := range run.Players {
			switch {
			case pl == me:
			case l.Mons[pl] != nil:
				return "Soul Link : " + d.Name + " lie au " + l.Mons[pl].Name + " de " + p.nameOf(pl)
			case l.Missed[pl]:
				return "Soul Link : " + d.Name + " inutilisable, " + p.nameOf(pl) + " a rate " + soullink.Place(loc)
			}
		}
		return "Soul Link : " + d.Name + " note a " + soullink.Place(loc) + ", en attente de l'ami"
	}
	return ""
}

// pastFirstBall : le joueur a forcément déjà eu des Balls (tuto de capture passé) : plus d'un Pokémon
// dans l'équipe (avant le tuto, il n'a que son starter), ou une rencontre ratée dans ce run (elle n'a
// pu compter qu'avec des Balls). Couvre une relance du compagnon après avoir tout vendu. Les liens notés
// ne suffisent pas : le starter et l'équipe d'avant le run en ont aussi.
func pastFirstBall(run *soullink.Run, me string, teamSize int) bool {
	if teamSize > 1 {
		return true
	}
	for _, l := range run.Links {
		if l.Missed[me] {
			return true
		}
	}
	return false
}

// soulBattle : début de combat (BATTLE du pilote). Signale la première rencontre du lieu.
func (p *Player) soulBattle(zone int, kind string, foes []string) {
	p.mu.Lock()
	n := len(p.myTeam)
	p.mu.Unlock()
	p.sl.mu.Lock()
	p.sl.teamSize = n
	msg := p.soulBattleLocked(zone, kind, foes)
	p.sl.mu.Unlock()
	if msg != "" {
		p.Log.Printf("%s", msg)
		p.notify(msg)
	}
}

func (p *Player) soulBattleLocked(zone int, kind string, foes []string) string {
	bt := &slBattle{}
	p.sl.bt = bt
	if kind == "dresseur" || zone < 0 {
		return ""
	}
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	me := p.client.Hello.PeerID
	if run == nil || run.Over {
		return ""
	}
	loc, ok := zones.PlaceOfZone(uint16(zone))
	if !ok {
		return ""
	}
	bt.loc, bt.sure = loc, kind == "horde" || kind == "sauvage"
	place := zones.Place(loc)
	// Avant le tuto de capture (aucune Ball dans le sac et jamais eu) : la rencontre ne compte pas, et le
	// lieu reste libre. Plus de Ball APRÈS en avoir eu (toutes vendues ou lancées) : elle compte quand
	// même, tant pis pour la capture (règles de l'organisateur, 02/12). Nombre inconnu (ancien pilote) :
	// elle compte.
	for _, f := range foes {
		n, err := strconv.Atoi(strings.TrimPrefix(f, "balls:"))
		if err != nil || !strings.HasPrefix(f, "balls:") {
			continue
		}
		if n > 0 {
			p.sl.hadBalls = true
		} else if !p.sl.hadBalls && !pastFirstBall(run, me, p.sl.teamSize) {
			return "Soul Link : pas encore de Poke Balls, cette rencontre de " + place + " ne compte pas"
		}
	}
	if run.Taken(me, loc) {
		if bt.sure {
			return "Soul Link : rencontre de " + place + " deja faite, celle-ci ne compte pas"
		}
		return ""
	}
	var sp uint16
	if len(foes) > 0 {
		fmt.Sscanf(foes[0], "%d:", &sp)
	}
	if run.Dupes && sp != 0 && run.HasSpecies(me, sp) {
		if bt.sure {
			return "Soul Link : " + gametext.Species(sp) + " en double, la rencontre suivante comptera"
		}
		return ""
	}
	bt.first = true
	msg := "Soul Link : 1re rencontre de " + place
	if !bt.sure {
		msg += " (si sauvage)"
	}
	if l := run.Links[loc]; l != nil {
		for _, pl := range run.Players {
			if m := l.Mons[pl]; pl != me && m != nil {
				return msg + ", liee au " + m.Name + " de " + p.nameOf(pl)
			}
		}
	}
	return msg + ", c'est elle qui compte"
}

// soulBattleEnd : fin de combat (BATTLEEND <issue>). Première rencontre sauvage non capturée : notée
// ratée (le lien du lieu est rompu chez les deux). Équipe entière K.O. : fin du run.
func (p *Player) soulBattleEnd(outcome string) {
	p.sl.mu.Lock()
	bt := p.sl.bt
	p.sl.bt = nil
	p.sl.btEnd = time.Now()
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	me := p.client.Hello.PeerID
	if outcome == "capture" { // même écran après une fuite : tranché plus tard (soulCaptureCheck)
		p.Log.Printf("Fin du combat : capture ou fuite (vérifié dans %s)", captureCheck)
	} else {
		p.Log.Printf("Fin du combat : %s", outcome)
	}
	var msg string
	if run != nil && bt != nil && bt.first && outcome == "capture" {
		// Une fuite peut passer par le même écran qu'une capture (vu le 30/11) : sans Pokémon nouveau
		// dans l'équipe ou le PC 20 s après, c'est une rencontre ratée.
		end, loc, id := p.sl.btEnd, bt.loc, run.ID
		time.AfterFunc(captureCheck, func() { p.soulCaptureCheck(end, id, loc) })
	}
	if run != nil {
		if outcome == "perdu" && !run.Over {
			p.mu.Lock()
			team := p.myTeam
			p.mu.Unlock()
			_, key := soullink.NoValid(run, me, team)
			p.client.Emit(soullink.KindWipe, soullink.WipeData{Run: run.ID, Key: key})
		}
		if bt != nil && bt.first && outcome != "capture" && !run.Taken(me, bt.loc) {
			if bt.sure || outcome == "fuite" { // on ne fuit pas un combat de dresseur
				p.client.Emit(soullink.KindMiss, soullink.MissData{Run: run.ID, Loc: bt.loc})
			} else {
				msg = "Soul Link : si c'etait un Pokemon sauvage, menu Soul Link > Rencontre ratee ici"
			}
		}
	}
	p.sl.mu.Unlock()
	if msg != "" {
		p.notify(msg)
	}
	p.soulLinkUpdate(false)
}

// soulFaint : un Pokémon du joueur tombe à 0 PV en combat (BFAINT <ec>) ; noté tout de suite.
func (p *Player) soulFaint(ecHex string) {
	var ec uint32
	if _, err := fmt.Sscanf(ecHex, "%X", &ec); err != nil || ec == 0 {
		return
	}
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	me := p.client.Hello.PeerID
	if run != nil {
		for _, l := range run.Links {
			if m := l.Mons[me]; m != nil && m.EC == ec && !m.Fainted && l.State != soullink.Broken {
				p.client.Emit(soullink.KindFaint, soullink.MonRef{Run: run.ID, EC: ec})
				p.Log.Printf("Soul Link : %s K.O. en combat", m.Name)
			}
		}
	}
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
}

// soulContinue : poursuivre un run terminé (équipe entière K.O.).
func (p *Player) soulContinue() string {
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	var msg string
	switch {
	case run == nil:
		msg = "Aucun run Soul Link en cours."
	case !run.Over:
		msg = "Le run n'est pas termine."
	default:
		p.client.Emit(soullink.KindContinue, soullink.MonRef{Run: run.ID})
		msg = "Le run continue."
	}
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
	return msg
}

// soulBox : Pokémon arrivés dans le PC (BOXNEW du pilote) ; notés comme s'ils arrivaient dans l'équipe.
func (p *Player) soulBox(mons []proto.TeamMon) {
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	me := p.client.Hello.PeerID
	var caught []soullink.CatchData
	if run != nil {
		gift := p.sl.bt == nil && time.Since(p.sl.btEnd) > giftWindow
		for _, o := range soullink.Observe(run, me, mons) {
			d, ok := o.Data.(soullink.CatchData)
			if !ok {
				continue
			}
			d.Gift = d.Gift || gift
			p.client.Emit(soullink.KindCatch, d)
			p.Log.Printf("Soul Link : %s noté (arrivé au PC), rencontré à %s", d.Name, zones.Place(d.Loc))
			caught = append(caught, d)
			p.sl.lastCatch = time.Now()
		}
	}
	if len(caught) > 0 {
		reg = soullink.Build(p.client.Journal.All())
		run = p.activeRun(reg)
		for _, d := range caught {
			if n := p.catchNote(run, d); n != "" {
				p.notify(n + " (PC)")
			}
		}
	}
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
}

// soulCaptureCheck : combat de première rencontre terminé par « capture » sans Pokémon nouveau depuis :
// c'était une fuite, la rencontre est ratée.
func (p *Player) soulCaptureCheck(end time.Time, runID string, loc uint16) {
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := p.activeRun(reg)
	me := p.client.Hello.PeerID
	if run != nil && run.ID == runID && p.sl.lastCatch.Before(end) && !run.Taken(me, loc) {
		p.client.Emit(soullink.KindMiss, soullink.MissData{Run: run.ID, Loc: loc})
		p.Log.Printf("Soul Link : aucun Pokémon capturé à %s, rencontre ratée", zones.Place(loc))
	}
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
}

// applyRandom : rencontres sauvages du run tirées et posées dans le dossier des mods d'Azahar (fabriquées
// depuis le jeu du joueur). Le jeu les charge au prochain lancement.
func (p *Player) applyRandom(seed uint64, opts string, algo int) {
	randMu.Lock()
	defer randMu.Unlock()
	changed, err := p.Randomize(seed, opts, algo)
	switch {
	case err != nil:
		p.Log.Printf("Randomiseur : %v", err)
		p.showChat("Randomiseur impossible : "+err.Error(), true)
	case changed:
		what := "rencontres sauvages tirées"
		if o, err := randomizer.ParseOptions(opts); err == nil && o.NoWild {
			what = "tirage posé (" + o.Describe() + ")"
		}
		p.Log.Printf("Randomiseur : %s pour ce run, prêt pour Azahar", what)
		p.showChat("Tirage aleatoire pret : fermez le jeu dans Azahar et relancez-le", false)
		p.notifyInfo("Tirage aleatoire pret : fermez le jeu dans Azahar et relancez-le")
		p.Log.Printf("@relancer %s", relancerTirage) // bandeau de la fenêtre, jusqu'au prochain lancement du jeu
	}
}

// Bandeau « relancez le jeu » de la fenêtre : le dossier des mods n'est lu qu'au lancement du jeu.
const (
	relancerTirage = "Tirage au hasard installé. Fermez le jeu dans Azahar (« Emulation > Stop ») et relancez-le : sinon rien ne change."
	relancerNormal = "Jeu normal rétabli. Fermez le jeu dans Azahar (« Emulation > Stop ») et relancez-le."
)

// randMu : pose et retrait du tirage l'un après l'autre (un arrêt suivi tout de suite d'un nouveau run).
var randMu sync.Mutex

// removeRandom : plus de run tiré au hasard ; si le tirage en place vient d'un run (arrêté, ou remplacé
// par un run sans tirage), le jeu normal revient. Un tirage posé à la main (coop randomiser) reste.
func (p *Player) removeRandom(reg *soullink.Registry, me string) {
	randMu.Lock()
	defer randMu.Unlock()
	seed := p.RandomInstalled()
	if seed == 0 {
		return
	}
	fromRun := false
	for _, r := range reg.Runs {
		if r.SeedFor(me) == seed {
			fromRun = true
		}
	}
	if !fromRun {
		return
	}
	if ok, err := p.Unrandomize(); err != nil {
		p.Log.Printf("Randomiseur : %v", err)
	} else if ok {
		p.Log.Printf("Randomiseur : run arrêté, rencontres normales rétablies")
		p.showChat("Jeu normal retabli (plus de tirage aleatoire) : fermez le jeu dans Azahar et relancez-le", false)
		p.notifyInfo("Jeu normal retabli (plus de tirage aleatoire) : fermez le jeu dans Azahar et relancez-le")
		p.Log.Printf("@relancer %s", relancerNormal)
	}
}

// soullinkFind : Pokémon du run qui a cet EC (quel que soit son dresseur).
func soullinkFind(run *soullink.Run, ec uint32) *soullink.Mon {
	for _, l := range run.Links {
		for _, m := range l.Mons {
			if m.EC == ec {
				return m
			}
		}
	}
	return nil
}
