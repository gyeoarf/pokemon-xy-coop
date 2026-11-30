package gfx

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
)

// Police du jeu (BCFNT, « CFNT ») : feuilles de glyphes (TGLP), largeurs (CWDH), table des caractères
// (CMAP). Lue dans le jeu du joueur pour écrire les textes de l'écran d'équipe comme le jeu.

type glyphWidth struct{ Left, Glyph, Char int }

type Font struct {
	LineFeed, Height, Ascent int
	CellW, CellH, Baseline   int
	cols, rows               int
	sheets                   []*image.NRGBA
	widths                   map[int]glyphWidth
	def                      glyphWidth
	cmap                     map[rune]int
	alt                      int
}

// formats des feuilles de glyphes (numérotation du GPU) -> numérotation BCLIM de ce package.
var gpuToLIM = map[int]int{0: RGBA8, 1: RGB8, 2: RGBA5551, 3: RGB565, 4: RGBA4, 5: LA8, 6: HILO8, 7: L8, 8: A8,
	9: LA4, 10: L4, 11: A4, 12: ETC1, 13: ETC1A4}

// ParseFont lit une police BCFNT (non compressée). flip : feuilles retournées verticalement.
func ParseFont(d []byte, flip bool) (*Font, error) {
	if len(d) < 0x14 || string(d[:4]) != "CFNT" {
		return nil, errors.New("pas une police CFNT")
	}
	if le.Uint16(d[4:]) != 0xFEFF {
		return nil, errors.New("police en gros-boutiste")
	}
	fi := int(le.Uint16(d[6:]))
	if fi+0x20 > len(d) || string(d[fi:fi+4]) != "FINF" {
		return nil, errors.New("section FINF absente")
	}
	f := &Font{widths: map[int]glyphWidth{}, cmap: map[rune]int{}}
	f.LineFeed = int(d[fi+9])
	f.alt = int(le.Uint16(d[fi+10:]))
	f.def = glyphWidth{int(int8(d[fi+12])), int(d[fi+13]), int(d[fi+14])}
	ptrGlyph, ptrWidth, ptrMap := int(le.Uint32(d[fi+16:])), int(le.Uint32(d[fi+20:])), int(le.Uint32(d[fi+24:]))
	if fi+0x20 <= len(d) {
		f.Height, f.Ascent = int(d[fi+28]), int(d[fi+30])
	}
	// TGLP
	t := ptrGlyph
	if t < 8 || t+0x18 > len(d) || string(d[t-8:t-4]) != "TGLP" {
		return nil, errors.New("section TGLP absente")
	}
	f.CellW, f.CellH, f.Baseline = int(d[t]), int(d[t+1]), int(int8(d[t+2]))
	sheetSize := int(le.Uint32(d[t+4:]))
	nSheets, format := int(le.Uint16(d[t+8:])), int(le.Uint16(d[t+10:]))
	f.cols, f.rows = int(le.Uint16(d[t+12:])), int(le.Uint16(d[t+14:]))
	sw, sh := int(le.Uint16(d[t+16:])), int(le.Uint16(d[t+18:]))
	data := int(le.Uint32(d[t+20:]))
	lf, ok := gpuToLIM[format]
	if !ok {
		return nil, fmt.Errorf("format de feuille inconnu : %d", format)
	}
	if nSheets <= 0 || nSheets > 4096 || f.cols <= 0 || f.rows <= 0 || data+nSheets*sheetSize > len(d) {
		return nil, errors.New("feuilles de glyphes hors du fichier")
	}
	for i := 0; i < nSheets; i++ {
		img, err := DecodeRaw(d[data+i*sheetSize:data+(i+1)*sheetSize], sw, sh, sw, sh, lf, flip)
		if err != nil {
			return nil, err
		}
		f.sheets = append(f.sheets, img)
	}
	// CWDH (chaîne)
	for p, n := ptrWidth, 0; p != 0 && n < 64; n++ {
		if p < 8 || p+8 > len(d) || string(d[p-8:p-4]) != "CWDH" {
			break
		}
		start, end := int(le.Uint16(d[p:])), int(le.Uint16(d[p+2:]))
		for i := start; i <= end; i++ {
			e := p + 8 + 3*(i-start)
			if e+3 > len(d) {
				break
			}
			f.widths[i] = glyphWidth{int(int8(d[e])), int(d[e+1]), int(d[e+2])}
		}
		p = int(le.Uint32(d[p+4:]))
	}
	// CMAP (chaîne)
	for p, n := ptrMap, 0; p != 0 && n < 256; n++ {
		if p < 8 || p+12 > len(d) || string(d[p-8:p-4]) != "CMAP" {
			break
		}
		begin, end, method := int(le.Uint16(d[p:])), int(le.Uint16(d[p+2:])), le.Uint16(d[p+4:])
		next := int(le.Uint32(d[p+8:]))
		q := p + 12
		switch method {
		case 0: // direct
			if q+2 <= len(d) {
				off := int(le.Uint16(d[q:]))
				for c := begin; c <= end; c++ {
					f.cmap[rune(c)] = c - begin + off
				}
			}
		case 1: // table
			for c := begin; c <= end && q+2*(c-begin)+2 <= len(d); c++ {
				if v := le.Uint16(d[q+2*(c-begin):]); v != 0xFFFF {
					f.cmap[rune(c)] = int(v)
				}
			}
		case 2: // recherche
			if q+2 <= len(d) {
				cnt := int(le.Uint16(d[q:]))
				for i := 0; i < cnt && q+2+4*i+4 <= len(d); i++ {
					f.cmap[rune(le.Uint16(d[q+2+4*i:]))] = int(le.Uint16(d[q+4+4*i:]))
				}
			}
		}
		p = next
	}
	if f.Height == 0 {
		f.Height = f.CellH
	}
	return f, nil
}

