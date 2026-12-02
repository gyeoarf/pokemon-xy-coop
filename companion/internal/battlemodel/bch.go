// Package battlemodel convertit le modèle de combat d'un Pokémon (a/0/0/7) en modèle de carte (« MM »,
// pour a/0/2/1), afin qu'un Pokémon sans modèle de carte puisse suivre le joueur. Portage de la référence
// Python du fil du Mac (tools/ref-modeles-combat, validée dans le jeu le 01/12). Tout se fait chez le
// joueur, depuis son propre jeu : rien du jeu n'est distribué.
package battlemodel

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
)

var le = binary.LittleEndian

// Sections d'un BCH v7, dans l'ordre de l'en-tête.
const (
	secContents = iota
	secStrings
	secCommands
	secRaw
)

// bch : fichier BCH v7 découpé (sections recopiées, relocations, champs UnInit gardés tels quels).
type bch struct {
	ver    [4]byte
	sec    [4][]byte
	rel    []uint32
	uninit [2]uint32
}

func parseBCH(b []byte) (*bch, error) {
	if len(b) < 0x38 || string(b[:4]) != "BCH\x00" || b[4] != 7 {
		return nil, errors.New("BCH v7 attendu")
	}
	h := &bch{}
	copy(h.ver[:], b[4:8])
	var addr, ln [5]int
	for i := 0; i < 5; i++ {
		addr[i] = int(le.Uint32(b[8+4*i:]))
		ln[i] = int(le.Uint32(b[0x1C+4*i:]))
		if addr[i] < 0 || ln[i] < 0 || addr[i]+ln[i] > len(b) {
			return nil, errors.New("BCH : section hors du fichier")
		}
	}
	h.uninit = [2]uint32{le.Uint32(b[0x30:]), le.Uint32(b[0x34:])}
	for i := 0; i < 4; i++ {
		h.sec[i] = append([]byte{}, b[addr[i]:addr[i]+ln[i]]...)
	}
	for i := 0; i+4 <= ln[4]; i += 4 {
		h.rel = append(h.rel, le.Uint32(b[addr[4]+i:]))
	}
	return h, nil
}

// build : sections posées à 0x38, chaînes à la suite, commandes alignées sur 0x10, brut sur 0x80, puis
// les relocations.
func (h *bch) build() []byte {
	var body []byte
	var addr [5]int
	for i, al := range [4]int{1, 1, 0x10, 0x80} {
		for (0x38+len(body))%al != 0 {
			body = append(body, 0)
		}
		addr[i] = 0x38 + len(body)
		body = append(body, h.sec[i]...)
	}
	addr[4] = 0x38 + len(body)
	for _, r := range h.rel {
		body = le.AppendUint32(body, r)
	}
	out := append([]byte("BCH\x00"), h.ver[:]...)
	out = out[:8]
	copy(out[4:8], h.ver[:])
	for i := 0; i < 5; i++ {
		out = le.AppendUint32(out, uint32(addr[i]))
	}
	for i := 0; i < 4; i++ {
		out = le.AppendUint32(out, uint32(len(h.sec[i])))
	}
	out = le.AppendUint32(out, uint32(4*len(h.rel)))
	out = le.AppendUint32(out, h.uninit[0])
	out = le.AppendUint32(out, h.uninit[1])
	return append(out, body...)
}

// targetSection : section visée par un type de relocation (0 contenu, 1 chaînes, 2/3 commandes, sinon brut).
func targetSection(t uint32) int {
	switch t {
	case 0:
		return secContents
	case 1:
		return secStrings
	case 2, 3:
		return secCommands
	}
	return secRaw
}

func u32(b []byte, p int) (uint32, error) {
	if p < 0 || p+4 > len(b) {
		return 0, errors.New("BCH : lecture hors de la section")
	}
	return le.Uint32(b[p:]), nil
}

