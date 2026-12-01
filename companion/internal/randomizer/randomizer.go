// Package randomizer : randomiseur de coop des rencontres sauvages de X/Y 1.0.
//
// Tout est fabriqué sur la machine du joueur, à partir de SA ROM : l'archive des rencontres a/0/1/2 est
// lue dans le jeu, les espèces sont tirées avec une graine, et le fichier complet est écrit dans le
// dossier des mods d'Azahar (load/mods/<TitleID>/romfs/a/0/1/2, chargé à la place de celui du jeu :
// vérifié sur le Mac le 30/11). Rien du jeu n'est distribué.
//
// Format (pk3DS, vérifié sur X et Y) : 361 entrées, entrée n = zone n (360 = en-têtes des zones). Chaque
// entrée est compressée en LZ11. Les rencontres commencent à u32(+0x10) + 0x10 : 94 cases de 4 octets
// (espèce sur 11 bits, forme sur 5, niveau min, niveau max) dans l'ordre herbe 12, fleurs jaunes 12,
// violettes 12, rouges 12, hautes herbes 12, surf 5, éclate-roc 5, cannes 3 + 3 + 3, hordes 3 × 5.
//
// Tirage : dans une zone, chaque espèce d'origine est remplacée par une espèce tirée de (graine, zone,
// première case de l'espèce dans la zone). Une espèce présente sur plusieurs cases garde donc ses chances
// d'apparition (essai du 30/11 : tirer chaque case à part donnait 12 espèces différentes par herbe), une
// horde d'une seule espèce le reste, et deux joueurs avec la même graine ont les mêmes Pokémon, même l'un
// sur X et l'autre sur Y. Comparaison du Mac le 01/12 (graine 4242) : 49 zones sur 53 identiques ; X et Y
// ne rangent pas les mêmes espèces aux mêmes cases dans 4 zones, d'où trois cases tirées différemment
// (zone 157 case 69, une case d'une horde de la zone 269, zone 315 case 10) et une horde dont l'intrus
// change de case (270). Accepté : ces écarts viennent du jeu lui-même, et tirer chaque case à part
// casserait les chances d'apparition. Les niveaux ne changent pas ; une case vide reste vide.
// Légendaires et fabuleux exclus ; forme 0 (toujours valide).
package randomizer

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gfx"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

const (
	Path       = "a/0/1/2"
	slots      = 94
	blockSize  = slots * 4
	hordeStart = 79 // 3 hordes de 5 cases à la fin
	maxSpecies = 721
)

var le = binary.LittleEndian

// Titres de X et Y 1.0 (dossier des mods d'Azahar).
const (
	TitleX = "0004000000055D00"
	TitleY = "0004000000055E00"
)

var legendary = map[uint16]bool{}

func init() {
	for _, s := range []uint16{144, 145, 146, 150, 151, 243, 244, 245, 249, 250, 251, 377, 378, 379, 380, 381, 382,
		383, 384, 385, 386, 480, 481, 482, 483, 484, 485, 486, 487, 488, 489, 490, 491, 492, 493, 494, 638,
		639, 640, 641, 642, 643, 644, 645, 646, 647, 648, 649, 716, 717, 718, 719, 720, 721} {
		legendary[s] = true
	}
}

// Pool : espèces que le tirage peut donner.
func Pool() []uint16 {
	var out []uint16
	for s := uint16(1); s <= maxSpecies; s++ {
		if !legendary[s] {
			out = append(out, s)
		}
	}
	return out
}

// splitmix64 : générateur simple et stable d'une version à l'autre (la graine doit donner le même
// résultat chez les deux joueurs, quelle que soit leur version de Go).
func splitmix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

// SpeciesFor : espèce tirée pour cette graine dans la zone zone, à la place de l'espèce dont la
// première case dans la zone est slot (options par défaut).
func SpeciesFor(seed uint64, zone, slot int) uint16 {
	return pick(Pool(), seed, zone, uint16(slot))
}

func pick(pool []uint16, seed uint64, zone int, orig uint16) uint16 {
	h := splitmix64(seed ^ splitmix64(uint64(zone)<<16|uint64(orig)))
	return pool[h%uint64(len(pool))]
}

// Report : résumé du tirage.
type Report struct {
	Zones, Slots int
	Trainer      int // Pokémon de dresseurs tirés
	Gifts        int // starters, dons et Pokémon fixes tirés
	TMs          int // CT changées
	Items        int // objets au sol et cachés mélangés
	Learners     int // espèces et formes dont les CT apprenables ont changé
	Abilities    int // espèces et formes dont les talents ont changé
	Moves        int // listes d'attaques apprises par niveau tirées
}

// Randomize renvoie l'archive a/0/1/2 avec les espèces tirées pour cette graine (options par défaut).
func Randomize(garc []byte, seed uint64) ([]byte, Report, error) {
	return RandomizeWith(garc, seed, Options{}, nil)
}

