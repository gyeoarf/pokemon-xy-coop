package romread

import (
	"errors"
	"fmt"
)

// Code renvoie le code du jeu (.code de l'ExeFS), décompressé s'il l'est. Les adresses du jeu en
// mémoire correspondent à 0x100000 + position dans ce fichier.
func (r *Rom) Code() ([]byte, error) {
	nh, err := r.at(r.ncch+0x100, 0x100)
	if err != nil {
		return nil, err
	}
	exefs := r.ncch + int64(le.Uint32(nh[0xA0:]))*0x200
	h, err := r.at(exefs, 0x200)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 10; i++ {
		e := h[16*i:]
		name := string(e[:8])
		if name != ".code\x00\x00\x00" {
			continue
		}
		off, size := le.Uint32(e[8:]), le.Uint32(e[12:])
		if size == 0 || size > 64<<20 {
			return nil, errors.New("code du jeu : taille invraisemblable")
		}
		d, err := r.at(exefs+0x200+int64(off), int(size))
		if err != nil {
			return nil, err
		}
		ex, err := r.at(r.ncch+0x200, 0x10) // en-tête étendu : octet 0xD bit 0 = code compressé
		if err == nil && ex[0xD]&1 == 1 {
			return BLZ(d)
		}
		return d, nil
	}
	return nil, errors.New("code du jeu introuvable dans l'ExeFS")
}

// BLZ défait la compression « LZ à rebours » du code des jeux 3DS.
func BLZ(src []byte) ([]byte, error) {
	n := len(src)
	if n < 8 {
		return nil, errors.New("BLZ : trop court")
	}
	tb := le.Uint32(src[n-8:])
	extra := int(le.Uint32(src[n-4:]))
	top, bottom := int(tb&0xFFFFFF), int(tb>>24)
	if extra < 0 || extra > 64<<20 || top > n || bottom > top || bottom < 8 {
		return nil, fmt.Errorf("BLZ : pied invalide (%d, %d, %d)", top, bottom, extra)
	}
	out := make([]byte, n+extra)
	copy(out, src)
	dst, s, end := len(out), n-bottom, n-top
	for s > end {
		s--
		flag := out[s]
		for i := 0; i < 8; i++ {
			if flag<<i&0x80 == 0 {
				if dst-end < 1 || s-end < 1 {
					return nil, errors.New("BLZ : données corrompues")
				}
				dst--
				s--
				out[dst] = out[s]
			} else {
				if s-end < 2 {
					return nil, errors.New("BLZ : données corrompues")
				}
				s--
				sz := int(out[s])
				s--
				off := ((sz&0xF)<<8 | int(out[s])) + 3
				sz = sz>>4&0xF + 3
				if sz > dst-end || dst+off > len(out) {
					return nil, errors.New("BLZ : renvoi hors des données")
				}
				p := dst + off
				for j := 0; j < sz; j++ {
					dst--
					p--
					out[dst] = out[p]
				}
			}
			if s-end <= 0 {
				break
			}
		}
	}
	return out, nil
}

// GarcEntry renvoie tous les sous-fichiers de l'entrée i d'une archive GARC (par exemple un par
// langue), dans l'ordre.
func GarcEntry(d []byte, i int) ([][]byte, error) {
	if len(d) < 0x1C || string(d[:4]) != "CRAG" {
		return nil, errors.New("archive GARC attendue")
	}
	hl, dataOff := int(le.Uint32(d[4:])), int(le.Uint32(d[0x10:]))
	o := hl
	if o+12 > len(d) || string(d[o:o+4]) != "OTAF" {
		return nil, errors.New("GARC : table OTAF absente")
	}
	n := int(le.Uint16(d[o+8:]))
	if i < 0 || i >= n || o+12+4*n > len(d) {
		return nil, errors.New("GARC : entrée hors de l'archive")
	}
	b := o + int(le.Uint32(d[o+4:]))
	p := b + 12 + int(le.Uint32(d[o+12+4*i:]))
	if p+4 > len(d) {
		return nil, errors.New("GARC : table BTAF corrompue")
	}
	bits := le.Uint32(d[p:])
	var out [][]byte
	for k := 0; bits != 0; bits >>= 1 {
		if bits&1 == 0 {
			continue
		}
		q := p + 4 + 12*k
		k++
		if q+12 > len(d) {
			return nil, errors.New("GARC : table BTAF corrompue")
		}
		st, ln := dataOff+int(le.Uint32(d[q:])), int(le.Uint32(d[q+8:]))
		if st < 0 || ln < 0 || st+ln > len(d) {
			return nil, errors.New("GARC : sous-fichier hors de l'archive")
		}
		out = append(out, d[st:st+ln])
	}
	return out, nil
}

// IconTable : table des icônes de l'écran d'équipe, trouvée dans le code du jeu (X et Y 1.0 : à
// 0x53EA98 en mémoire dans X, vérifiée en jeu le 30/11). 723 entrées de 16 octets (espèce 0..722) :
// +0 icône de base, +2 icône femelle, +4 pointeur vers les icônes par forme, +0xC nombre de formes.
type IconTable struct {
	code []byte
	off  int
}

const codeBase = 0x100000

func (t *IconTable) u16(addr int) (int, bool) {
	o := addr - codeBase
	if o < 0 || o+2 > len(t.code) {
		return 0, false
	}
	return int(le.Uint16(t.code[o:])), true
}

func (t *IconTable) entry(sp int) (base, fem, formPtr, forms int) {
	e := t.code[t.off+16*sp:]
	return int(le.Uint16(e)), int(le.Uint16(e[2:])), int(le.Uint32(e[4:])), int(le.Uint16(e[0xC:]))
}

// Icon : numéro de l'icône (entrée de a/0/9/3) d'un Pokémon, comme la fonction du jeu.
func (t *IconTable) Icon(species, form, gender int, egg bool) int {
	if egg || species <= 0 || species > 721 {
		return 944
	}
	base, fem, ptr, forms := t.entry(species)
	if form < forms {
		if v, ok := t.u16(ptr + 2*form); ok {
			return v
		}
	}
	if gender == 1 {
		return fem
	}
	return base
}

// FindIconTable cherche la table dans le code par ses valeurs connues (vérifiées dans X 1.0) :
// espèce 1 -> 1 ; 25 -> 29 ; 150 -> formes [169, 167, 168] ; 721 -> 942.
func FindIconTable(code []byte) (*IconTable, error) {
	for off := 0; off+16*723 <= len(code); off += 4 {
		t := &IconTable{code: code, off: off}
		if b, f, _, _ := t.entry(1); b != 1 || f != 1 {
			continue
		}
		if b, _, _, _ := t.entry(25); b != 29 {
			continue
		}
		if b, _, _, _ := t.entry(721); b != 942 {
			continue
		}
		_, _, ptr, n := t.entry(150)
		if n != 3 {
			continue
		}
		a, ok1 := t.u16(ptr)
		b, ok2 := t.u16(ptr + 2)
		c, ok3 := t.u16(ptr + 4)
		if ok1 && ok2 && ok3 && a == 169 && b == 167 && c == 168 {
			return t, nil
		}
	}
	return nil, errors.New("table des icônes introuvable dans le code du jeu")
}