// Merge ajoute les sections du BCH de textures à la suite de celles du BCH du modèle, décale ses
// relocations, puis branche le dictionnaire des textures du modèle (contenu+0x24) sur celui des textures.
// L'en-tête du modèle (et ses champs UnInit) est gardé.
func Merge(model, tex []byte) ([]byte, error) {
	m, err := parseBCH(model)
	if err != nil {
		return nil, fmt.Errorf("modèle : %w", err)
	}
	t, err := parseBCH(tex)
	if err != nil {
		return nil, fmt.Errorf("textures : %w", err)
	}
	var shift [4]int
	for i, al := range [4]int{4, 1, 4, 0x80} {
		for len(m.sec[i])%al != 0 {
			m.sec[i] = append(m.sec[i], 0)
		}
		shift[i] = len(m.sec[i])
		m.sec[i] = append(m.sec[i], t.sec[i]...)
	}
	seen := map[uint32]bool{}
	for _, r := range m.rel {
		seen[r] = true
	}
	for _, r := range t.rel {
		typ, src, off := (r>>25)&0xF, r>>29, int(r&0x1FFFFFF)
		ss, ts := targetSection(src), targetSection(typ)
		byteOff := off << 2
		if typ == 1 {
			byteOff = off
		}
		p := shift[ss] + byteOff
		v, err := u32(m.sec[ss], p)
		if err != nil {
			return nil, err
		}
		le.PutUint32(m.sec[ss][p:], v+uint32(shift[ts]))
		noff := p >> 2
		if typ == 1 {
			noff = p
		} else if p%4 != 0 {
			return nil, errors.New("BCH : relocation mal alignée")
		}
		m.rel = append(m.rel, uint32(noff)|(r&0xFE000000))
	}
	c := m.sec[secContents]
	if len(c) < 0x30 || len(t.sec[secContents]) < 0x30 {
		return nil, errors.New("BCH : contenu trop court")
	}
	if le.Uint32(c[0x28:]) != 0 {
		return nil, errors.New("le modèle a déjà des textures")
	}
	tc := t.sec[secContents]
	le.PutUint32(c[0x24:], le.Uint32(tc[0x24:])+uint32(shift[secContents]))
	le.PutUint32(c[0x28:], le.Uint32(tc[0x28:]))
	le.PutUint32(c[0x2C:], le.Uint32(tc[0x2C:])+uint32(shift[secContents]))
	for _, o := range []uint32{0x24, 0x2C} {
		if e := o >> 2; !seen[e] {
			m.rel = append(m.rel, e)
		}
	}
	return m.build(), nil
}

// morton : position (y*8+x) du i-ème pixel d'une tuile 8×8.
var morton = func() (m [64]int) {
	for i := 0; i < 64; i++ {
		x, y := 0, 0
		for b := 0; b < 3; b++ {
			x |= ((i >> (2 * b)) & 1) << b
			y |= ((i >> (2*b + 1)) & 1) << b
		}
		m[i] = y*8 + x
	}
	return
}()

// shrinkTiled réduit d'un facteur f une texture en tuiles 8×8 (ordre de Morton) dont chaque pixel fait
// bpp octets, un octet par canal (RGBA8, RGB8, LA8, HiLo8, L8, A8) : moyenne de blocs f×f par canal,
// arrondie vers le bas.
func shrinkTiled(px []byte, w, h, f, bpp int) []byte {
	nw, nh := w/f, h/f
	img := make([]byte, w*h*bpp)
	o := 0
	for ty := 0; ty < h; ty += 8 {
		for tx := 0; tx < w; tx += 8 {
			for i := 0; i < 64; i++ {
				x, y := tx+morton[i]%8, ty+morton[i]/8
				copy(img[(y*w+x)*bpp:(y*w+x)*bpp+bpp], px[o:o+bpp])
				o += bpp
			}
		}
	}
	np := make([]byte, nw*nh*bpp)
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			for c := 0; c < bpp; c++ {
				s := 0
				for dy := 0; dy < f; dy++ {
					r := ((y*f+dy)*w+x*f)*bpp + c
					for dx := 0; dx < f; dx++ {
						s += int(img[r+dx*bpp])
					}
				}
				np[(y*nw+x)*bpp+c] = byte(s / (f * f))
			}
		}
	}
	out := make([]byte, nw*nh*bpp)
	o = 0
	for ty := 0; ty < nh; ty += 8 {
		for tx := 0; tx < nw; tx += 8 {
			for i := 0; i < 64; i++ {
				x, y := tx+morton[i]%8, ty+morton[i]/8
				copy(out[o:o+bpp], np[(y*nw+x)*bpp:(y*nw+x)*bpp+bpp])
				o += bpp
			}
		}
	}
	return out
}

// shrinkRGBA8 : shrinkTiled pour RGBA8 (gardée pour les essais).
func shrinkRGBA8(px []byte, w, h, f int) []byte { return shrinkTiled(px, w, h, f, 4) }

// byteFormats : formats à un octet par canal, réductibles par shrinkTiled (octets par pixel).
var byteFormats = map[byte]int{0: 4, 1: 3, 5: 2, 6: 2, 7: 1, 8: 1}