func (f *Font) glyph(r rune) (int, glyphWidth) {
	i, ok := f.cmap[r]
	if !ok {
		i = f.alt
	}
	w, ok := f.widths[i]
	if !ok {
		w = f.def
	}
	return i, w
}

// pixelAt : luminance et couverture (0..255) du pixel (x, y) de la cellule du glyphe i. Les polices à
// contour (LA4) gardent leur luminance : 0 = contour noir, 255 = intérieur blanc.
func (f *Font) pixelAt(i, x, y int) (lum, alpha int) {
	per := f.cols * f.rows
	sheet := i / per
	if sheet < 0 || sheet >= len(f.sheets) {
		return 0, 0
	}
	c := i % per
	px, py := (c%f.cols)*(f.CellW+1)+1+x, (c/f.cols)*(f.CellH+1)+1+y
	s := f.sheets[sheet]
	if px >= s.Rect.Dx() || py >= s.Rect.Dy() {
		return 0, 0
	}
	o := py*s.Stride + 4*px
	return int(s.Pix[o]), int(s.Pix[o+3])
}

// Has : tous les caractères du texte sont dans la police.
func (f *Font) Has(text string) bool {
	for _, r := range text {
		if _, ok := f.cmap[r]; !ok {
			return false
		}
	}
	return true
}

// GlyphInfo : pour le diagnostic, numéro de glyphe et largeurs d'un caractère, et s'il est dans la table.
func (f *Font) GlyphInfo(r rune) (index, left, glyph, char int, mapped bool) {
	_, mapped = f.cmap[r]
	i, g := f.glyph(r)
	return i, g.Left, g.Glyph, g.Char, mapped
}

// Empty : l'image n'a aucun pixel visible.
func Empty(img *image.NRGBA) bool {
	if img == nil {
		return true
	}
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return false
		}
	}
	return true
}

