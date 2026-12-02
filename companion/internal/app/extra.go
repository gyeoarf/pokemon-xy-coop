package app

import (
	crand "crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gametext"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/randomizer"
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

// teamLines : lignes FTEAM, puis par Pokémon FMON (texte, plugins 0.6/0.7), FMOND (champs pour l'écran
// d'équipe) et FMONX (détail du Pokémon choisi, écran du haut).
func teamLines(team []proto.TeamMon) []string {
	out := []string{fmt.Sprintf("FTEAM %d", len(team))}
	for i, m := range team {
		out = append(out, fmt.Sprintf("FMON %d %s", i, monLine(m)))
		out = append(out, monData(i, m), fmt.Sprintf("FMONX %d %s", i, monDetail(m)))
	}
	return out
}

// monData : FMOND <i> <espèce> <niveau> <pv> <pvmax> <sexe 0/1/2> <statut> <chromatique 0/1> <œuf 0/1> <nom>
func monData(i int, m proto.TeamMon) string {
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	st := statusText(m.Status)
	if st == "" {
		st = "-"
	}
	if m.HP == 0 && m.HPMax > 0 && !m.Egg {
		st = "KO"
	}
	name := m.Name
	if m.Egg {
		name = "Oeuf"
	}
	return fmt.Sprintf("FMOND %d %d %d %d %d %d %s %d %d %s", i, m.Species, m.Level, m.HP, m.HPMax, m.Gender, st, b(m.Shiny), b(m.Egg), name)
}

// monDetail : texte de l'écran du haut, morceaux séparés par « | » (une ligne chacun).
func monDetail(m proto.TeamMon) string {
	if m.Egg {
		return "Oeuf | Il eclora bientot ?"
	}
	parts := []string{gametext.Species(m.Species)}
	if m.Name != "" && m.Name != parts[0] {
		parts[0] = m.Name + " (" + parts[0] + ")"
	}
	parts = append(parts, fmt.Sprintf("N. %d   PV %d / %d", m.Level, m.HP, m.HPMax))
	if m.EC != 0 || len(m.Moves) > 0 { // compagnon 0.6 et plus : champs complets
		nat := ""
		if int(m.Nature) < len(natures) {
			nat = natures[m.Nature]
		}
		parts = append(parts, "Nature : "+gametext.Nature(m.Nature, nat), "Talent : "+gametext.Ability(m.Ability), "Objet : "+gametext.Item(m.Item))
		for _, mv := range m.Moves {
			parts = append(parts, "- "+gametext.Move(mv))
		}
	}
	if m.Shiny {
		parts = append(parts, "Chromatique")
	}
	return strings.Join(parts, " | ")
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

// alert : problème qui empêche de jouer ensemble (version, refus de l'hôte), en bandeau dans la fenêtre
// Coop X/Y (ligne « @alerte <texte> »), sinon dans le journal.
func (p *Player) alert(msg string) {
	if p.Window {
		p.Log.Printf("@alerte %s", msg)
	} else {
		p.Log.Printf("ATTENTION : %s", msg)
	}
}

// helpText : commandes de la fenêtre coop.
func init() {
	soullink.DescribeRand = func(s string) string {
		o, err := randomizer.ParseOptions(s)
		if err != nil || o.Describe() == "" {
			return s
		}
		return o.Describe()
	}
}

func helpText() string {
	var ids []string
	for _, e := range proto.Emotes {
		ids = append(ids, "/"+e.ID)
	}
	return "Tapez un message puis Entrée pour l'envoyer à l'ami.\n" +
		"Emotes : " + strings.Join(ids, " ") + "\n" +
		"/equipe : équipe de l'ami ; /soullink : registre Soul Link ;\n" +
		"/soullink nouveau : nouveau run avec l'ami (clause doublons et dons à part ; « /soullink nouveau sans-doublons dons-au-lieu » pour les retirer ;\n" +
		"  « aleatoire » : Pokémon sauvages tirés au hasard, les mêmes pour les deux ; « aleatoire-chacun » : différents pour chacun ;\n" +
		"  avec « base » (formes de base seulement), « stade » (même stade d'évolution), « legendaires » (légendaires possibles), « dresseurs », « starters » (starters, dons et Pokémon fixes ; starters parmi les formes de base à trois stades), « starters-hasard » (pareil, starters complètement au hasard), « ct » (contenu des CT), « objets » (objets au sol et cachés mélangés), « apprenants » (qui peut apprendre chaque CT) ou « apprenants-famille » (pareil, gardé par les évolutions), « talents » ou « talents-famille », « attaques » (attaques apprises par niveau), « fixes-inchanges » ou « fixes-legendaires » (légendaires fixes, avec starters), « megas-gardees » ou « megas-echange » (Pokémon de dresseur qui méga-évoluent) ; « sans-sauvages » garde les Pokémon sauvages du jeu) ;\n" +
		"/soullink rate : rencontre ratée sur la carte où vous êtes ; /soullink continuer : poursuivre un run terminé ;\n" +
		"/suiveur cacher ou /suiveur montrer : votre Pokémon qui suit (aussi dans le menu Coop du jeu, touche Select) ; /aide : cette aide"
}

// soulLinkStatus : état du dernier run Soul Link, recalculé depuis le journal.
func (p *Player) soulLinkStatus() string {
	r := soullink.Build(p.client.Journal.All())
	if r.Last == "" {
		return "Aucun run Soul Link. « /soullink nouveau » en crée un avec l'ami : captures et K.O. sont ensuite notés tout seuls."
	}
	return r.Runs[r.Last].Summary(p.nameOf)
}

// newSeed : graine du randomiseur (jamais 0, qui veut dire « jeu normal »).
func newSeed() uint64 {
	var b [8]byte
	crand.Read(b[:])
	s := binary.LittleEndian.Uint64(b[:])
	if s == 0 {
		s = 1
	}
	return s
}

// newSoulLinkRun crée un run avec soi et tous les joueurs présents (l'ami, et à 3 ou 4 les autres :
// un lien se forme quand chacun a capturé au même lieu). Options : sans-doublons, dons-au-lieu (par
// défaut, clause doublons et dons dans un lien à part).
func (p *Player) newSoulLinkRun(opts []string) string {
	p.mu.Lock()
	friend := p.friend
	players := []string{}
	if friend != "" {
		players = append(players, friend)
	}
	for _, id := range p.others() {
		if id != friend {
			players = append(players, id)
		}
	}
	p.mu.Unlock()
	if friend == "" {
		return "Pas d'ami connecté : impossible de créer un run."
	}
	me := p.client.Hello.PeerID
	id := fmt.Sprintf("%s-%d", me[:min(8, len(me))], time.Now().Unix())
	d := soullink.RunData{Run: id, Name: time.Now().Format("02/01 15:04"), Players: append([]string{me}, players...), Dupes: true, GiftsApart: true}
	for _, o := range opts {
		switch o {
		case "sans-doublons", "sans-doublon":
			d.Dupes = false
		case "doublons":
			d.Dupes = true
		case "dons-au-lieu":
			d.GiftsApart = false
		case "dons-a-part", "dons-à-part":
			d.GiftsApart = true
		case "paires-libres":
			d.Pairs = ""
		case "paires-avertissement":
			d.Pairs = "avertissement"
		case "paires-strictes", "paires-strict":
			d.Pairs = "strict"
		case "aleatoire", "aléatoire", "random":
			d.Seed = newSeed()
		case "aleatoire-chacun", "aléatoire-chacun", "random-chacun":
			d.Seed, d.SeedEach = newSeed(), true
		case "base", "stade", "legendaires", "légendaires", "dresseurs", "starters", "starters-hasard", "dons", "ct", "objets", "apprenants", "apprenants-famille", "histoire", "talents", "talents-famille", "attaques", "fixes-inchanges", "fixes-legendaires", "megas-gardees", "megas-echange", "sans-sauvages":
			ro, _ := randomizer.ParseOptions(d.RandOpts + " " + o)
			d.RandOpts = ro.String()
		default:
			return "Option inconnue : " + o + " (sans-doublons, dons-au-lieu, paires-avertissement, paires-strictes, aleatoire, aleatoire-chacun, base, stade, legendaires, dresseurs, starters, starters-hasard, ct, objets, apprenants, apprenants-famille, talents, talents-famille, attaques, fixes-inchanges, fixes-legendaires, megas-gardees, megas-echange, sans-sauvages)"
		}
	}
	if d.Seed != 0 {
		d.Algo = randomizer.Algo // tirage figé pour tout le run, même après une mise à jour du kit
	}
	p.client.Emit(soullink.KindRun, d)
	if d.Seed == 0 && d.RandOpts != "" {
		return "Les options base, stade, legendaires, dresseurs, starters, ct, objets, apprenants, talents et attaques vont avec aleatoire ou aleatoire-chacun."
	}
	run := &soullink.Run{Dupes: d.Dupes, Gifts: d.GiftsApart, Seed: d.Seed, SeedEach: d.SeedEach, RandOpts: d.RandOpts}
	// Les joueurs du run sont nommés : un ami en pleine reconnexion à ce moment-là n'en fait pas partie,
	// l'organisateur doit pouvoir le voir tout de suite (et recréer le run).
	names := make([]string, 0, len(players))
	for _, pl := range players {
		names = append(names, p.nameOf(pl)) // nameOf prend p.mu
	}
	return "Run Soul Link créé avec " + joinNames(names) + " : " + id + run.Options()
}