// shrinkFactor : facteur appliqué à une texture (RGBA8 : f ; autres formats à octets : body ; 1 si non
// réductible ou si elle ferait moins de 8×8).
func shrinkFactor(format byte, w, h, f, body int) int {
	k := body
	if format == 0 {
		k = f
	}
	if _, ok := byteFormats[format]; !ok || k <= 1 || w/k < 8 || h/k < 8 {
		return 1
	}
	return k
}

var texBits = map[byte]int{0: 32, 1: 24, 2: 16, 3: 16, 4: 16, 5: 16, 6: 16, 7: 8, 8: 8, 9: 8, 10: 4, 11: 4, 12: 4, 13: 8}

// ShrinkTextures réduit les textures d'un BCH de textures seul : RGBA8 d'un facteur f, RGB8, LA8, HiLo8,
// L8 et A8 d'un facteur body (au moins 8×8 après réduction) ; la section brute est reconstruite et les
// registres de taille et d'adresse réécrits. Les formats compressés ou 16 bits restent tels quels.
func ShrinkTextures(b []byte, f, body int) ([]byte, error) {
	h, err := parseBCH(b)
	if err != nil {
		return nil, err
	}
	c, cmd := h.sec[secContents], h.sec[secCommands]
	if len(c) < 0x30 {
		return nil, errors.New("BCH de textures : contenu trop court")
	}
	ptab, n := int(le.Uint32(c[0x24:])), int(le.Uint32(c[0x28:]))
	type unit struct{ off, words int }
	type texture struct {
		units      [3]unit
		fmt        byte
		w, h, addr int
	}
	var texs []texture
	words := func(u unit) ([]uint32, error) {
		if u.off < 0 || u.words < 0 || u.off+4*u.words > len(cmd) {
			return nil, errors.New("BCH de textures : commandes hors de la section")
		}
		w := make([]uint32, u.words)
		for i := range w {
			w[i] = le.Uint32(cmd[u.off+4*i:])
		}
		return w, nil
	}
	for i := 0; i < n; i++ {
		t, err := u32(c, ptab+4*i)
		if err != nil {
			return nil, err
		}
		if int(t)+25 > len(c) {
			return nil, errors.New("BCH de textures : texture hors du contenu")
		}
		var x texture
		for k := 0; k < 3; k++ {
			x.units[k] = unit{int(le.Uint32(c[int(t)+8*k:])), int(le.Uint32(c[int(t)+8*k+4:]))}
		}
		x.fmt = c[int(t)+24]
		cw, err := words(x.units[0])
		if err != nil {
			return nil, err
		}
		x.addr = -1
		for j := 1; j < len(cw); j += 2 {
			switch cw[j] & 0xFFFF {
			case 0x82:
				x.w, x.h = int(cw[j-1]>>16), int(cw[j-1]&0xFFFF)
			case 0x85:
				x.addr = int(cw[j-1])
			}
		}
		texs = append(texs, x)
	}
	sort.SliceStable(texs, func(i, j int) bool { return texs[i].addr < texs[j].addr })
	var raw []byte
	regs := [3][2]uint32{{0x82, 0x85}, {0x92, 0x95}, {0x9A, 0x9D}}
	for _, x := range texs {
		bits, ok := texBits[x.fmt]
		if !ok || x.addr < 0 {
			return nil, fmt.Errorf("BCH de textures : format %d inconnu", x.fmt)
		}
		size := x.w * x.h * bits / 8
		end := min(x.addr+size, len(h.sec[secRaw]))
		px := append([]byte{}, h.sec[secRaw][min(x.addr, end):end]...)
		nw, nh := x.w, x.h
		if k := shrinkFactor(x.fmt, x.w, x.h, f, body); k > 1 && len(px) == size {
			px = shrinkTiled(px, x.w, x.h, k, byteFormats[x.fmt])
			nw, nh = x.w/k, x.h/k
		}
		for len(raw)%0x80 != 0 {
			raw = append(raw, 0)
		}
		na := len(raw)
		raw = append(raw, px...)
		for k, u := range x.units {
			cw, err := words(u)
			if err != nil {
				return nil, err
			}
			for j := 1; j < len(cw); j += 2 {
				switch cw[j] & 0xFFFF {
				case regs[k][0]:
					cw[j-1] = uint32(nw)<<16 | uint32(nh)
				case regs[k][1]:
					cw[j-1] = uint32(na)
				}
			}
			for j, v := range cw {
				le.PutUint32(cmd[u.off+4*j:], v)
			}
		}
	}
	h.sec[secRaw] = raw
	return h.build(), nil
}