// Runes : caractères de la police, triés.
func (f *Font) Runes() []rune {
	out := make([]rune, 0, len(f.cmap))
	for r := range f.cmap {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Width : largeur du texte à la taille d'origine.
func (f *Font) Width(text string) int {
	w := 0
	for _, r := range text {
		_, g := f.glyph(r)
		w += g.Char
	}
	return w
}

// Render écrit le texte (blanc, ou blanc cerné de noir pour une police à contour) à la hauteur voulue en
// pixels pour une cellule (0 = taille d'origine), avec en plus un contour noir d'épaisseur outline.
func (f *Font) Render(text string, height int, outline int) *image.NRGBA {
	h0 := f.CellH
	w0 := f.Width(text)
	if w0 <= 0 {
		w0 = 1
	}
	alpha := make([]int, w0*h0)
	lum := make([]int, w0*h0)
	pen := 0
	for _, r := range text {
		i, g := f.glyph(r)
		for y := 0; y < h0; y++ {
			for x := 0; x < g.Glyph && x < f.CellW; x++ {
				X := pen + g.Left + x
				if X < 0 || X >= w0 {
					continue
				}
				if l, a := f.pixelAt(i, x, y); a > alpha[y*w0+X] {
					alpha[y*w0+X], lum[y*w0+X] = a, l
				}
			}
		}
		pen += g.Char
	}
	scale := 1.0
	if height > 0 {
		scale = float64(height) / float64(h0)
	}
	w1, h1 := int(math.Ceil(float64(w0)*scale)), int(math.Ceil(float64(h0)*scale))
	if w1 < 1 {
		w1 = 1
	}
	if h1 < 1 {
		h1 = 1
	}
	// mise à l'échelle : moyenne des pixels sources couverts (luminance pondérée par la couverture)
	a := make([]int, w1*h1)
	l := make([]int, w1*h1)
	for y := 0; y < h1; y++ {
		for x := 0; x < w1; x++ {
			sx0, sx1 := int(float64(x)/scale), int(math.Ceil(float64(x+1)/scale))
			sy0, sy1 := int(float64(y)/scale), int(math.Ceil(float64(y+1)/scale))
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			if sy1 <= sy0 {
				sy1 = sy0 + 1
			}
			sa, sl, n := 0, 0, 0
			for sy := sy0; sy < sy1 && sy < h0; sy++ {
				for sx := sx0; sx < sx1 && sx < w0; sx++ {
					v := alpha[sy*w0+sx]
					sa += v
					sl += lum[sy*w0+sx] * v
					n++
				}
			}
			if n > 0 {
				a[y*w1+x] = sa / n
			}
			if sa > 0 {
				l[y*w1+x] = sl / sa
			}
		}
	}
	o := outline
	out := image.NewNRGBA(image.Rect(0, 0, w1+2*o, h1+2*o))
	if o > 0 { // contour : dilatation du masque, en noir
		for y := 0; y < h1+2*o; y++ {
			for x := 0; x < w1+2*o; x++ {
				best := 0
				for dy := -o; dy <= o; dy++ {
					for dx := -o; dx <= o; dx++ {
						sx, sy := x-o+dx, y-o+dy
						if sx >= 0 && sy >= 0 && sx < w1 && sy < h1 && a[sy*w1+sx] > best {
							best = a[sy*w1+sx]
						}
					}
				}
				out.SetNRGBA(x, y, color.NRGBA{0, 0, 0, uint8(best)})
			}
		}
	}
	for y := 0; y < h1; y++ {
		for x := 0; x < w1; x++ {
			v := a[y*w1+x]
			if v == 0 {
				continue
			}
			bg := out.NRGBAAt(x+o, y+o)
			c := (l[y*w1+x]*v + int(bg.R)*(255-v)) / 255
			al := v + int(bg.A)*(255-v)/255
			out.SetNRGBA(x+o, y+o, color.NRGBA{uint8(c), uint8(c), uint8(c), uint8(al)})
		}
	}
	return out
}
