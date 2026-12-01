package randomizer

import (
	"errors"
	"fmt"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Dresseurs (relevé du Mac le 30/11, pk3DS vérifié sur X et Y 1.0, identiques) : a/0/3/8 (trdata) et
// a/0/4/0 (trpoke), 785 entrées non compressées, même index = même dresseur. trdata : +0 format (bit 0
// attaques fournies, bit 1 objet fourni), +3 nombre de Pokémon. trpoke : Pokémon à la suite, 8 octets
// (+0 IV, +1 talent/sexe, +2 u16 niveau, +4 u16 espèce, +6 u16 forme), puis u16 objet si bit 1, puis 4 u16
// attaques si bit 0. Exemple : dresseur 37, Zigzaton (263) N.5.
//
// Espèces tirées de (graine, dresseur, place) ; niveaux et objets gardés. Un Pokémon qui tient une
// méga-gemme (objets 656 à 683, relevé du Mac le 01/12 : Lucario de Cornélia, Gardevoir de Dianthéa,
// Léviator de Lysandre, Absol…) suit l'option Mega : tiré comme les autres (par défaut), gardé
// (« gardees »), ou remplacé par un autre Pokémon qui méga-évolue, avec sa gemme (« echange »). Les
// attaques fournies ne conviennent plus à la nouvelle espèce : elles sont retirées (bit 0 effacé), le jeu
// donne alors les attaques apprises au niveau. Forme 0, talent et sexe par défaut.
const (
	TrData = "a/0/3/8"
	TrPoke = "a/0/4/0"

	megaFirst, megaLast = 656, 683
)

// megaStones : méga-gemmes de X/Y par espèce (numéros d'objet de PKHeX ; vérifiés dans le jeu par le Mac :
// 656, 657, 660, 662, 663, 673, 676, 677, 678).
var megaStones = map[uint16][]uint16{
	3: {659}, 6: {660, 678}, 9: {661}, 65: {679}, 94: {656}, 115: {675}, 127: {671}, 130: {676},
	142: {672}, 150: {662, 663}, 181: {658}, 212: {670}, 214: {680}, 229: {666}, 248: {669},
	257: {664}, 282: {657}, 303: {681}, 306: {667}, 308: {665}, 310: {682}, 354: {668}, 359: {677},
	445: {683}, 448: {673}, 460: {674},
}

// megaPool : espèces qui méga-évoluent, triées (légendaires seulement avec l'option).
func megaPool(o Options) []uint16 {
	var out []uint16
	for s := uint16(1); s <= maxSpecies; s++ {
		if megaStones[s] != nil && (!legendary[s] || o.Legendaries) {
			out = append(out, s)
		}
	}
	return out
}

// RandomizeTrainers renvoie trdata et trpoke tirés pour cette graine.
func RandomizeTrainers(trdata, trpoke []byte, seed uint64, o Options, stages map[uint16]int) ([]byte, []byte, int, error) {
	pl, err := newPools(o, stages)
	if err != nil {
		return nil, nil, 0, err
	}
	td, err := romread.Garc(trdata)
	if err != nil {
		return nil, nil, 0, err
	}
	tp, err := romread.Garc(trpoke)
	if err != nil {
		return nil, nil, 0, err
	}
	if len(td) != len(tp) || len(td) < 700 {
		return nil, nil, 0, fmt.Errorf("dresseurs inattendus (%d et %d entrées)", len(td), len(tp))
	}
	megas := megaPool(o)
	newTD, newTP := map[int][]byte{}, map[int][]byte{}
	count := 0
	for i := range td {
		d := td[i]
		if len(d) < 4 || d[3] == 0 {
			continue
		}
		format, n := d[0], int(d[3])
		size := 8
		if format&2 != 0 {
			size += 2
		}
		if format&1 != 0 {
			size += 8
		}
		p := tp[i]
		if len(p) < n*size {
			return nil, nil, 0, fmt.Errorf("dresseur %d : %d octets pour %d Pokémon", i, len(p), n)
		}
		keep := 8
		if format&2 != 0 {
			keep += 2
		}
		var out []byte
		for k := 0; k < n; k++ {
			m := append([]byte{}, p[k*size:k*size+keep]...)
			orig := le.Uint16(m[4:])
			if orig == 0 || orig > maxSpecies {
				return nil, nil, 0, fmt.Errorf("dresseur %d : espèce %d", i, orig)
			}
			mega := format&2 != 0 && le.Uint16(m[8:]) >= megaFirst && le.Uint16(m[8:]) <= megaLast
			switch {
			case mega && o.Mega == "gardees":
			case mega && o.Mega == "echange":
				sp := pick(megas, seed^0x6D65, 1000+i, uint16(k)<<11)
				st := megaStones[sp]
				m[1] = 0
				le.PutUint16(m[4:], sp)
				le.PutUint16(m[6:], 0)
				le.PutUint16(m[8:], st[splitmix64(seed^uint64(i)<<8^uint64(k))%uint64(len(st))])
			default:
				m[1] = 0
				// Clé : dresseur et place dans son équipe, pas l'espèce d'origine (exclusivités de X et Y).
				le.PutUint16(m[4:], pick(pl.forOrig(orig), seed^0x7472, 1000+i, uint16(k)<<11))
				le.PutUint16(m[6:], 0)
			}
			out = append(out, m...)
			count++
		}
		nd := append([]byte{}, d...)
		nd[0] = format &^ 1
		newTD[i], newTP[i] = nd, out
	}
	if count == 0 {
		return nil, nil, 0, errors.New("aucun dresseur trouvé")
	}
	a, err := ReplaceGarc(trdata, newTD)
	if err != nil {
		return nil, nil, 0, err
	}
	b, err := ReplaceGarc(trpoke, newTP)
	return a, b, count, err
}
