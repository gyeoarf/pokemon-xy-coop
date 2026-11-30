// Package soullink : registre Soul Link, recalculé à l'identique chez chaque joueur à partir du
// journal d'événements partagé (internal/journal, synchronisé à chaque connexion).
//
// Pas de serveur central et pas d'état à part : le registre est une fonction pure des événements.
// Deux joueurs qui ont le même journal ont donc le même registre, quel que soit l'ordre d'arrivée
// des événements (tri par (at, origin, n)). Le compagnon le nourrit avec l'équipe lue dans le jeu (Observe) ; le jeu lui-même n'est pas encore modifié : le joueur met au PC les Pokémon signalés (Warnings).
//
// Règles (Soul Link Nuzlocke) :
//   - Un « run » réunit des joueurs (événement sl_run).
//   - Sur chaque lieu, seule la première rencontre de chaque joueur compte (sl_catch, ou sl_miss si
//     elle est ratée). Les Pokémon capturés au même lieu par les joueurs forment un lien.
//   - Si un Pokémon du lien tombe K.O. (sl_faint) ou si une rencontre du lieu est ratée, le lien est
//     rompu : tous les Pokémon du lien deviennent inutilisables, y compris ceux capturés plus tard.
//   - Le jeu applique la sanction après le combat (jamais pendant) et le signale (sl_applied).
package soullink

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// Types d'événements du journal.
const (
	KindRun     = "sl_run"     // RunData : création d'un run
	KindCatch   = "sl_catch"   // CatchData : première capture d'un joueur sur un lieu
	KindMiss    = "sl_miss"    // MissData : première rencontre ratée (K.O., fuite) sur un lieu
	KindFaint   = "sl_faint"   // MonRef : Pokémon K.O.
	KindApplied = "sl_applied" // MonRef : le jeu a rendu ce Pokémon inutilisable
)

type RunData struct {
	Run     string   `json:"run"`
	Name    string   `json:"name,omitempty"`
	Players []string `json:"players"` // peer_id
}

type CatchData struct {
	Run     string `json:"run"`
	Loc     uint16 `json:"loc"` // lieu de rencontre (champ « met » du Pokémon)
	EC      uint32 `json:"ec"`  // identifiant stable du Pokémon
	Species uint16 `json:"sp"`
	Name    string `json:"name,omitempty"`
}

type MissData struct {
	Run string `json:"run"`
	Loc uint16 `json:"loc"`
}

type MonRef struct {
	Run string `json:"run"`
	EC  uint32 `json:"ec"`
}

type Mon struct {
	Player  string
	EC      uint32
	Species uint16
	Name    string
	Fainted bool // K.O. lui-même
	Applied bool // rendu inutilisable dans le jeu
}

type LinkState int

const (
	Waiting LinkState = iota // tous les joueurs n'ont pas encore leur rencontre sur ce lieu
	Alive
	Broken
)

func (s LinkState) String() string {
	return [...]string{"en attente", "vivant", "rompu"}[s]
}

type Link struct {
	Loc    uint16
	Mons   map[string]*Mon // par joueur
	Missed map[string]bool // rencontre ratée, par joueur
	State  LinkState
	Cause  string // pourquoi le lien est rompu
}

type Run struct {
	ID       string
	Name     string
	Players  []string
	Links    map[uint16]*Link
	Ignored  []string          // événements écartés (doublon de lieu, joueur hors run...), pour le diagnostic
	Seen     map[uint32]bool   // tout Pokémon déjà annoncé (sl_catch), retenu ou non
	Rejected map[uint32]string // capture écartée (pas la première rencontre du lieu) -> joueur
}

type Registry struct {
	Runs map[string]*Run
	Last string // run le plus récent
}

// Build recalcule le registre à partir des événements (ordre indifférent, doublons tolérés).
func Build(events []proto.Event) *Registry {
	evs := append([]proto.Event{}, events...)
	sort.Slice(evs, func(i, j int) bool {
		a, b := evs[i], evs[j]
		if a.At != b.At {
			return a.At < b.At
		}
		if a.Origin != b.Origin {
			return a.Origin < b.Origin
		}
		return a.N < b.N
	})
	r := &Registry{Runs: map[string]*Run{}}
	seen := map[string]bool{}
	for _, ev := range evs {
		key := fmt.Sprintf("%s/%d", ev.Origin, ev.N)
		if seen[key] || !strings.HasPrefix(ev.Kind, "sl_") {
			continue
		}
		seen[key] = true
		r.apply(ev)
	}
	return r
}

