package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/soullink"
)

// Étape 2 : textes montrés en jeu (équipe, messages, proximité de l'ami).

// natures : noms français des 25 natures, dans l'ordre du jeu (sans accents : police du plugin).
var natures = [25]string{"Hardi", "Solo", "Brave", "Rigide", "Mauvais", "Assure", "Docile", "Relax", "Malin", "Lache",
	"Timide", "Presse", "Serieux", "Jovial", "Naif", "Modeste", "Doux", "Discret", "Pudique", "Foufou",
	"Calme", "Gentil", "Malpoli", "Prudent", "Bizarre"}

// statusText : statut principal (octet de statut des statistiques PK6).
func statusText(st uint32) string {
	switch {
	case st&7 != 0:
		return "SOM"
	case st&(1<<7) != 0:
		return "TOX"
	case st&(1<<3) != 0:
		return "PSN"
	case st&(1<<4) != 0:
		return "BRU"
	case st&(1<<5) != 0:
		return "GEL"
	case st&(1<<6) != 0:
		return "PAR"
	}
	return ""
}

// teamSummary : une ligne courte pour la ligne BOT (« Grenousse N12 30/34 | ... »).
func teamSummary(team []proto.TeamMon) string {
	line := ""
	for _, m := range team {
		if line != "" {
			line += " | "
		}
		line += fmt.Sprintf("%s N%d %d/%d", m.Name, m.Level, m.HP, m.HPMax)
		if m.HP == 0 && !m.Egg {
			line += " KO"
		}
	}
	return line
}

// monLine : une ligne détaillée par Pokémon pour la page « Équipe » du plugin.
func monLine(m proto.TeamMon) string {
	if m.Egg {
		return "Oeuf"
	}
	s := fmt.Sprintf("%s N%d PV %d/%d", m.Name, m.Level, m.HP, m.HPMax)
	if m.Shiny {
		s += " *"
	}
	if m.HP == 0 {
		s += " KO"
	} else if t := statusText(m.Status); t != "" {
		s += " " + t
	}
	if len(m.Moves) > 0 || m.EC != 0 { // compagnon 0.6 : champs complets
		if int(m.Nature) < len(natures) {
			s += ", " + natures[m.Nature]
		}
		s += fmt.Sprintf(", %d attaque(s)", len(m.Moves))
		if m.Item != 0 {
			s += ", objet tenu"
		}
	}
	return s
}

// teamLines : lignes FTEAM/FMON envoyées au plugin.
func teamLines(team []proto.TeamMon) []string {
	out := []string{fmt.Sprintf("FTEAM %d", len(team))}
	for i, m := range team {
		out = append(out, fmt.Sprintf("FMON %d %s", i, monLine(m)))
	}
	return out
}

// facing : vrai si un joueur en p, tourné selon yaw (0 bas = +z, pi/2 droite = +x), regarde q
// à moins de maxDist unités (une case = 18) et à moins de 50° de son axe.
func facing(p [3]float32, yaw float32, q [3]float32, maxDist float64) bool {
	dx, dz := float64(q[0]-p[0]), float64(q[2]-p[2])
	d := math.Hypot(dx, dz)
	if d > maxDist || math.Abs(float64(q[1]-p[1])) > 20 {
		return false
	}
	if d < 4 { // l'un sur l'autre
		return true
	}
	fx, fz := math.Sin(float64(yaw)), math.Cos(float64(yaw))
	return (dx*fx+dz*fz)/d > math.Cos(50*math.Pi/180)
}

// chatHistory : derniers messages (discussion et emotes), rejoués au plugin quand il se (re)connecte.
type chatHistory struct{ lines []string }

func (h *chatHistory) add(line string) {
	h.lines = append(h.lines, line)
	if len(h.lines) > 6 {
		h.lines = h.lines[len(h.lines)-6:]
	}
}

// recent : un message reçu en rattrapage (journal) n'est notifié en jeu que s'il a moins de 10 minutes.
func recent(at int64) bool { return time.Since(time.UnixMilli(at)) < 10*time.Minute }

// helpText : commandes de la fenêtre coop.
func helpText() string {
	var ids []string
	for _, e := range proto.Emotes {
		ids = append(ids, "/"+e.ID)
	}
	return "Tapez un message puis Entrée pour l'envoyer à l'ami.\n" +
		"Emotes : " + strings.Join(ids, " ") + "\n" +
		"/equipe : équipe de l'ami ; /soullink : registre Soul Link ; /aide : cette aide"
}

// soulLinkStatus : état du dernier run Soul Link, recalculé depuis le journal.
func (p *Player) soulLinkStatus() string {
	r := soullink.Build(p.client.Journal.All())
	if r.Last == "" {
		return "Aucun run Soul Link. « /soullink nouveau » en crée un avec l'ami (pas encore relié au jeu)."
	}
	return r.Runs[r.Last].Summary(p.nameOf)
}

// newSoulLinkRun crée un run avec soi et l'ami.
func (p *Player) newSoulLinkRun() string {
	p.mu.Lock()
	friend := p.friend
	p.mu.Unlock()
	if friend == "" {
		return "Pas d'ami connecté : impossible de créer un run."
	}
	me := p.client.Hello.PeerID
	id := fmt.Sprintf("%s-%d", me[:min(8, len(me))], time.Now().Unix())
	p.client.Emit(soullink.KindRun, soullink.RunData{Run: id, Name: time.Now().Format("02/01 15:04"), Players: []string{me, friend}})
	return "Run Soul Link créé : " + id
}
