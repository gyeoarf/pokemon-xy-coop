package randomizer

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Options du tirage, choisies au début du run (l'organisateur, 30/11 : « full random, mais il faudra des
// options »). Par défaut : toutes les espèces sauf légendaires et fabuleux.
type Options struct {
	Stage       string // "" tout stade, "base" formes de base seulement, "stade" même stade que l'espèce d'origine
	Legendaries bool   // légendaires et fabuleux possibles
	Trainers    bool   // équipes des dresseurs
	Gifts       bool   // starters, Pokémon offerts et Pokémon fixes
	StarterAny  bool   // starters tirés comme les autres dons (« full random ») au lieu de formes de base à trois stades
	TMs         bool   // contenu des CT
	Items       bool   // objets au sol et cachés (mélangés)
	Learners    string // "" CT apprenables inchangées, "apprenants" tirées, "apprenants-famille" tirées en suivant les évolutions
	NoWild      bool   // Pokémon sauvages du jeu (seulement les autres options tirées)
	Story       bool   // Xerneas et Yveltal tirés aussi (avec Gifts ; pas encore essayé en jeu)
	Abilities   string // "" talents inchangés, "talents" tirés, "talents-famille" tirés, gardés par les évolutions
	Moves       bool   // attaques apprises par niveau tirées
	Fixed       string // légendaires fixes (avec Gifts) : "" tirés comme les autres, "inchanges", "legendaires" parmi les légendaires
	Mega        string // Pokémon de dresseur qui méga-évolue : "" tiré comme les autres, "gardees", "echange" contre un autre
	// Algo : version du tirage à reproduire (celle du run ; 0 = version actuelle). Hors de String().
	Algo int
}

// ParseOptions lit « base », « stade », « legendaires » (séparés par des virgules ou des espaces).
func ParseOptions(s string) (Options, error) {
	var o Options
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		switch w {
		case "base":
			o.Stage = "base"
		case "stade":
			o.Stage = "stade"
		case "legendaires", "légendaires":
			o.Legendaries = true
		case "dresseurs":
			o.Trainers = true
		case "starters", "dons":
			o.Gifts = true
		case "starters-hasard":
			o.Gifts, o.StarterAny = true, true
		case "ct", "CT":
			o.TMs = true
		case "objets":
			o.Items = true
		case "apprenants", "apprenants-famille":
			o.Learners = w
		case "sans-sauvages":
			o.NoWild = true
		case "histoire":
			o.Story = true
		case "talents", "talents-famille":
			o.Abilities = w
		case "attaques":
			o.Moves = true
		case "fixes-inchanges", "fixes-legendaires":
			o.Fixed = strings.TrimPrefix(w, "fixes-")
		case "megas-gardees", "megas-echange":
			o.Mega = strings.TrimPrefix(w, "megas-")
		default:
			return o, fmt.Errorf("option du randomiseur inconnue : %s (base, stade, legendaires, dresseurs, starters, starters-hasard, histoire, ct, objets, apprenants, apprenants-famille, talents, talents-famille, attaques, fixes-inchanges, fixes-legendaires, megas-gardees, megas-echange, sans-sauvages)", w)
		}
	}
	return o, nil
}

// String : forme canonique (graine et options identiques -> même tirage chez tous).
func (o Options) String() string {
	var w []string
	if o.Stage != "" {
		w = append(w, o.Stage)
	}
	if o.Legendaries {
		w = append(w, "legendaires")
	}
	if o.Trainers {
		w = append(w, "dresseurs")
	}
	if o.Gifts {
		w = append(w, "starters")
	}
	if o.StarterAny {
		w = append(w, "starters-hasard")
	}
	if o.Story {
		w = append(w, "histoire")
	}
	if o.TMs {
		w = append(w, "ct")
	}
	if o.Items {
		w = append(w, "objets")
	}
	if o.Learners != "" {
		w = append(w, o.Learners)
	}
	if o.Abilities != "" {
		w = append(w, o.Abilities)
	}
	if o.Moves {
		w = append(w, "attaques")
	}
	if o.Fixed != "" {
		w = append(w, "fixes-"+o.Fixed)
	}
	if o.Mega != "" {
		w = append(w, "megas-"+o.Mega)
	}
	if o.NoWild {
		w = append(w, "sans-sauvages")
	}
	return strings.Join(w, ",")
}

