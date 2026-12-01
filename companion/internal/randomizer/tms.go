package randomizer

import (
	"bytes"
	"errors"
)

// Contenu des CT (relevé du Mac le 30/11, X et Y 1.0) : table de 105 attaques u16 dans le code du jeu,
// 8 octets après la signature D4 00 AE 02 AF 02 B0 02 (adresse 0x564796) : indices 0 à 91 = CT01 à CT92,
// 92 à 96 = CS01 à CS05, 97 à 104 = CT93 à CT100. Le correctif est un code.ips posé dans
// load/mods/<TitleID>/exefs/ (appliqué par Azahar, vérifié le 30/11).
//
// Chaque CT reçoit une attaque tirée de la graine, sans doublon ; les CS ne changent pas (il faut pouvoir
// avancer). Limites : la compatibilité des Pokémon avec chaque CT reste celle du jeu, et le texte de
// description de l'objet décrit encore l'ancienne attaque.
var tmSig = []byte{0xD4, 0x00, 0xAE, 0x02, 0xAF, 0x02, 0xB0, 0x02}

const (
	tmCount  = 105
	maxMove  = 617 // dernière attaque de X/Y (Lumière du Néant) ; 618 à 621 n'existent que dans ROSA
	hmFirst  = 92
	hmLast   = 96
	exefsIPS = "exefs/code.ips"
)

// TMPatch renvoie un correctif IPS du code du jeu qui change le contenu des CT, et la nouvelle table.
func TMPatch(code []byte, seed uint64) ([]byte, []uint16, error) {
	i := bytes.Index(code, tmSig)
	if i < 0 || bytes.Index(code[i+1:], tmSig) >= 0 {
		return nil, nil, errors.New("table des CT introuvable dans le code du jeu")
	}
	off := i + len(tmSig)
	if off+2*tmCount > len(code) || off >= 1<<24 {
		return nil, nil, errors.New("table des CT hors du code")
	}
	banned := map[uint16]bool{0: true, 165: true} // Lutte
	for k := hmFirst; k <= hmLast; k++ {
		banned[le.Uint16(code[off+2*k:])] = true
	}
	var pool []uint16
	for m := uint16(1); m <= maxMove; m++ {
		if !banned[m] {
			pool = append(pool, m)
		}
	}
	table := make([]uint16, tmCount)
	used := map[uint16]bool{}
	for k := 0; k < tmCount; k++ {
		if k >= hmFirst && k <= hmLast {
			table[k] = le.Uint16(code[off+2*k:])
			continue
		}
		for n := uint64(0); ; n++ {
			m := pool[splitmix64(seed^0x746D^splitmix64(uint64(k)<<20|n))%uint64(len(pool))]
			if !used[m] {
				used[m] = true
				table[k] = m
				break
			}
		}
	}
	data := make([]byte, 2*tmCount)
	for k, m := range table {
		le.PutUint16(data[2*k:], m)
	}
	ips := []byte("PATCH")
	ips = append(ips, byte(off>>16), byte(off>>8), byte(off), byte(len(data)>>8), byte(len(data)))
	ips = append(ips, data...)
	return append(ips, "EOF"...), table, nil
}
