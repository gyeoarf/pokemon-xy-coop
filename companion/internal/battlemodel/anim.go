package battlemodel

import (
	"errors"
	"math"
	"sort"
)

// Animations d'un paquet : u32 nombre n, n u32 décalages (0 = absente), 4 octets recopiés, puis les
// animations alignées sur 4. Emplacement 0 : squelette.

// PackEntries découpe un paquet d'animations : animations par emplacement, et les 4 octets qui suivent
// la table. Une animation va de son début au décalage suivant (dans l'ordre croissant).
func PackEntries(src []byte) (map[int][]byte, []byte, error) {
	if len(src) < 4 {
		return nil, nil, errors.New("paquet d'animations trop court")
	}
	n := int(le.Uint32(src))
	if n < 0 || 8+4*n > len(src) {
		return nil, nil, errors.New("paquet d'animations : table hors du fichier")
	}
	offs := make([]int, n)
	ends := []int{len(src)}
	for i := range offs {
		offs[i] = int(le.Uint32(src[4+4*i:]))
		if offs[i] != 0 {
			if offs[i] > len(src) {
				return nil, nil, errors.New("paquet d'animations : entrée hors du fichier")
			}
			ends = append(ends, offs[i])
		}
	}
	sort.Ints(ends)
	extra := append([]byte{}, src[4+4*n:8+4*n]...)
	out := map[int][]byte{}
	for i, o := range offs {
		if o == 0 {
			continue
		}
		// Premier décalage égal dans la liste triée, puis le suivant (comme la référence).
		k := sort.SearchInts(ends, o)
		if k+1 < len(ends) {
			out[i] = src[o:ends[k+1]]
		}
	}
	return out, extra, nil
}

