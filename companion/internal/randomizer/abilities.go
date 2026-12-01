package randomizer

import (
	"errors"
)

// Talents (fiche personnelle a/2/1/8, format de pk3DS, vérifié sur Bulbizarre : Engrais, Engrais,
// Chlorophylle) : octet 0x18 talent 1, 0x19 talent 2, 0x1A talent caché.
//
// Chaque espèce reçoit des talents tirés au hasard ; une espèce qui n'avait qu'un talent (talent 1 =
// talent 2) n'en a toujours qu'un. Avec family, une évolution garde les talents de sa forme de base.
// Quelques talents liés à une espèce sont exclus (Garde Mystik, Météo, Multi-Type, Don Floral,
// Mode Transe, Déclic Tactique).
const (
	abilityOff = 0x18
	maxAbility = 188 // Aura Inversée : dernier talent de X/Y
)

var bannedAbility = map[byte]bool{0: true, 25: true, 59: true, 121: true, 122: true, 161: true, 176: true}

// RandomizeAbilities renvoie a/2/1/8 avec des talents tirés, et le nombre d'entrées changées.
func RandomizeAbilities(garc, evo []byte, seed uint64, family bool) ([]byte, int, error) {
	pre, err := evoPre(evo)
	if err != nil {
		return nil, 0, err
	}
	entries, n, err := personalEntries(garc)
	if err != nil {
		return nil, 0, err
	}
	if b := entries[1]; b[abilityOff] != 65 || b[abilityOff+1] != 65 || b[abilityOff+2] != 34 {
		return nil, 0, errors.New("a/2/1/8 : talents de Bulbizarre non reconnus")
	}
	var pool []byte
	for a := 1; a <= maxAbility; a++ {
		if !bannedAbility[byte(a)] {
			pool = append(pool, byte(a))
		}
	}
	base := func(s int) int {
		for d := 0; d < 4 && pre[uint16(s)] != 0; d++ {
			s = int(pre[uint16(s)])
		}
		return s
	}
	draw := func(key, k int) byte {
		return pool[splitmix64(seed^0x7461^splitmix64(uint64(key)<<8|uint64(k)))%uint64(len(pool))]
	}
	set := func(e []byte, key int) {
		single := e[abilityOff] == e[abilityOff+1]
		var got []byte
		for k := 0; len(got) < 3 && k < 64; k++ {
			a := draw(key, k)
			dup := false
			for _, g := range got {
				dup = dup || g == a
			}
			if !dup {
				got = append(got, a)
			}
		}
		e[abilityOff], e[abilityOff+1], e[abilityOff+2] = got[0], got[1], got[2]
		if single {
			e[abilityOff+1] = got[0]
		}
	}
	keyOf := map[int]int{}
	for s := 1; s <= maxSpecies; s++ {
		k := s
		if family {
			k = base(s)
		}
		keyOf[s] = k
	}
	for s := 1; s <= maxSpecies; s++ {
		first, forms := int(le.Uint16(entries[s][formFirstOff:])), int(entries[s][formCountOff])
		if first <= maxSpecies || forms < 2 {
			continue
		}
		for f := 0; f < forms-1 && first+f < n; f++ {
			if _, done := keyOf[first+f]; !done {
				keyOf[first+f] = 0x10000 + first + f
				if family {
					keyOf[first+f] = keyOf[s]
				}
			}
		}
	}
	all := entries[n]
	repl := map[int][]byte{}
	changed := 0
	for idx, key := range keyOf {
		e := entries[idx]
		old := string(e)
		set(e, key)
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
