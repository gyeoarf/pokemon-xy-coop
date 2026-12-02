package randomizer

import (
	"errors"
	"fmt"
)

// Starters, dons et Pokémon fixes (relevé du Mac le 30/11, X et Y 1.0) :
//   - DllField.cro : dons à 0xF805C, 19 entrées de 0x18 octets (+0 u16 espèce, +4 forme, +5 niveau) :
//     starters, starters de Kanto, fossiles, Lokhlass, Lucario… ; Pokémon fixes à 0xEE46C, 13 entrées de
//     0xC octets (+0 u16 espèce, +2 forme, +3 niveau) : Ronflex, oiseaux, Mewtwo, Xerneas/Yveltal…
//   - DllPoke3Select.cro : écran du choix des starters, 6 espèces u16 espacées de 0x54 à u32(+0xB8)+0x10
//     (les 3 starters puis ceux de Kanto). Changés comme les dons, sinon l'écran et le Pokémon reçu
//     diffèrent.
//
// Une espèce d'origine est toujours remplacée par la même (les deux fichiers restent d'accord), et deux
// espèces d'origine différentes jamais par la même (pas deux fossiles identiques). Les six starters (ceux
// de Kalos puis de Kanto) sont pris parmi les formes de base qui évoluent deux fois quand cette liste est
// donnée, sauf avec l'option « starters-hasard » (l'organisateur, 02/12 : « full random ou random avec
// évo ») : tirés alors comme les autres dons (réglage du stade, légendaires seulement avec l'option). Xerneas et Yveltal (716, 717), liés à l'histoire, ne changent pas sauf avec l'option
// « histoire » (pas encore essayée en jeu : la scène montre encore leur modèle). Niveaux, objets et
// chromatique gardés ; forme 0. Les légendaires fixes (oiseaux, Mewtwo, Zygarde…) suivent l'option Fixed :
// tirés comme les autres (par défaut), inchangés (« inchanges ») ou tirés parmi les légendaires
// (« legendaires »).
const (
	FieldCRO  = "DllField.cro"
	SelectCRO = "DllPoke3Select.cro"

	giftOff, giftN, giftSize       = 0xF805C, 19, 0x18
	staticOff, staticN, staticSize = 0xEE46C, 13, 0xC
)

var storyLegend = map[uint16]bool{716: true, 717: true}

// giftPicker : tirage sans doublon, dans l'ordre où les espèces d'origine sont vues.
type giftPicker struct {
	pl    *pools
	seed  uint64
	story bool // Xerneas et Yveltal tirés aussi
	got   map[uint16]uint16
	used  map[uint16]bool
}

// pos : place du don dans les tables (clé du tirage, plutôt que l'espèce d'origine : X et Y ne
// diffèrent que par quelques espèces, aux mêmes places).
func (g *giftPicker) get(orig uint16, pool []uint16, pos int) uint16 {
	if storyLegend[orig] && !g.story || legendary[orig] && g.pl.o.Fixed == "inchanges" {
		return orig
	}
	if v, ok := g.got[orig]; ok {
		return v
	}
	if len(pool) == 0 && legendary[orig] && g.pl.o.Fixed == "legendaires" {
		pool = g.pl.legends
	}
	if len(pool) == 0 {
		pool = g.pl.forOrig(orig)
	}
	v := pick(pool, g.seed^0x6769, 2000, uint16(pos))
	for t := 1; g.used[v] && t < 64; t++ {
		v = pick(pool, g.seed^0x6769, 2000+t, uint16(pos))
	}
	g.got[orig], g.used[v] = v, true
	return v
}

// RandomizeGifts renvoie DllField.cro et DllPoke3Select.cro modifiés.
// starters : espèces possibles pour les six starters (voir StarterBases) ; nil = comme les autres dons.
func RandomizeGifts(field, sel []byte, seed uint64, o Options, stages map[uint16]int, starters []uint16) ([]byte, []byte, int, error) {
	pl, err := newPools(o, stages)
	if err != nil {
		return nil, nil, 0, err
	}
	var sp []uint16
	for _, s := range starters {
		if !legendary[s] || o.Legendaries {
			sp = append(sp, s)
		}
	}
	g := &giftPicker{pl: pl, seed: seed, story: o.Story, got: map[uint16]uint16{}, used: map[uint16]bool{}}
	if len(field) < giftOff+giftN*giftSize || string(field[0x80:0x84]) != "CRO0" {
		return nil, nil, 0, errors.New("DllField.cro inattendu")
	}
	f := append([]byte{}, field...)
	n := 0
	for i := 0; i < giftN; i++ {
		p := giftOff + i*giftSize
		orig := le.Uint16(f[p:])
		if orig == 0 || orig > maxSpecies {
			return nil, nil, 0, fmt.Errorf("don %d : espèce %d", i, orig)
		}
		var pool []uint16
		if i < 6 && !o.StarterAny { // starters-hasard : tirés comme les autres dons
			pool = sp
		}
		le.PutUint16(f[p:], g.get(orig, pool, i))
		f[p+4] = 0
		n++
	}
	for i := 0; i < staticN; i++ {
		p := staticOff + i*staticSize
		orig := le.Uint16(f[p:])
		if orig == 0 || orig > maxSpecies {
			break
		}
		le.PutUint16(f[p:], g.get(orig, nil, giftN+i))
		f[p+2] = 0
		n++
	}
	if len(sel) < 0xBC {
		return nil, nil, 0, errors.New("DllPoke3Select.cro inattendu")
	}
	s := append([]byte{}, sel...)
	base := int(le.Uint32(s[0xB8:])) + 0x10
	for k := 0; k < 6; k++ {
		p := base + k*0x54
		if p+2 > len(s) {
			return nil, nil, 0, errors.New("DllPoke3Select.cro : table des starters hors du fichier")
		}
		orig := le.Uint16(s[p:])
		want := le.Uint16(field[giftOff+k*giftSize:]) // mêmes starters dans les deux fichiers
		if orig != want {
			return nil, nil, 0, fmt.Errorf("starter %d : %d à l'écran, %d dans les dons", k, orig, want)
		}
		le.PutUint16(s[p:], g.get(orig, sp, k)) // déjà tiré avec les dons (même espèce)
	}
	return f, s, n, nil
}