func (r *Registry) apply(ev proto.Event) {
	var head struct {
		Run string `json:"run"`
	}
	if json.Unmarshal(ev.Data, &head) != nil || head.Run == "" {
		return
	}
	if ev.Kind == KindRun {
		var d RunData
		if json.Unmarshal(ev.Data, &d) != nil || r.Runs[d.Run] != nil || len(d.Players) < 2 {
			return
		}
		r.Runs[d.Run] = &Run{ID: d.Run, Name: d.Name, Players: d.Players, Links: map[uint16]*Link{},
			Seen: map[uint32]bool{}, Rejected: map[uint32]string{}}
		r.Last = d.Run
		return
	}
	run := r.Runs[head.Run]
	if run == nil {
		return // run inconnu (son événement de création n'est pas encore arrivé : il sera recalculé)
	}
	if !run.member(ev.Origin) {
		run.Ignored = append(run.Ignored, fmt.Sprintf("%s : joueur hors du run", ev.Kind))
		return
	}
	switch ev.Kind {
	case KindCatch:
		var d CatchData
		if json.Unmarshal(ev.Data, &d) != nil {
			return
		}
		already := run.Seen[d.EC]
		run.Seen[d.EC] = true
		if already || run.find(d.EC) != nil {
			run.Ignored = append(run.Ignored, fmt.Sprintf("capture déjà connue (%08X)", d.EC))
			return
		}
		l := run.link(d.Loc)
		if l.Mons[ev.Origin] != nil || l.Missed[ev.Origin] {
			run.Ignored = append(run.Ignored, fmt.Sprintf("lieu %d : pas la première rencontre de %s", d.Loc, ev.Origin))
			run.Rejected[d.EC] = ev.Origin
			return
		}
		l.Mons[ev.Origin] = &Mon{Player: ev.Origin, EC: d.EC, Species: d.Species, Name: d.Name}
	case KindMiss:
		var d MissData
		if json.Unmarshal(ev.Data, &d) != nil {
			return
		}
		l := run.link(d.Loc)
		if l.Mons[ev.Origin] != nil || l.Missed[ev.Origin] {
			return
		}
		l.Missed[ev.Origin] = true
		if l.State != Broken {
			l.State, l.Cause = Broken, "rencontre ratée"
		}
	case KindFaint, KindApplied:
		var d MonRef
		if json.Unmarshal(ev.Data, &d) != nil {
			return
		}
		m := run.find(d.EC)
		if m == nil || m.Player != ev.Origin {
			return
		}
		if ev.Kind == KindApplied {
			m.Applied = true
			return
		}
		m.Fainted = true
		if l := run.linkOf(d.EC); l != nil && l.State != Broken {
			l.State, l.Cause = Broken, "K.O. de "+m.Name
		}
	}
	for _, l := range run.Links {
		if l.State == Waiting && len(l.Mons) == len(run.Players) {
			l.State = Alive
		}
	}
}

func (run *Run) member(p string) bool {
	for _, q := range run.Players {
		if q == p {
			return true
		}
	}
	return false
}

func (run *Run) link(loc uint16) *Link {
	l := run.Links[loc]
	if l == nil {
		l = &Link{Loc: loc, Mons: map[string]*Mon{}, Missed: map[string]bool{}}
		run.Links[loc] = l
	}
	return l
}

func (run *Run) find(ec uint32) *Mon {
	if l := run.linkOf(ec); l != nil {
		for _, m := range l.Mons {
			if m.EC == ec {
				return m
			}
		}
	}
	return nil
}

func (run *Run) linkOf(ec uint32) *Link {
	for _, l := range run.Links {
		for _, m := range l.Mons {
			if m.EC == ec {
				return l
			}
		}
	}
	return nil
}

// ToApply : Pokémon de ce joueur qui doivent devenir inutilisables (lien rompu) et ne le sont pas encore.
// Le jeu les applique après le combat, puis émet sl_applied.
func (run *Run) ToApply(player string) []*Mon {
	var out []*Mon
	for _, loc := range run.Locs() {
		l := run.Links[loc]
		if m := l.Mons[player]; m != nil && l.State == Broken && !m.Applied {
			out = append(out, m)
		}
	}
	return out
}

// Locs : lieux triés (affichage stable).
func (run *Run) Locs() []uint16 {
	var locs []uint16
	for loc := range run.Links {
		locs = append(locs, loc)
	}
	sort.Slice(locs, func(i, j int) bool { return locs[i] < locs[j] })
	return locs
}

