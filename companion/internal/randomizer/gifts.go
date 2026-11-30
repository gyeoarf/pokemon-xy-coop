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
// Une espèce d'origine est toujours remplacée par la même (les deux fichiers restent d'accord). Xerneas et
// Yveltal (716, 717), liés à l'histoire, ne changent pas. Niveaux, objets et chromatique gardés ; forme 0.
const (
	FieldCRO  = "DllField.cro"
	SelectCRO = "DllPoke3Select.cro"

	giftOff, giftN, giftSize       = 0xF805C, 19, 0x18
	staticOff, staticN, staticSize = 0xEE46C, 13, 0xC
)

var storyLegend = map[uint16]bool{716: true, 717: true}

func giftFor(pl *pools, seed uint64, orig uint16) uint16 {
	if storyLegend[orig] {
		return orig
	}
	return pick(pl.forOrig(orig), seed^0x6769, 2000, orig)
}

// RandomizeGifts renvoie DllField.cro et DllPoke3Select.cro modifiés.
func RandomizeGifts(field, sel []byte, seed uint64, o Options, stages map[uint16]int) ([]byte, []byte, int, error) {
	pl, err := newPools(o, stages)
	if err != nil {
		return nil, nil, 0, err
	}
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
		le.PutUint16(f[p:], giftFor(pl, seed, orig))
		f[p+4] = 0
		n++
	}
	for i := 0; i < staticN; i++ {
		p := staticOff + i*staticSize
		orig := le.Uint16(f[p:])
		if orig == 0 || orig > maxSpecies {
			break
		}
		le.PutUint16(f[p:], giftFor(pl, seed, orig))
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
		le.PutUint16(s[p:], giftFor(pl, seed, orig))
	}
	return f, s, n, nil
}
