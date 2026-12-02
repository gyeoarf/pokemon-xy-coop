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
//   - Règles choisies par l'organisateur le 30/11 : un Pokémon chromatique se capture toujours, hors lien
//     (bonus) ; clause doublons réglable au début du run (une espèce déjà capturée par ce joueur ne
//     compte pas et laisse le lieu libre) ; dons, œufs et fossiles comptent pour le lieu où on les reçoit,
//     dans un lien à part « Don » si le run le demande (ils ne prennent pas la place de la rencontre
//     sauvage) ; toute l'équipe K.O. termine le run (sl_wipe), qu'on peut continuer (sl_continue).
package soullink

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// Types d'événements du journal.
const (
	KindRun      = "sl_run"      // RunData : création d'un run
	KindCatch    = "sl_catch"    // CatchData : première capture d'un joueur sur un lieu
	KindMiss     = "sl_miss"     // MissData : première rencontre ratée (K.O., fuite) sur un lieu
	KindFaint    = "sl_faint"    // MonRef : Pokémon K.O.
	KindApplied  = "sl_applied"  // MonRef : le jeu a rendu ce Pokémon inutilisable
	KindWipe     = "sl_wipe"     // WipeData : plus aucun Pokémon valide dans l'équipe du joueur, fin du run
	KindContinue = "sl_continue" // MonRef (EC 0) : le run continue malgré tout
	KindStop     = "sl_stop"     // MonRef (EC 0) : run arrêté (plus aucun run en cours)
	KindImport   = "sl_import"   // ImportData : run repris (fichier exporté ou ancien run), de nouveau en cours
	KindApart    = "sl_apart"    // MonRef : mis à 0 PV, son partenaire n'était pas dans l'équipe de l'ami (paires strictes)
	KindTogether = "sl_together" // MonRef : ce Pokémon a de nouveau des PV (soigné), il n'est plus tenu à l'écart
)

// GiftFlag : bit ajouté au lieu d'un lien « Don » (dons, œufs, fossiles reçus à ce lieu).
const GiftFlag = 0x8000

type RunData struct {
	Run     string   `json:"run"`
	Name    string   `json:"name,omitempty"`
	Players []string `json:"players"` // peer_id
	// Options choisies à la création (absentes = désactivées, comme les runs d'avant le 30/11).
	Dupes      bool `json:"dupes,omitempty"` // clause doublons
	GiftsApart bool `json:"gifts,omitempty"` // dons dans un lien à part
	// Randomiseur de coop (rencontres sauvages) : 0 = jeu normal. SeedEach : une graine par joueur
	// (rencontres différentes), sinon la même pour tous (rencontres identiques).
	Seed     uint64 `json:"seed,omitempty"`
	SeedEach bool   `json:"seed_each,omitempty"`
	RandOpts string `json:"rand,omitempty"` // options du tirage (randomizer.Options : base, stade, legendaires)
	// Algo : version du tirage à la création (randomizer.Algo), gardée pour tout le run, même après une
	// mise à jour du kit. 0 = run d'avant le 01/12 (randomizer.LegacyAlgo).
	Algo int `json:"algo,omitempty"`
	// Paires (choix de l'organisateur, 01/12) : "" libre (et runs d'avant), "avertissement" (paires
	// séparées signalées), "strict" (un Pokémon dont le partenaire n'est pas dans l'équipe de l'ami est
	// mis à 0 PV, hors combat).
	Pairs string `json:"pairs,omitempty"`
}

type CatchData struct {
	Run     string `json:"run"`
	Loc     uint16 `json:"loc"` // lieu de rencontre (champ « met » du Pokémon)
	EC      uint32 `json:"ec"`  // identifiant stable du Pokémon
	Species uint16 `json:"sp"`
	Name    string `json:"name,omitempty"`
	Shiny   bool   `json:"shiny,omitempty"` // chromatique : hors lien, toujours utilisable
	Gift    bool   `json:"gift,omitempty"`  // reçu sans combat (don, œuf, fossile)
	// Before : déjà dans l'équipe à la création du run (première équipe vue de ce joueur) ; KO : à 0 PV
	// à ce moment-là. Un tel Pokémon qui ne peut pas être lié (lieu déjà pris, doublon, K.O. d'avant)
	// reste hors lien et utilisable : personne ne perd de Pokémon en lançant un run (choix A, 02/12).
	Before bool `json:"before,omitempty"`
	KO     bool `json:"ko,omitempty"`
}