// PackMulti construit un paquet de n emplacements ; toutes les animations sauf le squelette (0) sont
// mises à l'échelle k.
func PackMulti(items map[int][]byte, extra []byte, k float64, n int) ([]byte, error) {
	offs := make([]uint32, n)
	var body []byte
	base := 4 + 4*n + 4
	keys := make([]int, 0, len(items))
	for d := range items {
		keys = append(keys, d)
	}
	sort.Ints(keys)
	for _, d := range keys {
		if d < 0 || d >= n {
			return nil, errors.New("emplacement d'animation hors du paquet")
		}
		e := items[d]
		if d != 0 && k != 1 {
			var err error
			if e, err = MotionScale(e, k); err != nil {
				return nil, err
			}
		}
		offs[d] = uint32(base + len(body))
		body = append(body, e...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	out := le.AppendUint32(nil, uint32(n))
	for _, o := range offs {
		out = le.AppendUint32(out, o)
	}
	out = append(out, extra...)
	return append(out, body...), nil
}

type motion struct {
	frames int
	octs   []int
	kfl    [][]int
	data   []byte
}

// parseMotion : u16 nombre d'octals, u16 nombre d'images, octals par 8 dans 3 octets, listes d'images clés
// (u8, ou u16 au-delà de 255 images, alignées sur 2), alignement 4, puis les données.
func parseMotion(m []byte) (*motion, error) {
	if len(m) < 4 {
		return nil, errors.New("animation trop courte")
	}
	oc, frames := int(le.Uint16(m)), int(le.Uint16(m[2:]))
	p := 4
	mo := &motion{frames: frames}
	cur := 0
	for i := 0; i < oc; i++ {
		if i&7 == 0 {
			if p+3 > len(m) {
				return nil, errors.New("animation tronquée")
			}
			cur = int(m[p]) | int(m[p+1])<<8 | int(m[p+2])<<16
			p += 3
		}
		mo.octs = append(mo.octs, cur&7)
		cur >>= 3
	}
	f16 := frames > 0xFF
	if f16 && p&1 != 0 {
		p++
	}
	for _, o := range mo.octs {
		if o <= 5 {
			continue
		}
		var l []int
		if f16 {
			if p+2 > len(m) {
				return nil, errors.New("animation tronquée")
			}
			c := int(le.Uint16(m[p:]))
			p += 2
			if p+2*c > len(m) {
				return nil, errors.New("animation tronquée")
			}
			for j := 0; j < c; j++ {
				l = append(l, int(le.Uint16(m[p+2*j:])))
			}
			p += 2 * c
		} else {
			if p+1 > len(m) {
				return nil, errors.New("animation tronquée")
			}
			c := int(m[p])
			p++
			if p+c > len(m) {
				return nil, errors.New("animation tronquée")
			}
			for j := 0; j < c; j++ {
				l = append(l, int(m[p+j]))
			}
			p += c
		}
		mo.kfl = append(mo.kfl, l)
	}
	p = (p + 3) &^ 3
	if p > len(m) {
		p = len(m)
	}
	mo.data = m[p:]
	return mo, nil
}

func (mo *motion) build() []byte {
	out := le.AppendUint16(nil, uint16(len(mo.octs)))
	out = le.AppendUint16(out, uint16(mo.frames))
	for i := 0; i < len(mo.octs); i += 8 {
		v := 0
		for j := 0; j < 8 && i+j < len(mo.octs); j++ {
			v |= mo.octs[i+j] << (3 * j)
		}
		out = append(out, byte(v), byte(v>>8), byte(v>>16))
	}
	f16 := mo.frames > 0xFF
	if f16 && len(out)&1 != 0 {
		out = append(out, 0)
	}
	for _, l := range mo.kfl {
		if f16 {
			out = le.AppendUint16(out, uint16(len(l)))
			for _, v := range l {
				out = le.AppendUint16(out, uint16(v))
			}
		} else {
			out = append(out, byte(len(l)))
			for _, v := range l {
				out = append(out, byte(v))
			}
		}
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return append(out, mo.data...)
}

func f32(v float64) []byte { return le.AppendUint32(nil, math.Float32bits(float32(v))) }

// MotionScale met l'os 0 à l'échelle k (le moteur ignore l'échelle des os du modèle) : translation
// multipliée, vecteur d'échelle créé (constantes k, k, k) s'il est absent, multiplié sinon. Octals :
// 1 vecteur absent ; 0 zéro ; 2/3/4 angles constants ; 5 float constant ; 6 liste linéaire (n+2 floats) ;
// 7 liste d'Hermite (2×(n+2) floats). Les octals 0 et 1 du début sont recopiés.
func MotionScale(m []byte, k float64) ([]byte, error) {
	mo, err := parseMotion(m)
	if err != nil {
		return nil, err
	}
	if len(mo.octs) < 2 {
		return nil, errors.New("animation sans os")
	}
	no := append([]int{}, mo.octs[:2]...)
	var nd []byte
	var nk [][]int
	d, ki := 0, 0
	take := func(o int, scale float64) ([]byte, error) {
		switch o {
		case 5:
			if d+4 > len(mo.data) {
				return nil, errors.New("animation : données tronquées")
			}
			v := math.Float32frombits(le.Uint32(mo.data[d:]))
			d += 4
			return f32(float64(v) * scale), nil
		case 6, 7:
			if ki >= len(mo.kfl) {
				return nil, errors.New("animation : liste d'images clés absente")
			}
			n := len(mo.kfl[ki]) + 2
			if o == 7 {
				n *= 2
			}
			nk = append(nk, mo.kfl[ki])
			ki++
			if d+4*n > len(mo.data) {
				return nil, errors.New("animation : données tronquées")
			}
			var out []byte
			for j := 0; j < n; j++ {
				v := math.Float32frombits(le.Uint32(mo.data[d+4*j:]))
				out = append(out, f32(float64(v)*scale)...)
			}
			d += 4 * n
			return out, nil
		}
		return nil, nil
	}
	elem := 0
	for i := 2; i < len(mo.octs); i++ {
		o := mo.octs[i]
		if o == 1 {
			if elem == 6 { // échelle de l'os 0 absente : on la crée
				no = append(no, 5, 5, 5)
				nd = append(nd, f32(k)...)
				nd = append(nd, f32(k)...)
				nd = append(nd, f32(k)...)
			} else {
				no = append(no, 1)
			}
			elem += 3
			continue
		}
		sc := 1.0
		if elem < 3 || (elem >= 6 && elem < 9) {
			sc = k
		}
		if elem >= 6 && elem < 9 && o == 0 {
			no = append(no, 5)
			nd = append(nd, f32(0)...)
		} else {
			no = append(no, o)
			b, err := take(o, sc)
			if err != nil {
				return nil, err
			}
			nd = append(nd, b...)
		}
		elem++
	}
	if d > len(mo.data) {
		return nil, errors.New("animation : données tronquées")
	}
	out := &motion{frames: mo.frames, octs: no, kfl: nk, data: append(nd, mo.data[d:]...)}
	return out.build(), nil
}

// MM : conteneur de modèle de carte (« MM », u16 nombre, décalages, en-tête complété à 0x80, fichiers
// alignés sur 0x80).
func MM(files ...[]byte) []byte {
	n := len(files)
	var body []byte
	offs := make([]uint32, 0, n+1)
	for _, f := range files {
		offs = append(offs, uint32(0x80+len(body)))
		body = append(body, f...)
		for len(body)%0x80 != 0 {
			body = append(body, 0)
		}
	}
	offs = append(offs, uint32(0x80+len(body)))
	head := append([]byte("MM"), byte(n), byte(n>>8))
	for _, o := range offs {
		head = le.AppendUint32(head, o)
	}
	for len(head)%0x80 != 0 {
		head = append(head, 0)
	}
	return append(head, body...)
}

// Container découpe un conteneur à deux lettres (« PC », « PT », « PB », « PK », « MM »...).
func Container(b []byte) ([][]byte, error) {
	if len(b) < 8 {
		return nil, errors.New("conteneur trop court")
	}
	k := int(le.Uint16(b[2:]))
	if 4+4*(k+1) > len(b) {
		return nil, errors.New("conteneur : table hors du fichier")
	}
	out := make([][]byte, k)
	for j := 0; j < k; j++ {
		a, e := int(le.Uint32(b[4+4*j:])), int(le.Uint32(b[8+4*j:]))
		if a > e || e > len(b) {
			return nil, errors.New("conteneur : fichier hors du conteneur")
		}
		out[j] = b[a:e]
	}
	return out, nil
}
