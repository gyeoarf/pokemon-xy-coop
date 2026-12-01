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
// Espèces tirées de (graine, dresseur, place) ; niveaux et objets gardés. Les attaques fournies ne
// conviennent plus à la nouvelle espèce : elles sont retirées (bit 0 effacé), le jeu donne alors les
// attaques apprises au niveau. Forme 0, talent et sexe par défaut.
const (
	TrData = "a/0/3/8"
	TrPoke = "a/0/4/0"
)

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
			m[1] = 0
			// Clé : dresseur et place dans son équipe, pas l'espèce d'origine (exclusivités de X et Y).
			le.PutUint16(m[4:], pick(pl.forOrig(orig), seed^0x7472, 1000+i, uint16(k)<<11))
			le.PutUint16(m[6:], 0)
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