// WhyBefore : raison notée pour un Pokémon d'avant le run gardé hors lien.
const WhyBefore = "d'avant le run"

type MissData struct {
	Run string `json:"run"`
	Loc uint16 `json:"loc"`
}

// WipeData : fin du run. Key identifie l'équipe à ce moment (pour ne pas l'annoncer deux fois).
type WipeData struct {
	Run string `json:"run"`
	Key string `json:"key,omitempty"`
}

type MonRef struct {
	Run string `json:"run"`
	EC  uint32 `json:"ec"`
	HP  uint16 `json:"hp,omitempty"` // sl_apart : PV qu'il avait, rendus au retour du partenaire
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
	Why      map[uint32]string // raison de l'écart
	Bonus    map[uint32]string // chromatique capturé hors lien -> joueur
	Dupes    bool
	Gifts    bool
	Seed     uint64
	SeedEach bool
	RandOpts string
	Algo     int               // version du tirage (0 = run d'avant le 01/12)
	Pairs    string            // "", "avertissement" ou "strict"
	Apart    map[uint32]bool   // mis à 0 PV par la règle stricte des paires (pas un K.O.)
	ApartHP  map[uint32]uint16 // PV qu'il avait avant (à rendre quand le partenaire revient)
	Created  int64             // heure de création (ms Unix, horloge du créateur)
	Resumed  int64             // dernière reprise par import (ms Unix), 0 sinon
	Over     bool              // toute l'équipe d'un joueur est K.O. (et personne n'a choisi de continuer)
	OverWhy  string            // qui a perdu son équipe
	Wipes    int               // nombre de fois où une équipe entière est tombée
	WipeKey  map[string]string // par joueur : équipe au moment de sa dernière fin de run
}

type Registry struct {
	Runs map[string]*Run
	Last string // run le plus récent
}