// PlaceName : nom d'un lieu de rencontre (le compagnon y met les noms lus dans le jeu du joueur).
var PlaceName = func(loc uint16) string { return fmt.Sprintf("lieu %d", loc) }

// Summary : texte lisible du run (fenêtre coop). names donne le nom d'un peer_id.
func (run *Run) Summary(names func(string) string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Run %s", run.Name)
	var ps []string
	for _, p := range run.Players {
		ps = append(ps, names(p))
	}
	fmt.Fprintf(&b, " (%s) : %d lieu(x)\n", strings.Join(ps, ", "), len(run.Links))
	for _, loc := range run.Locs() {
		l := run.Links[loc]
		fmt.Fprintf(&b, "  %s, %s", PlaceName(loc), l.State)
		if l.Cause != "" {
			fmt.Fprintf(&b, " (%s)", l.Cause)
		}
		for _, p := range run.Players {
			if m := l.Mons[p]; m != nil {
				fmt.Fprintf(&b, " | %s : %s", names(p), m.Name)
			} else if l.Missed[p] {
				fmt.Fprintf(&b, " | %s : raté", names(p))
			}
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// Out : événement à émettre dans le journal.
type Out struct {
	Kind string
	Data any
}

// Observe compare l'équipe lue dans le jeu au registre et renvoie les événements à émettre :
//   - sl_catch pour un Pokémon jamais annoncé (pas un œuf, pas échangé, lieu de rencontre connu) ;
//   - sl_faint pour un Pokémon du run à 0 PV.
//
// Fonction pure : le compagnon l'appelle à chaque équipe reçue ; une fois l'événement journalisé, le
// registre recalculé ne le redemande plus.
func Observe(run *Run, me string, team []proto.TeamMon) []Out {
	if run == nil || !run.member(me) {
		return nil
	}
	var out []Out
	for _, m := range team {
		if m.EC == 0 || m.Egg {
			continue
		}
		if !run.Seen[m.EC] {
			if m.HT || m.MetLoc == 0 {
				continue
			}
			out = append(out, Out{KindCatch, CatchData{Run: run.ID, Loc: m.MetLoc, EC: m.EC, Species: m.Species, Name: m.Name}})
			continue
		}
		// Lien déjà rompu : 0 PV vient du blocage (ou le lien est fini), ce n'est pas un nouveau K.O.
		if l := run.linkOf(m.EC); l != nil && l.State == Broken {
			continue
		}
		if mon := run.find(m.EC); mon != nil && mon.Player == me && !mon.Fainted && m.HPMax > 0 && m.HP == 0 {
			out = append(out, Out{KindFaint, MonRef{Run: run.ID, EC: m.EC}})
		}
	}
	return out
}

// Warning : Pokémon de l'équipe qu'il ne faut plus utiliser.
type Warning struct {
	EC      uint32
	Name    string
	Loc     uint16
	Reason  string // « lien rompu (K.O. de X) » ou « pas la première rencontre du lieu »
	Applied bool   // déjà rendu inutilisable dans le jeu (sl_applied)
}

// Warnings : Pokémon de l'équipe de me qui sont dans un lien rompu, ou dont la capture ne compte pas.
// Tant que le jeu n'est pas modifié (étape 3), c'est au joueur de les mettre au PC.
func Warnings(run *Run, me string, team []proto.TeamMon) []Warning {
	if run == nil {
		return nil
	}
	var out []Warning
	for _, m := range team {
		if m.EC == 0 {
			continue
		}
		if l := run.linkOf(m.EC); l != nil && l.State == Broken {
			if mon := l.Mons[me]; mon != nil && mon.EC == m.EC {
				out = append(out, Warning{EC: m.EC, Name: m.Name, Loc: l.Loc, Reason: "lien rompu (" + l.Cause + ")", Applied: mon.Applied})
			}
		} else if run.Rejected[m.EC] == me {
			out = append(out, Warning{EC: m.EC, Name: m.Name, Loc: m.MetLoc, Reason: "pas la première rencontre du lieu"})
		}
	}
	return out
}

// Broken : lieux dont le lien est rompu (pour annoncer une rupture une seule fois).
func (run *Run) Broken() map[uint16]bool {
	out := map[uint16]bool{}
	for loc, l := range run.Links {
		if l.State == Broken {
			out[loc] = true
		}
	}
	return out
}
