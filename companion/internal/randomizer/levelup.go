package randomizer

import (
	"errors"
	"fmt"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Attaques apprises par niveau (format de pk3DS, à confirmer sur X et Y) : a/2/1/4, une entrée par
// espèce puis par forme : paires u16 attaque, u16 niveau, terminées par une attaque 0xFFFF. Vérifié sur
// Bulbizarre : Charge au niveau 1.
//
// Chaque attaque est tirée au hasard, aux mêmes niveaux, sans doublon dans une même liste ; la première
// attaque du niveau 1 est toujours une attaque qui fait des dégâts (sinon un Pokémon reçu ou capturé
// tôt pourrait ne rien pouvoir faire). Lutte est exclue.
const LevelUpPath = "a/2/1/4"

// damaging : attaques simples qui font des dégâts (Écras'Face, Griffe, Charge, Pistolet à O, Flammèche,
// Picpic, Éclair, Choc Mental, Morsure, Vive-Attaque, Vent Féérique, Étonnement…).
var damaging = []uint16{1, 10, 33, 55, 52, 64, 84, 93, 44, 98, 584, 310, 22, 17, 16, 71, 122, 51, 88, 189, 145, 181, 2, 11, 29, 30}

// RandomizeLevelUp renvoie a/2/1/4 avec les attaques tirées, et le nombre de listes changées.
func RandomizeLevelUp(garc []byte, seed uint64) ([]byte, int, error) {
	entries, err := romread.Garc(garc)
	if err != nil {
		return nil, 0, err
	}
	if len(entries) <= maxSpecies {
		return nil, 0, fmt.Errorf("a/2/1/4 : %d entrées seulement", len(entries))
	}
	if e := entries[1]; len(e) < 4 || le.Uint16(e) != 33 || le.Uint16(e[2:]) != 1 {
		return nil, 0, errors.New("a/2/1/4 : Bulbizarre non reconnu")
	}
	var pool []uint16
	for m := uint16(1); m <= maxMove; m++ {
		if m != 165 {
			pool = append(pool, m)
		}
	}
	repl := map[int][]byte{}
	for idx, e := range entries {
		if idx == 0 || len(e) < 4 { // entrée 0 : espèce 0, sans attaques
			continue
		}
		out := append([]byte{}, e...)
		used := map[uint16]bool{}
		firstLv1 := true
		changed := false
		for p := 0; p+4 <= len(out); p += 4 {
			move, lv := le.Uint16(out[p:]), le.Uint16(out[p+2:])
			if move == 0xFFFF {
				break
			}
			if move == 0 || move > maxMove {
				return nil, 0, fmt.Errorf("a/2/1/4 : entrée %d, attaque %d", idx, move)
			}
			list := pool
			if lv <= 1 && firstLv1 {
				list, firstLv1 = damaging, false
			}
			var m uint16
			for k := uint64(0); ; k++ {
				m = list[splitmix64(seed^0x6C76^splitmix64(uint64(idx)<<24|uint64(p)<<8|k))%uint64(len(list))]
				if !used[m] || k > 64 {
					break
				}
			}
			used[m] = true
			le.PutUint16(out[p:], m)
			changed = true
		}
		if changed {
			repl[idx] = out
		}
	}
	out, err := ReplaceGarc(garc, repl)
	return out, len(repl), err
}