// RandomizeWith : idem avec des options ; stages (stade d'évolution de chaque espèce, voir Stages) n'est
// nécessaire que pour les options « base » et « stade ».
func RandomizeWith(garc []byte, seed uint64, o Options, stages map[uint16]int) ([]byte, Report, error) {
	var rep Report
	pl, err := newPools(o, stages)
	if err != nil {
		return nil, rep, err
	}
	entries, err := romread.Garc(garc)
	if err != nil {
		return nil, rep, err
	}
	if len(entries) < 300 {
		return nil, rep, fmt.Errorf("archive des rencontres inattendue (%d entrées)", len(entries))
	}
	repl := map[int][]byte{}
	for zone, e := range entries {
		if zone == len(entries)-1 || len(e) == 0 {
			continue // en-têtes des zones
		}
		d, err := gfx.Decompress(e)
		if err != nil {
			continue
		}
		if len(d) < 0x14 {
			continue
		}
		off := int(le.Uint32(d[0x10:])) + 0x10
		if off <= 0x10 || off+blockSize > len(d) {
			continue // zone sans rencontres
		}
		changed := false
		// Clé du tirage : première case de la zone où paraît l'espèce d'origine, pas l'espèce elle-même.
		// X et Y ont les mêmes tables, aux exclusivités près (Scarabrute dans X là où Y a Scarhino) :
		// avec la même graine, les deux jeux tirent ainsi les mêmes Pokémon (relevé le 01/12 : la clé par
		// espèce donnait un Pokémon différent dans chaque jeu à ces places-là).
		first := map[uint16]int{}
		for s := 0; s < slots; s++ {
			p := off + 4*s
			v := le.Uint16(d[p:])
			sp := v & 0x7FF
			if sp == 0 || sp > maxSpecies {
				continue
			}
			key, seen := first[sp]
			if !seen {
				key = s
				first[sp] = s
			}
			le.PutUint16(d[p:], pick(pl.forOrig(sp), seed, zone, uint16(key)))
			rep.Slots++
			changed = true
		}
		if changed {
			repl[zone] = CompressLZ11(d)
			rep.Zones++
		}
	}
	if rep.Zones == 0 {
		return nil, rep, errors.New("aucune rencontre trouvée dans l'archive")
	}
	out, err := ReplaceGarc(garc, repl)
	return out, rep, err
}

// ReplaceGarc reconstruit une archive GARC (version 4 de X/Y) en remplaçant le sous-fichier unique de
// certaines entrées. Les tables gardent leur forme ; positions, tailles et en-tête sont recalculés.
func ReplaceGarc(d []byte, repl map[int][]byte) ([]byte, error) {
	if len(d) < 0x1C || string(d[:4]) != "CRAG" {
		return nil, errors.New("archive GARC attendue")
	}
	hl, dataOff := int(le.Uint32(d[4:])), int(le.Uint32(d[0x10:]))
	o := hl
	if o+12 > len(d) || string(d[o:o+4]) != "OTAF" {
		return nil, errors.New("GARC : table OTAF absente")
	}
	n := int(le.Uint16(d[o+8:]))
	b := o + int(le.Uint32(d[o+4:]))
	if b+12 > len(d) || string(d[b:b+4]) != "BTAF" {
		return nil, errors.New("GARC : table BTAF absente")
	}
	fimb := b + int(le.Uint32(d[b+4:]))
	if fimb+12 > len(d) || string(d[fimb:fimb+4]) != "BMIF" {
		return nil, errors.New("GARC : bloc BMIF absent")
	}
	head := append([]byte{}, d[:dataOff]...)
	var data []byte
	largest := 0
	for i := 0; i < n; i++ {
		p := b + 12 + int(le.Uint32(d[o+12+4*i:]))
		bits := le.Uint32(d[p:])
		k := 0
		for bit := uint32(0); bit < 32; bit++ {
			if bits&(1<<bit) == 0 {
				continue
			}
			q := p + 4 + 12*k
			st, ln := dataOff+int(le.Uint32(d[q:])), int(le.Uint32(d[q+8:]))
			if st < 0 || st+ln > len(d) {
				return nil, errors.New("GARC : sous-fichier hors de l'archive")
			}
			sub := d[st : st+ln]
			if r, ok := repl[i]; ok && k == 0 {
				sub = r
			}
			start := len(data)
			data = append(data, sub...)
			for len(data)%4 != 0 {
				data = append(data, 0)
			}
			le.PutUint32(head[q:], uint32(start))
			le.PutUint32(head[q+4:], uint32(len(data)))
			le.PutUint32(head[q+8:], uint32(len(sub)))
			largest = max(largest, len(sub))
			k++
		}
	}
	le.PutUint32(head[fimb+8:], uint32(len(data)))
	le.PutUint32(head[0x14:], uint32(len(head)+len(data)))
	if hl >= 0x1C {
		le.PutUint32(head[0x18:], uint32(largest))
	}
	return append(head, data...), nil
}