// Build recalcule le registre à partir des événements (ordre indifférent, doublons tolérés).
func Build(events []proto.Event) *Registry {
	evs := append([]proto.Event{}, events...)
	// Run repris d'un fichier : ses événements d'origine (gardés dans l'import) comptent à leur place,
	// une seule fois même si le journal les a aussi.
	for _, ev := range events {
		if ev.Kind == KindImport {
			var d ImportData
			if json.Unmarshal(ev.Data, &d) == nil {
				evs = append(evs, ofRun(d.Events, d.Run)...)
			}
		}
	}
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
		key := fmt.Sprintf("%s/%d/%d", ev.Origin, ev.N, ev.At) // l'heure aussi : un journal refait reprend ses numéros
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
	if ev.Kind == KindImport {
		var d ImportData
		json.Unmarshal(ev.Data, &d)
		if run := r.Runs[d.Run]; run != nil && run.member(ev.Origin) {
			r.Last, run.Resumed = run.ID, ev.At
		}
		return
	}
	if ev.Kind == KindRun {
		var d RunData
		if json.Unmarshal(ev.Data, &d) != nil || r.Runs[d.Run] != nil || len(d.Players) < 2 {
			return
		}
		r.Runs[d.Run] = &Run{ID: d.Run, Name: d.Name, Players: d.Players, Links: map[uint16]*Link{},
			Seen: map[uint32]bool{}, Rejected: map[uint32]string{}, Why: map[uint32]string{}, Bonus: map[uint32]string{}, WipeKey: map[string]string{},
			Dupes: d.Dupes, Gifts: d.GiftsApart, Seed: d.Seed, SeedEach: d.SeedEach, RandOpts: d.RandOpts, Algo: d.Algo, Created: ev.At,
			Pairs: d.Pairs, Apart: map[uint32]bool{}, ApartHP: map[uint32]uint16{}}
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
		if d.Shiny {
			run.Bonus[d.EC] = ev.Origin
			return
		}
		loc := d.Loc
		if d.Gift && run.Gifts {
			loc |= GiftFlag
		}
		if d.Before && (d.KO || run.Taken(ev.Origin, loc) || run.Dupes && d.Species != 0 && run.HasSpecies(ev.Origin, d.Species)) {
			run.Bonus[d.EC] = ev.Origin
			run.Why[d.EC] = WhyBefore
			return
		}
		if l := run.Links[loc]; l != nil && (l.Mons[ev.Origin] != nil || l.Missed[ev.Origin]) {
			run.Ignored = append(run.Ignored, fmt.Sprintf("lieu %d : pas la première rencontre de %s", loc, ev.Origin))
			run.Rejected[d.EC] = ev.Origin
			run.Why[d.EC] = "pas la première rencontre du lieu"
			return
		}
		if run.Dupes && d.Species != 0 && run.HasSpecies(ev.Origin, d.Species) {
			run.Ignored = append(run.Ignored, fmt.Sprintf("lieu %d : doublon de %s", loc, ev.Origin))
			run.Rejected[d.EC] = ev.Origin
			run.Why[d.EC] = "doublon, le lieu reste libre"
			return
		}
		run.link(loc).Mons[ev.Origin] = &Mon{Player: ev.Origin, EC: d.EC, Species: d.Species, Name: d.Name}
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
	case KindApart, KindTogether:
		var d MonRef
		if json.Unmarshal(ev.Data, &d) == nil && run.find(d.EC) != nil {
			run.Apart[d.EC] = ev.Kind == KindApart
			if ev.Kind == KindApart {
				run.ApartHP[d.EC] = d.HP
			} else {
				delete(run.ApartHP, d.EC)
			}
		}
	case KindWipe:
		var d WipeData
		json.Unmarshal(ev.Data, &d)
		run.Over, run.OverWhy = true, ev.Origin
		run.Wipes++
		if d.Key != "" {
			run.WipeKey[ev.Origin] = d.Key
		}
	case KindContinue:
		run.Over = false
	case KindStop:
		if r.Last == run.ID {
			r.Last = ""
		}
	case KindFaint, KindApplied:
		var d MonRef
		if json.Unmarshal(ev.Data, &d) != nil {
			return
		}
		// Émis par celui qui a le Pokémon en main : son dresseur, ou l'autre joueur après un échange.
		m := run.find(d.EC)
		if m == nil || !run.member(ev.Origin) {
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

// SeedFor : graine du randomiseur pour ce joueur (0 = jeu normal).
func (run *Run) SeedFor(player string) uint64 {
	if run.Seed == 0 || !run.SeedEach {
		return run.Seed
	}
	h := fnv.New64a()
	h.Write([]byte(player))
	s := run.Seed ^ h.Sum64()
	if s == 0 {
		s = 1
	}
	return s
}

// HasSpecies : le joueur a déjà capturé cette espèce dans le run (clause doublons ; K.O. compris).
func (run *Run) HasSpecies(player string, sp uint16) bool {
	for _, l := range run.Links {
		if m := l.Mons[player]; m != nil && m.Species == sp {
			return true
		}
	}
	return false
}

// started : le joueur a déjà quelque chose dans le run (capture, rencontre ratée, capture écartée ou
// gardée hors lien) ; sinon la prochaine équipe vue est celle d'avant le run.
func (run *Run) started(p string) bool {
	for _, l := range run.Links {
		if l.Mons[p] != nil || l.Missed[p] {
			return true
		}
	}
	for _, who := range run.Rejected {
		if who == p {
			return true
		}
	}
	for _, who := range run.Bonus {
		if who == p {
			return true
		}
	}
	return false
}

// Taken : le joueur a déjà sa rencontre (capture ou ratée) sur ce lieu.
func (run *Run) Taken(player string, loc uint16) bool {
	l := run.Links[loc]
	return l != nil && (l.Mons[player] != nil || l.Missed[player])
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

// SpeciesName : nom d'une espèce (le compagnon y met les noms lus dans le jeu du joueur).
var SpeciesName = func(sp uint16) string { return fmt.Sprintf("n° %d", sp) }

// monName : surnom lisible, sinon nom de l'espèce (surnom vide, ou fait des symboles ♂ ♀ du jeu, qui
// sont des caractères privés de sa police).
func monName(m proto.TeamMon) string {
	ok := strings.TrimSpace(m.Name) != ""
	for _, r := range m.Name {
		if r >= 0xE000 && r <= 0xF8FF {
			ok = false
		}
	}
	if ok {
		return m.Name
	}
	return SpeciesName(m.Species)
}

// MonName : nom affiché d'un Pokémon de l'équipe (surnom lisible, sinon espèce).
func MonName(m proto.TeamMon) string { return monName(m) }

// Place : nom d'un lieu de lien (« Gift : <lieu> » pour un lien de dons).
func Place(loc uint16) string {
	if loc&GiftFlag != 0 {
		return "Gift : " + PlaceName(loc&^GiftFlag)
	}
	return PlaceName(loc)
}

// Summary : texte lisible du run (fenêtre coop). names donne le nom d'un peer_id.
func (run *Run) Summary(names func(string) string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Run %s", run.Name)
	var ps []string
	for _, p := range run.Players {
		ps = append(ps, names(p))
	}
	fmt.Fprintf(&b, " (%s) : %d lieu(x)%s\n", strings.Join(ps, ", "), len(run.Links), run.Options())
	if run.Over {
		fmt.Fprintf(&b, "  RUN TERMINÉ : toute l'équipe de %s est K.O. (« /soullink continuer » pour poursuivre)\n", names(run.OverWhy))
	}
	for _, loc := range run.Locs() {
		l := run.Links[loc]
		fmt.Fprintf(&b, "  %s, %s", Place(loc), l.State)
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

// DescribeRand : options du randomiseur en clair (donné par le compagnon ; nil = texte brut).
var DescribeRand func(string) string

// Options : règles du run, pour l'affichage.
func (run *Run) Options() string {
	var o []string
	if run.Dupes {
		o = append(o, "clause doublons")
	}
	if run.Gifts {
		o = append(o, "dons à part")
	}
	switch run.Pairs {
	case "avertissement":
		o = append(o, "paires séparées signalées")
	case "strict":
		o = append(o, "paires strictes")
	}
	switch {
	case run.Seed != 0 && run.SeedEach:
		o = append(o, "rencontres aléatoires, différentes pour chacun")
	case run.Seed != 0:
		o = append(o, "rencontres aléatoires, identiques")
	}
	if run.Seed != 0 && run.RandOpts != "" {
		d := run.RandOpts
		if DescribeRand != nil {
			d = DescribeRand(d)
		}
		o = append(o, "tirage : "+d)
	}
	if len(o) == 0 {
		return ""
	}
	return " [" + strings.Join(o, ", ") + "]"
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
	first := !run.started(me)
	for _, m := range team {
		if m.EC == 0 || m.Egg {
			continue
		}
		if !run.Seen[m.EC] {
			loc, gift := m.MetLoc, false
			if m.EggLoc > 0 && m.EggLoc < 30000 {
				loc, gift = m.EggLoc, true // œuf reçu d'une personne : compte pour le lieu du don [H]
			}
			if m.HT || loc == 0 {
				continue
			}
			out = append(out, Out{KindCatch, CatchData{Run: run.ID, Loc: loc, EC: m.EC, Species: m.Species, Name: monName(m), Shiny: m.Shiny, Gift: gift,
				Before: first, KO: first && m.HPMax > 0 && m.HP == 0}})
			continue
		}
		if run.Bonus[m.EC] != "" {
			continue
		}
		// Tenu à 0 PV par la règle stricte des paires : pas un K.O. ; soigné, il redevient normal.
		if run.Apart[m.EC] {
			if m.HP > 0 {
				out = append(out, Out{KindTogether, MonRef{Run: run.ID, EC: m.EC}})
			}
			continue
		}
		// Lien déjà rompu : 0 PV vient du blocage (ou le lien est fini), ce n'est pas un nouveau K.O.
		if l := run.linkOf(m.EC); l != nil && l.State == Broken {
			continue
		}
		// Pokémon du run, même reçu de l'ami par échange : son K.O. compte, qui que soit son dresseur.
		if mon := run.find(m.EC); mon != nil && !mon.Fainted && m.HPMax > 0 && m.HP == 0 {
			out = append(out, Out{KindFaint, MonRef{Run: run.ID, EC: m.EC}})
		}
	}
	return out
}

// Separated : Pokémon de l'équipe de me dont le partenaire de lien n'est pas dans l'équipe de l'ami
// (friend : équipe de l'ami, nil = inconnue, rien n'est signalé). Seulement les liens complets et
// intacts ; les œufs, chromatiques et Pokémon reçus de l'ami ne comptent pas. Reason nomme le partenaire.
//
// teams : équipe de chaque autre joueur du run (à 3 ou 4, chaque partenaire est cherché dans l'équipe
// de son propre dresseur) ; une équipe absente ou nil est inconnue et ne sépare personne.
func Separated(run *Run, me string, team []proto.TeamMon, teams map[string][]proto.TeamMon) []Warning {
	if run == nil || run.Pairs == "" {
		return nil
	}
	has := map[string]map[uint32]bool{}
	for pl, t := range teams {
		if t == nil {
			continue
		}
		has[pl] = map[uint32]bool{}
		for _, f := range t {
			has[pl][f.EC] = true
		}
	}
	var out []Warning
	for _, m := range team {
		if m.EC == 0 || m.Egg {
			continue
		}
		l := run.linkOf(m.EC)
		if l == nil || l.State != Alive || l.Mons[me] == nil || l.Mons[me].EC != m.EC {
			continue
		}
		for pl, partner := range l.Mons {
			if pl != me && has[pl] != nil && !has[pl][partner.EC] {
				out = append(out, Warning{EC: m.EC, Name: m.Name, Loc: l.Loc, Reason: partner.Name + " n'est pas dans l'équipe de l'ami"})
			}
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
			// Aussi un Pokémon de l'ami reçu par échange : il reste lié à son lieu.
			if mon := run.find(m.EC); mon != nil {
				out = append(out, Warning{EC: m.EC, Name: m.Name, Loc: l.Loc, Reason: "lien rompu (" + l.Cause + ")", Applied: mon.Applied})
			}
		} else if run.Rejected[m.EC] == me {
			out = append(out, Warning{EC: m.EC, Name: m.Name, Loc: m.MetLoc, Reason: run.Why[m.EC]})
		}
	}
	return out
}

// NoValid : l'équipe n'a plus aucun Pokémon valide (tous K.O., ou dans un lien rompu, ou ne comptant
// pas) ; key identifie cette équipe. Faux pour une équipe vide ou d'œufs seulement.
func NoValid(run *Run, me string, team []proto.TeamMon) (bool, string) {
	if run == nil {
		return false, ""
	}
	bad := map[uint32]bool{}
	for _, w := range Warnings(run, me, team) {
		bad[w.EC] = true
	}
	var ecs []string
	for _, m := range team {
		if m.Egg || m.EC == 0 {
			continue
		}
		if m.HP > 0 && !bad[m.EC] {
			return false, ""
		}
		ecs = append(ecs, fmt.Sprintf("%08X", m.EC))
	}
	sort.Strings(ecs)
	return len(ecs) > 0, strings.Join(ecs, ",")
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

// ImportData : run repris. Events : ses événements, pour les joueurs qui ne les ont plus (journal
// effacé, autre ordinateur) ; vide si tout le monde les a encore.
type ImportData struct {
	Run    string        `json:"run"`
	Events []proto.Event `json:"events,omitempty"`
}

// ofRun : événements Soul Link du run id (création, captures, K.O., arrêt...), sans les imports.
func ofRun(events []proto.Event, id string) []proto.Event {
	var out []proto.Event
	for _, ev := range events {
		if !strings.HasPrefix(ev.Kind, "sl_") || ev.Kind == KindImport {
			continue
		}
		var head struct {
			Run string `json:"run"`
		}
		if json.Unmarshal(ev.Data, &head) == nil && head.Run == id {
			out = append(out, ev)
		}
	}
	return out
}

// RunEvents : tous les événements du run id connus (journal et imports), triés, sans doublon : de quoi
// le refaire ailleurs.
func RunEvents(events []proto.Event, id string) []proto.Event {
	all := ofRun(events, id)
	for _, ev := range events {
		if ev.Kind == KindImport {
			var d ImportData
			if json.Unmarshal(ev.Data, &d) == nil && d.Run == id {
				all = append(all, ofRun(d.Events, id)...)
			}
		}
	}
	seen := map[string]bool{}
	var out []proto.Event
	for _, ev := range all {
		k := fmt.Sprintf("%s/%d/%d", ev.Origin, ev.N, ev.At)
		if !seen[k] {
			seen[k] = true
			out = append(out, ev)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		if out[i].Origin != out[j].Origin {
			return out[i].Origin < out[j].Origin
		}
		return out[i].N < out[j].N
	})
	return out
}
