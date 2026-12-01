package randomizer

import (
	"errors"
	"fmt"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Qui peut apprendre chaque CT (format repris d'UPR ZX, GPL-3.0, non encore vérifié en jeu) : a/2/1/8,
// une entrée de 0x40 octets par espèce (entrée n = espèce n), puis les formes, puis une dernière entrée
// qui recopie toutes les autres bout à bout (les deux sont réécrites). Octets 0x28 à 0x35 : un bit par
// CT, CT01 = bit 0 de 0x28 … CT100 = bit 99, puis CS01 à CS05 (bits 100 à 104).
//
// Chaque Pokémon garde le même nombre de CT apprenables, tirées au hasard ; les CS ne changent pas (sinon
// l'histoire pourrait bloquer). Avec family, une évolution peut apprendre toutes les CT de la forme
// précédente, plus des CT tirées pour atteindre son propre nombre.
const (
	PersonalPath = "a/2/1/8"

	personalSize = 0x40
	tmBitsOff    = 0x28
	tmNoHM       = 100
	formFirstOff = 0x1C // u16 : première entrée des formes de l'espèce
	formCountOff = 0x20 // nombre de formes
)

// RandomizeTMCompat renvoie a/2/1/8 avec les CT apprenables tirées, et le nombre d'entrées changées.
func RandomizeTMCompat(garc, evo []byte, seed uint64, family bool) ([]byte, int, error) {
	pre, err := evoPre(evo)
	if err != nil {
		return nil, 0, err
	}
	entries, n, err := personalEntries(garc)
	if err != nil {
		return nil, 0, err
	}
	all := entries[n]
	count := func(e []byte) int {
		c := 0
		for b := 0; b < tmNoHM; b++ {
			if e[tmBitsOff+b/8]&(1<<(b%8)) != 0 {
				c++
			}
		}
		return c
	}
	sets := map[int][]bool{}
	draw := func(idx, key int, start []bool, target int) []bool {
		set := make([]bool, tmNoHM)
		have := 0
		for b := range start {
			if start[b] {
				set[b] = true
				have++
			}
		}
		order := make([]int, tmNoHM)
		for i := range order {
			order[i] = i
		}
		for i := tmNoHM - 1; i > 0; i-- {
			k := int(splitmix64(seed^0x636F^splitmix64(uint64(key)<<8|uint64(i))) % uint64(i+1))
			order[i], order[k] = order[k], order[i]
		}
		for _, b := range order {
			if have >= target {
				break
			}
			if !set[b] {
				set[b] = true
				have++
			}
		}
		return set
	}
	// Formes de base d'abord, puis chaque stade : la forme précédente est toujours déjà tirée.
	stage := func(s int) int {
		d := 0
		for p := pre[uint16(s)]; p != 0 && d < 4; p = pre[p] {
			d++
		}
		return d
	}
	for st := 0; st <= 4; st++ {
		for s := 1; s <= maxSpecies; s++ {
			if stage(s) != st {
				continue
			}
			var start []bool
			if family && st > 0 {
				start = sets[int(pre[uint16(s)])]
			}
			sets[s] = draw(s, s, start, count(entries[s]))
		}
	}
	// Formes : à partir de l'espèce avec family, sinon tirées seules.
	for s := 1; s <= maxSpecies; s++ {
		first, forms := int(le.Uint16(entries[s][formFirstOff:])), int(entries[s][formCountOff])
		if first <= maxSpecies || forms < 2 {
			continue
		}
		for f := 0; f < forms-1 && first+f < n; f++ {
			idx := first + f
			if _, done := sets[idx]; done {
				continue
			}
			var start []bool
			if family {
				start = sets[s]
			}
			sets[idx] = draw(idx, 0x10000+idx, start, count(entries[idx]))
		}
	}
	changed := 0
	repl := map[int][]byte{}
	for idx, set := range sets {
		e := entries[idx]
		old := string(e)
		for b := 0; b < tmNoHM; b++ {
			if set[b] {
				e[tmBitsOff+b/8] |= 1 << (b % 8)
			} else {
				e[tmBitsOff+b/8] &^= 1 << (b % 8)
			}
		}
		if string(e) != old {
			changed++
			repl[idx] = e
			copy(all[idx*personalSize:], e)
		}
	}
	repl[n] = all
	out, err := ReplaceGarc(garc, repl)
	return out, changed, err
}

// personalEntries lit a/2/1/8 : entrées de 0x40 octets (espèces puis formes), et à l'index n la dernière
// entrée qui recopie toutes les autres. Vérifie Bulbizarre.
func personalEntries(garc []byte) ([][]byte, int, error) {
	var entries [][]byte
	for i := 0; ; i++ {
		subs, err := garcEntryOrEnd(garc, i)
		if err != nil {
			return nil, 0, err
		}
		if subs == nil {
			break
		}
		if len(subs) != 1 {
			return nil, 0, fmt.Errorf("a/2/1/8 : entrée %d inattendue", i)
		}
		entries = append(entries, append([]byte{}, subs[0]...))
	}
	n := len(entries) - 1 // la dernière recopie les autres
	if n <= maxSpecies {
		return nil, 0, fmt.Errorf("a/2/1/8 : %d entrées seulement", len(entries))
	}
	all := entries[n]
	if len(all) != n*personalSize {
		return nil, 0, errors.New("a/2/1/8 : entrée de recopie inattendue")
	}
	for i := 0; i < n; i++ {
		if len(entries[i]) != personalSize || string(all[i*personalSize:(i+1)*personalSize]) != string(entries[i]) {
			return nil, 0, fmt.Errorf("a/2/1/8 : entrée %d inattendue", i)
		}
	}
	if b := entries[1]; b[0] != 45 || b[1] != 49 || b[4] != 65 || b[6] != 11 || b[7] != 3 {
		return nil, 0, errors.New("a/2/1/8 : Bulbizarre non reconnu")
	}
	return entries, n, nil
}

// garcEntryOrEnd : sous-fichiers de l'entrée i, ou nil après la dernière entrée.
func garcEntryOrEnd(d []byte, i int) ([][]byte, error) {
	if len(d) < 0x1C {
		return nil, errors.New("archive GARC attendue")
	}
	o := int(le.Uint32(d[4:]))
	if o+12 > len(d) {
		return nil, errors.New("GARC : table OTAF absente")
	}
	if i >= int(le.Uint16(d[o+8:])) {
		return nil, nil
	}
	return romread.GarcEntry(d, i)
}