// MetaFloats renvoie les valeurs d'une métadonnée du modèle (« $BBoxMinMax », « $CmHeight »...).
func MetaFloats(b []byte, name string) ([]float32, error) {
	h, err := parseBCH(b)
	if err != nil {
		return nil, err
	}
	so := bytes.Index(h.sec[secStrings], append([]byte(name), 0))
	c := h.sec[secContents]
	for _, r := range h.rel {
		if r>>25 != 1 { // source contenu, cible chaînes : décalage en octets
			continue
		}
		p := int(r & 0x1FFFFFF)
		v, err := u32(c, p)
		if err != nil || int(v) != so {
			continue
		}
		if p+12 > len(c) {
			break
		}
		cnt, vp := int(le.Uint16(c[p+6:])), int(le.Uint32(c[p+8:]))
		if vp < 0 || vp+4*cnt > len(c) {
			return nil, errors.New("BCH : métadonnée hors du contenu")
		}
		out := make([]float32, cnt)
		for i := range out {
			out[i] = math.Float32frombits(le.Uint32(c[vp+4*i:]))
		}
		return out, nil
	}
	return nil, fmt.Errorf("métadonnée %s absente du modèle", name)
}

// Scale : échelle des modèles de combat (en centimètres) vers la carte, k = 0,258, bornée pour que le
// modèle mesure entre 8 et 50 unités (un héros en mesure 38) ; top = 5e valeur de $BBoxMinMax.
func Scale(model []byte) (k float64, top float32, err error) {
	bb, err := MetaFloats(model, "$BBoxMinMax")
	if err != nil {
		return 0, 0, err
	}
	if len(bb) < 5 || bb[4] <= 0 {
		return 0, 0, errors.New("$BBoxMinMax inattendu")
	}
	top = bb[4]
	k = 0.258
	k = math.Min(k, 50.0/float64(top))
	k = math.Max(k, 8.0/float64(top))
	return k, top, nil
}

// TexInfo : une texture d'un BCH de textures (diagnostic « coop suiveurs essai »).
type TexInfo struct {
	Format byte
	W, H   int
	Bytes  int // taille dans la section brute
	Factor int // réduction que ShrinkTextures lui applique (1 : gardée telle quelle)
}

// FormatName : nom du format de texture PICA200.
func FormatName(f byte) string {
	names := []string{"RGBA8", "RGB8", "RGBA5551", "RGB565", "RGBA4", "LA8", "HiLo8", "L8", "A8", "LA4", "L4", "A4", "ETC1", "ETC1A4"}
	if int(f) < len(names) {
		return names[f]
	}
	return fmt.Sprintf("format %d", f)
}

// SectionSizes : tailles des sections (contenu, chaînes, commandes, brut) et nombre de relocations.
func SectionSizes(b []byte) ([4]int, int, error) {
	h, err := parseBCH(b)
	if err != nil {
		return [4]int{}, 0, err
	}
	return [4]int{len(h.sec[0]), len(h.sec[1]), len(h.sec[2]), len(h.sec[3])}, len(h.rel), nil
}

// TextureList décrit les textures d'un BCH de textures seul, telles que ShrinkTextures les verrait avec
// les réductions f et body (lecture seule).
func TextureList(b []byte, f, body int) ([]TexInfo, error) {
	h, err := parseBCH(b)
	if err != nil {
		return nil, err
	}
	c, cmd := h.sec[secContents], h.sec[secCommands]
	if len(c) < 0x30 {
		return nil, errors.New("BCH de textures : contenu trop court")
	}
	ptab, n := int(le.Uint32(c[0x24:])), int(le.Uint32(c[0x28:]))
	var out []TexInfo
	for i := 0; i < n; i++ {
		t, err := u32(c, ptab+4*i)
		if err != nil {
			return nil, err
		}
		if int(t)+25 > len(c) {
			return nil, errors.New("BCH de textures : texture hors du contenu")
		}
		off, words := int(le.Uint32(c[int(t):])), int(le.Uint32(c[int(t)+4:]))
		if off < 0 || words < 0 || off+4*words > len(cmd) {
			return nil, errors.New("BCH de textures : commandes hors de la section")
		}
		x := TexInfo{Format: c[int(t)+24]}
		for j := 1; j < words; j += 2 {
			if le.Uint32(cmd[off+4*j:])&0xFFFF == 0x82 {
				v := le.Uint32(cmd[off+4*(j-1):])
				x.W, x.H = int(v>>16), int(v&0xFFFF)
			}
		}
		if bits, ok := texBits[x.Format]; ok {
			x.Bytes = x.W * x.H * bits / 8
		}
		x.Factor = shrinkFactor(x.Format, x.W, x.H, f, body)
		out = append(out, x)
	}
	return out, nil
}
