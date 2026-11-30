package app

import (
	"fmt"
	"strings"
	"sync"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/soullink"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/zones"
)

// Soul Link relié à l'équipe lue dans le jeu (kit 0.7) : captures et K.O. notés tout seuls, rupture
// d'un lien annoncée en jeu, Pokémon à mettre au PC signalés. Le jeu n'est pas encore modifié.

type soulState struct {
	mu     sync.Mutex      // une seule mise à jour à la fois (pas de capture annoncée deux fois)
	broken map[uint16]bool // lieux rompus déjà annoncés (nil = pas encore initialisé)
	sent   string          // dernières lignes envoyées au plugin
	block  string          // dernière ligne SLBLOCK envoyée au pilote
}

func init() { soullink.PlaceName = zones.Place }

// soulLinkUpdate : à chaque équipe reçue du pilote (fromTeam) et à chaque événement Soul Link.
func (p *Player) soulLinkUpdate(fromTeam bool) {
	p.sl.mu.Lock()
	defer p.sl.mu.Unlock()
	p.mu.Lock()
	team := p.myTeam
	p.mu.Unlock()
	me := p.client.Hello.PeerID
	reg := soullink.Build(p.client.Journal.All())
	run := reg.Runs[reg.Last]
	if fromTeam && run != nil && team != nil {
		outs := soullink.Observe(run, me, team)
		for _, o := range outs {
			p.client.Emit(o.Kind, o.Data)
			switch d := o.Data.(type) {
			case soullink.CatchData:
				p.Log.Printf("Soul Link : %s noté, rencontré à %s", d.Name, zones.Place(d.Loc))
			case soullink.MonRef:
				p.Log.Printf("Soul Link : K.O. noté (%08X)", d.EC)
			}
		}
		if len(outs) > 0 {
			reg = soullink.Build(p.client.Journal.All())
			run = reg.Runs[reg.Last]
		}
	}
	if run == nil {
		p.sendSoulLines([]string{"Aucun run Soul Link. Dans la fenetre coop : /soullink nouveau"})
		return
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
			msg := fmt.Sprintf("Soul Link : lien rompu a %s (%s)", zones.Place(loc), l.Cause)
			if m := l.Mons[me]; m != nil {
				msg += ", mets " + m.Name + " au PC"
			}
			p.Log.Printf("%s", msg)
			p.showChat(msg, true)
		}
		p.sl.broken = now
	}
	p.sendSoulLines(p.soulLines(run, me, team))
	if p.SoulBlock && p.br != nil {
		line := "SLBLOCK"
		for _, w := range soullink.Warnings(run, me, team) {
			line += fmt.Sprintf(" %08X", w.EC)
		}
		if line != p.sl.block {
			p.sl.block = line
			p.br.Send(line)
		}
	}
}

// soulApplied : le pilote a mis un Pokémon à 0 PV (SLAPPLIED <ec>) ; noté une fois dans le journal.
func (p *Player) soulApplied(ecHex string) {
	var ec uint32
	if _, err := fmt.Sscanf(ecHex, "%X", &ec); err != nil {
		return
	}
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	run := reg.Runs[reg.Last]
	if run != nil {
		for _, l := range run.Links {
			if m := l.Mons[p.client.Hello.PeerID]; m != nil && m.EC == ec && !m.Applied && l.State == soullink.Broken {
				p.client.Emit(soullink.KindApplied, soullink.MonRef{Run: run.ID, EC: ec})
				p.Log.Printf("Soul Link : %s rendu inutilisable dans le jeu (0 PV)", m.Name)
			}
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
		lines = append(lines, fmt.Sprintf("%s : %s | %s", zones.Place(loc), l.State, strings.Join(who, ", ")))
	}
	return lines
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
	run := reg.Runs[reg.Last]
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