// Describe : options en clair.
func (o Options) Describe() string {
	var w []string
	if o.NoWild {
		w = append(w, "Pokémon sauvages du jeu")
	}
	switch o.Stage {
	case "base":
		w = append(w, "formes de base seulement")
	case "stade":
		w = append(w, "même stade d'évolution")
	}
	if o.Legendaries {
		w = append(w, "légendaires compris")
	}
	if o.Trainers {
		w = append(w, "dresseurs")
	}
	if o.Gifts {
		w = append(w, "starters et Pokémon offerts")
	}
	if o.StarterAny {
		w = append(w, "starters complètement au hasard")
	}
	if o.Story {
		w = append(w, "Xerneas et Yveltal compris")
	}
	if o.TMs {
		w = append(w, "contenu des CT")
	}
	if o.Items {
		w = append(w, "objets au sol et cachés")
	}
	switch o.Learners {
	case "apprenants":
		w = append(w, "CT apprenables tirées")
	case "apprenants-famille":
		w = append(w, "CT apprenables tirées, gardées par les évolutions")
	}
	switch o.Abilities {
	case "talents":
		w = append(w, "talents tirés")
	case "talents-famille":
		w = append(w, "talents tirés, gardés par les évolutions")
	}
	if o.Moves {
		w = append(w, "attaques apprises tirées")
	}
	switch o.Fixed {
	case "inchanges":
		w = append(w, "légendaires fixes inchangés")
	case "legendaires":
		w = append(w, "légendaires fixes tirés parmi les légendaires")
	}
	switch o.Mega {
	case "gardees":
		w = append(w, "méga des dresseurs gardées")
	case "echange":
		w = append(w, "méga des dresseurs échangées")
	}
	return strings.Join(w, ", ")
}

// EvoPath : évolutions de chaque espèce (vérifié sur X et Y 1.0 le 30/11 : 799 entrées non compressées,
// entrée n = espèce n, puis les formes) : 8 évolutions de 6 octets (méthode u16, paramètre u16, espèce
// obtenue u16 ; vide = espèce 0). Bulbizarre (4, 16, 2), Pichu (1, 0, 25), Évoli 8 évolutions.
const EvoPath = "a/2/1/5"

// Stages : stade d'évolution de chaque espèce (0 = forme de base), calculé à partir de la table des
// évolutions. Vérifie que Bulbizarre (1) évolue en Herbizarre (2), sinon erreur (fichier inattendu).
func Stages(evo []byte) (map[uint16]int, error) {
	pre, err := evoPre(evo)
	if err != nil {
		return nil, err
	}
	st := map[uint16]int{}
	for s := uint16(1); s <= maxSpecies; s++ {
		n := 0
		for p := pre[s]; p != 0 && n < 4; p = pre[p] {
			n++
		}
		st[s] = n
	}
	return st, nil
}

// StarterBases : formes de base qui évoluent deux fois (comme les vrais starters), triées.
func StarterBases(evo []byte) ([]uint16, error) {
	pre, err := evoPre(evo)
	if err != nil {
		return nil, err
	}
	set := map[uint16]bool{}
	for s := uint16(1); s <= maxSpecies; s++ {
		if p := pre[s]; p != 0 && pre[p] != 0 && pre[pre[p]] == 0 {
			set[pre[p]] = true
		}
	}
	var out []uint16
	for s := uint16(1); s <= maxSpecies; s++ {
		if set[s] {
			out = append(out, s)
		}
	}
	return out, nil
}

// evoPre : espèce qui précède chaque espèce dans sa famille (0 = forme de base).
func evoPre(evo []byte) (map[uint16]uint16, error) {
	entries, err := romread.Garc(evo)
	if err != nil {
		return nil, err
	}
	if len(entries) <= maxSpecies {
		return nil, fmt.Errorf("table des évolutions inattendue (%d entrées)", len(entries))
	}
	pre := map[uint16]uint16{}
	for s := 1; s <= maxSpecies; s++ {
		e := entries[s]
		for k := 0; k+6 <= len(e) && k < 8*6; k += 6 {
			method, to := le.Uint16(e[k:]), le.Uint16(e[k+4:])
			if method != 0 && to > 0 && to <= maxSpecies && pre[to] == 0 {
				pre[to] = uint16(s)
			}
		}
	}
	if pre[2] != 1 || pre[3] != 2 || pre[5] != 4 {
		return nil, errors.New("table des évolutions non reconnue")
	}
	return pre, nil
}

// pools : espèces possibles pour chaque espèce d'origine (triées, donc identiques chez tous).
type pools struct {
	all     []uint16
	legends []uint16 // tous les légendaires et fabuleux, triés
	stages  map[uint16]int
	o       Options
	byStage map[int][]uint16
}

func newPools(o Options, stages map[uint16]int) (*pools, error) {
	if o.Stage != "" && stages == nil {
		return nil, errors.New("table des évolutions nécessaire pour cette option")
	}
	p := &pools{stages: stages, o: o, byStage: map[int][]uint16{}}
	for s := uint16(1); s <= maxSpecies; s++ {
		if legendary[s] {
			p.legends = append(p.legends, s)
		}
		if legendary[s] && !o.Legendaries {
			continue
		}
		p.all = append(p.all, s)
		if stages != nil {
			p.byStage[stages[s]] = append(p.byStage[stages[s]], s)
		}
	}
	for _, l := range p.byStage {
		sort.Slice(l, func(i, j int) bool { return l[i] < l[j] })
	}
	return p, nil
}

func (p *pools) forOrig(orig uint16) []uint16 {
	switch p.o.Stage {
	case "base":
		return p.byStage[0]
	case "stade":
		if l := p.byStage[p.stages[orig]]; len(l) > 0 {
			return l
		}
	}
	return p.all
}
