package randomizer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Objets au sol et cachés (format repris d'UPR ZX, GPL-3.0, non encore vérifié en jeu) : dans l'archive
// des scripts a/0/3/1, deux scripts AMX contiennent la liste des objets ramassables, un objet tous les
// 12 octets (u16 objet en +0) jusqu'à la fin des données décompressées du script :
//   - entrée 17, à partir de 0xB04 : objets au sol (Poké Balls posées sur la carte) ;
//   - entrée 26, à partir de 0xB18 : objets cachés.
//
// Les objets ordinaires sont mélangés entre eux, dans chaque liste (pas de nouvel objet : rien
// d'introuvable ou d'interdit ne peut apparaître). CT, CS, objets rares, Master Ball et objets inutilisés restent à leur place.
const (
	ScriptPath = "a/0/3/1"

	fieldItemsEntry, fieldItemsOff   = 17, 0xB04
	hiddenItemsEntry, hiddenItemsOff = 26, 0xB18

	amxMagic = 0x0A0AF1E0
	maxItem  = 775
)

// fixedItem : objets jamais déplacés (liste d'UPR ZX pour X/Y, plus la Master Ball).
func fixedItem(id uint16) bool {
	ranges := [][2]uint16{
		{0, 1}, {113, 115}, {120, 133}, {216, 216}, {328, 427}, {428, 503}, {505, 536}, {574, 574},
		{578, 579}, {592, 638}, {641, 643}, {651, 651}, {689, 698}, {700, 703}, {705, 707}, {712, 714},
		{716, maxItem},
	}
	for _, r := range ranges {
		if id >= r[0] && id <= r[1] {
			return true
		}
	}
	return false
}

// amxScript : script AMX dont les instructions sont compressées (entiers de 7 bits par octet).
type amxScript struct {
	head []byte // en-tête jusqu'au début des instructions
	data []byte // instructions décompressées
}

func readAMX(b []byte) (*amxScript, error) {
	if len(b) < 0x1C || le.Uint32(b[4:]) != amxMagic {
		return nil, errors.New("script AMX attendu")
	}
	length, start, final := int(le.Uint32(b)), int(le.Uint32(b[0xC:])), int(le.Uint32(b[0x14:]))
	if length > len(b) || start < 0x1C || start > length || final < start || (final-start)%4 != 0 {
		return nil, errors.New("script AMX : en-tête invalide")
	}
	data, err := amxDecode(b[start:length], final-start)
	if err != nil {
		return nil, err
	}
	return &amxScript{head: append([]byte{}, b[:start]...), data: data}, nil
}

func (a *amxScript) bytes() []byte {
	out := append(append([]byte{}, a.head...), amxEncode(a.data)...)
	le.PutUint32(out, uint32(len(out)))
	return out
}

func amxDecode(src []byte, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	var x int32
	j := 0
	for f := 0; len(out) < n; f++ {
		if f >= len(src) {
			return nil, errors.New("script AMX : données tronquées")
		}
		b := src[f]
		v := int32(b & 0x7F)
		j++
		if j == 1 {
			x = v
			if v>>6 != 0 {
				x = v | ^0x3F
			}
		} else {
			x = x<<7 | v
		}
		if b&0x80 != 0 {
			continue
		}
		out = binary.LittleEndian.AppendUint32(out, uint32(x))
		j = 0
	}
	return out, nil
}

func amxEncode(d []byte) []byte {
	var out []byte
	for i := 0; i+4 <= len(d); i += 4 {
		ins := le.Uint32(d[i:])
		sign := ins&0x80000000 != 0
		shadow := ins
		if sign {
			shadow = ^ins
		}
		var bs []byte
		for x := ins; ; {
			b := byte(x & 0x7F)
			if len(bs) > 0 {
				b |= 0x80
			}
			bs = append(bs, b)
			x >>= 7
			shadow >>= 7
			if shadow == 0 {
				break
			}
		}
		if len(bs) < 5 {
			want := byte(0)
			if sign {
				want = 0x40
			}
			if bs[len(bs)-1]&0x40 != want {
				if sign {
					bs = append(bs, 0xFF)
				} else {
					bs = append(bs, 0x80)
				}
			}
		}
		for k := len(bs) - 1; k >= 0; k-- {
			out = append(out, bs[k])
		}
	}
	return out
}

// ItemsTrial : mode d'essai (variable COOP_OBJETS_ESSAI) : "identite" réécrit les deux scripts sans rien
// changer (contrôle du conteneur). Vide = tirage normal.
var ItemsTrial = os.Getenv("COOP_OBJETS_ESSAI")

// encLen : taille compressée d'une instruction AMX.
func encLen(v uint32) int {
	var b [4]byte
	le.PutUint32(b[:], v)
	return len(amxEncode(b[:]))
}

// RandomizeItems renvoie l'archive a/0/3/1 avec les objets au sol et cachés mélangés, et leur nombre.
//
// Prudence (gel du jeu à l'entrée de la forêt de Neuvartault le 30/11 avec un mélange entre les deux
// listes, qui changeait la taille des scripts) : la recompression doit redonner exactement les octets
// d'origine, et un objet n'est échangé qu'avec un objet de la même liste dont l'instruction a la même
// taille compressée, si bien que chaque script garde sa taille exacte.
func RandomizeItems(garc []byte, seed uint64) ([]byte, int, error) {
	type list struct {
		entry, off int
		s          *amxScript
		size       int
	}
	lists := []*list{{entry: fieldItemsEntry, off: fieldItemsOff}, {entry: hiddenItemsEntry, off: hiddenItemsOff}}
	total := 0
	for li, l := range lists {
		subs, err := romread.GarcEntry(garc, l.entry)
		if err != nil {
			return nil, 0, err
		}
		if len(subs) != 1 {
			return nil, 0, fmt.Errorf("scripts : entrée %d inattendue", l.entry)
		}
		if l.s, err = readAMX(subs[0]); err != nil {
			return nil, 0, fmt.Errorf("scripts, entrée %d : %w", l.entry, err)
		}
		orig := subs[0][:le.Uint32(subs[0])]
		if string(l.s.bytes()) != string(orig) {
			return nil, 0, fmt.Errorf("scripts, entrée %d : la recompression ne redonne pas le fichier d'origine", l.entry)
		}
		l.size = len(orig)
		groups := map[int][]int{} // taille compressée -> positions
		n := 0
		for p := l.off; p+4 <= len(l.s.data); p += 12 {
			id := le.Uint16(l.s.data[p:])
			if id > maxItem {
				return nil, 0, fmt.Errorf("scripts, entrée %d : objet %d invraisemblable en 0x%X", l.entry, id, p)
			}
			n++
			if !fixedItem(id) {
				k := encLen(le.Uint32(l.s.data[p:]))
				groups[k] = append(groups[k], p)
			}
		}
		if n < 20 {
			return nil, 0, fmt.Errorf("scripts, entrée %d : liste d'objets trop courte (%d)", l.entry, n)
		}
		if ItemsTrial == "identite" {
			continue
		}
		for k := 1; k <= 5; k++ {
			pos := groups[k]
			items := make([]uint16, len(pos))
			for i, p := range pos {
				items[i] = le.Uint16(l.s.data[p:])
			}
			for i := len(items) - 1; i > 0; i-- {
				r := int(splitmix64(seed^0x6974^splitmix64(uint64(li)<<40|uint64(k)<<32|uint64(i))) % uint64(i+1))
				items[i], items[r] = items[r], items[i]
			}
			for i, p := range pos {
				le.PutUint16(l.s.data[p:], items[i])
				if encLen(le.Uint32(l.s.data[p:])) != k {
					return nil, 0, fmt.Errorf("scripts, entrée %d : taille changée en 0x%X", l.entry, p)
				}
			}
			total += len(pos)
		}
	}
	repl := map[int][]byte{}
	for _, l := range lists {
		b := l.s.bytes()
		if len(b) != l.size {
			return nil, 0, fmt.Errorf("scripts, entrée %d : taille changée (%d au lieu de %d)", l.entry, len(b), l.size)
		}
		repl[l.entry] = b
	}
	out, err := ReplaceGarc(garc, repl)
	return out, total, err
}
