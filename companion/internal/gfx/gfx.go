// Package gfx : lecture des images du jeu du joueur (décompression LZ, archives darc, textures
// BCLIM/BFLIM au format du GPU de la 3DS). Tout se fait sur la machine du joueur, depuis SON dump :
// aucune image du jeu n'est distribuée ni écrite dans le dépôt.
package gfx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"
	"unicode/utf16"
)

var le = binary.LittleEndian

// Decompress défait la compression LZ10 (0x10) ou LZ11 (0x11) des fichiers Nintendo.
func Decompress(d []byte) ([]byte, error) { return decompress(d, -1) }

// DecompressPrefix ne décompresse que les n premiers octets (moins si le fichier est plus court) ; d peut
// n'être que le début du fichier compressé (n×9/8 + 8 octets suffisent).
func DecompressPrefix(d []byte, n int) ([]byte, error) { return decompress(d, n) }

func decompress(d []byte, limit int) ([]byte, error) {
	if len(d) < 4 || (d[0] != 0x10 && d[0] != 0x11) {
		return nil, errors.New("pas un fichier LZ10/LZ11")
	}
	typ := d[0]
	size := int(le.Uint32(d) >> 8)
	p := 4
	if size == 0 {
		if len(d) < 8 {
			return nil, errors.New("LZ : en-tête tronqué")
		}
		size, p = int(le.Uint32(d[4:])), 8
	}
	if size > 64<<20 {
		return nil, errors.New("LZ : taille invraisemblable")
	}
	if limit >= 0 && limit < size {
		size = limit
	}
	out := make([]byte, 0, size)
	for len(out) < size {
		if p >= len(d) {
			return nil, errors.New("LZ : données tronquées")
		}
		flags := d[p]
		p++
		for bit := 7; bit >= 0 && len(out) < size; bit-- {
			if flags&(1<<bit) == 0 {
				if p >= len(d) {
					return nil, errors.New("LZ : données tronquées")
				}
				out = append(out, d[p])
				p++
				continue
			}
			var n, disp int
			if typ == 0x10 {
				if p+2 > len(d) {
					return nil, errors.New("LZ : données tronquées")
				}
				n = int(d[p]>>4) + 3
				disp = (int(d[p]&0xF)<<8 | int(d[p+1])) + 1
				p += 2
			} else {
				if p >= len(d) {
					return nil, errors.New("LZ : données tronquées")
				}
				b1 := int(d[p])
				switch b1 >> 4 {
				case 0:
					if p+3 > len(d) {
						return nil, errors.New("LZ : données tronquées")
					}
					n = ((b1&0xF)<<4 | int(d[p+1])>>4) + 0x11
					disp = (int(d[p+1]&0xF)<<8 | int(d[p+2])) + 1
					p += 3
				case 1:
					if p+4 > len(d) {
						return nil, errors.New("LZ : données tronquées")
					}
					n = ((b1&0xF)<<12 | int(d[p+1])<<4 | int(d[p+2])>>4) + 0x111
					disp = (int(d[p+2]&0xF)<<8 | int(d[p+3])) + 1
					p += 4
				default:
					if p+2 > len(d) {
						return nil, errors.New("LZ : données tronquées")
					}
					n = b1>>4 + 1
					disp = ((b1&0xF)<<8 | int(d[p+1])) + 1
					p += 2
				}
			}
			if disp > len(out) {
				return nil, errors.New("LZ : renvoi hors des données")
			}
			for i := 0; i < n && len(out) < size; i++ {
				out = append(out, out[len(out)-disp])
			}
		}
	}
	return out, nil
}

// MaybeDecompress renvoie d décompressé s'il ressemble à un fichier LZ valide, sinon d tel quel.
func MaybeDecompress(d []byte) []byte {
	if len(d) >= 4 && (d[0] == 0x10 || d[0] == 0x11) {
		if out, err := Decompress(d); err == nil {
			return out
		}
	}
	return d
}

// Darc ouvre une archive « darc » (interfaces des jeux 3DS) et renvoie ses fichiers par chemin.
func Darc(d []byte) (map[string][]byte, error) {
	if len(d) < 0x1C || string(d[:4]) != "darc" {
		return nil, errors.New("archive darc attendue")
	}
	tab := int(le.Uint32(d[0x10:]))
	if tab+12 > len(d) {
		return nil, errors.New("darc : table hors du fichier")
	}
	count := int(le.Uint32(d[tab+8:]))
	names := tab + 12*count
	if count <= 0 || names > len(d) {
		return nil, errors.New("darc : table corrompue")
	}
	name := func(off int) string {
		var u []uint16
		for p := names + off; p+1 < len(d); p += 2 {
			c := le.Uint16(d[p:])
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		return string(utf16.Decode(u))
	}
	out := map[string][]byte{}
	type dir struct {
		path string
		end  int
	}
	stack := []dir{{"", count}}
	for i := 1; i < count; i++ {
		for len(stack) > 1 && i >= stack[len(stack)-1].end {
			stack = stack[:len(stack)-1]
		}
		e := tab + 12*i
		no, a, b := le.Uint32(d[e:]), int(le.Uint32(d[e+4:])), int(le.Uint32(d[e+8:]))
		n := name(int(no & 0xFFFFFF))
		path := strings.TrimPrefix(stack[len(stack)-1].path+"/"+n, "/")
		if no&0x01000000 != 0 {
			stack = append(stack, dir{path, b})
			continue
		}
		if a < 0 || b < 0 || a+b > len(d) {
			return nil, fmt.Errorf("darc : %s hors du fichier", path)
		}
		out[path] = d[a : a+b]
	}
	return out, nil
}

// Formats de pixels des textures 3DS (numérotation des fichiers BCLIM/BFLIM).
const (
	L8 = iota
	A8
	LA4
	LA8
	HILO8
	RGB565
	RGB8
	RGBA5551
	RGBA4
	RGBA8
	ETC1
	ETC1A4
	L4
	A4
)

var FormatNames = []string{"L8", "A8", "LA4", "LA8", "HILO8", "RGB565", "RGB8", "RGBA5551", "RGBA4", "RGBA8", "ETC1", "ETC1A4", "L4", "A4"}

// Bits par pixel de chaque format.
var bpp = []int{8, 8, 8, 16, 16, 16, 24, 16, 16, 32, 4, 8, 4, 4}

// Texture : description d'une image BCLIM/BFLIM.
type Texture struct {
	Width, Height int
	Format        int
	Data          []byte
}

// ParseLIM lit l'en-tête de fin d'un fichier BCLIM (« CLIM ») ou BFLIM 3DS (« FLIM »).
func ParseLIM(d []byte) (Texture, error) {
	if len(d) < 0x28 {
		return Texture{}, errors.New("image trop courte")
	}
	h := len(d) - 0x28
	magic := string(d[h : h+4])
	if magic != "CLIM" && magic != "FLIM" {
		return Texture{}, errors.New("pas une image BCLIM/BFLIM")
	}
	if le.Uint16(d[h+4:]) != 0xFEFF {
		return Texture{}, errors.New("image en gros-boutiste : pas une image 3DS")
	}
	im := h + int(le.Uint16(d[h+6:]))
	if im+0x10 > len(d) || string(d[im:im+4]) != "imag" {
		return Texture{}, errors.New("section imag absente")
	}
	t := Texture{Width: int(le.Uint16(d[im+8:])), Height: int(le.Uint16(d[im+10:])), Data: d[:h]}
	if magic == "CLIM" {
		t.Format = int(le.Uint32(d[im+12:]))
	} else {
		t.Format = int(d[im+14]) // BFLIM : alignement u16 puis format u8
	}
	if t.Format < 0 || t.Format >= len(bpp) {
		return Texture{}, fmt.Errorf("format de pixels inconnu : %d", t.Format)
	}
	return t, nil
}

func pow2(n int) int {
	p := 8
	for p < n {
		p <<= 1
	}
	return p
}

// Decode décode la texture (tuiles 8x8 en ordre de Morton, comme le GPU de la 3DS) en image RGBA.
// Les dimensions stockées sont arrondies à la puissance de 2 ; l'image rendue est recadrée à
// Width x Height. flip retourne l'image verticalement (origine du GPU en bas à gauche).
func (t Texture) Decode(flip bool) (*image.NRGBA, error) {
	if t.Paletted() {
		return t.decodePalette(flip)
	}
	return DecodeRaw(t.Data, t.Width, t.Height, pow2(t.Width), pow2(t.Height), t.Format, flip)
}

// DecodeRaw décode des pixels 3DS de taille stockée sw x sh, recadrés à w x h.
func DecodeRaw(data []byte, w, h, sw, sh, format int, flip bool) (*image.NRGBA, error) {
	if format < 0 || format >= len(bpp) {
		return nil, fmt.Errorf("format de pixels inconnu : %d", format)
	}
	if sw%8 != 0 || sh%8 != 0 {
		return nil, errors.New("dimensions stockées non multiples de 8")
	}
	need := sw * sh * bpp[format] / 8
	if len(data) < need {
		return nil, fmt.Errorf("données trop courtes : %d octets pour %d attendus", len(data), need)
	}
	full := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	if format == ETC1 || format == ETC1A4 {
		decodeETC(data, full, format == ETC1A4)
	} else {
		i := 0
		for ty := 0; ty < sh; ty += 8 {
			for tx := 0; tx < sw; tx += 8 {
				for k := 0; k < 64; k, i = k+1, i+1 {
					x, y := tx+mortonX(k), ty+mortonY(k)
					full.SetNRGBA(x, y, pixel(data, i, format))
				}
			}
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h && y < sh; y++ {
		sy := y
		if flip {
			sy = sh - 1 - y
		}
		copy(out.Pix[y*out.Stride:y*out.Stride+4*min(w, sw)], full.Pix[sy*full.Stride:sy*full.Stride+4*min(w, sw)])
	}
	return out, nil
}

func mortonX(k int) int { return k&1 | (k>>1)&2 | (k>>2)&4 }
func mortonY(k int) int { return (k>>1)&1 | (k>>2)&2 | (k>>3)&4 }

func x4(v uint16) uint8 { return uint8(v&0xF) * 17 }
func x5(v uint16) uint8 { v &= 0x1F; return uint8(v<<3 | v>>2) }
func x6(v uint16) uint8 { v &= 0x3F; return uint8(v<<2 | v>>4) }

func pixel(d []byte, i, f int) color.NRGBA {
	switch f {
	case RGBA8:
		p := d[4*i:]
		return color.NRGBA{p[3], p[2], p[1], p[0]}
	case RGB8:
		p := d[3*i:]
		return color.NRGBA{p[2], p[1], p[0], 255}
	case RGBA5551:
		v := le.Uint16(d[2*i:])
		return color.NRGBA{x5(v >> 11), x5(v >> 6), x5(v >> 1), uint8(v&1) * 255}
	case RGB565:
		v := le.Uint16(d[2*i:])
		return color.NRGBA{x5(v >> 11), x6(v >> 5), x5(v), 255}
	case RGBA4:
		v := le.Uint16(d[2*i:])
		return color.NRGBA{x4(v >> 12), x4(v >> 8), x4(v >> 4), x4(v)}
	case LA8:
		return color.NRGBA{d[2*i+1], d[2*i+1], d[2*i+1], d[2*i]}
	case HILO8:
		return color.NRGBA{d[2*i+1], d[2*i], 0, 255}
	case L8:
		return color.NRGBA{d[i], d[i], d[i], 255}
	case A8:
		return color.NRGBA{255, 255, 255, d[i]}
	case LA4:
		l := x4(uint16(d[i] >> 4))
		return color.NRGBA{l, l, l, x4(uint16(d[i]))}
	case L4, A4:
		v := uint16(d[i/2])
		if i&1 == 1 {
			v >>= 4
		}
		if f == L4 {
			return color.NRGBA{x4(v), x4(v), x4(v), 255}
		}
		return color.NRGBA{255, 255, 255, x4(v)}
	}
	return color.NRGBA{}
}

var etcTable = [8][2]int{{2, 8}, {5, 17}, {9, 29}, {13, 42}, {18, 60}, {24, 80}, {33, 106}, {47, 183}}

func clamp(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// decodeETC : tuiles 8x8 de quatre blocs 4x4 (ordre Z), chaque bloc ETC1 étant un mot de 64 bits
// rangé en petit-boutiste (ETC1A4 : 8 octets d'alpha 4 bits avant chaque bloc).
func decodeETC(d []byte, img *image.NRGBA, alpha bool) {
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	p := 0
	for ty := 0; ty < sh; ty += 8 {
		for tx := 0; tx < sw; tx += 8 {
			for b := 0; b < 4; b++ {
				bx, by := tx+4*(b&1), ty+4*(b>>1)
				am := ^uint64(0)
				if alpha {
					am = le.Uint64(d[p:])
					p += 8
				}
				blk := etcBlock(le.Uint64(d[p:]))
				p += 8
				for x := 0; x < 4; x++ {
					for y := 0; y < 4; y++ {
						c := blk[x][y]
						c.A = x4(uint16(am >> (4 * uint(x*4+y))))
						img.SetNRGBA(bx+x, by+y, c)
					}
				}
			}
		}
	}
}

// etcBlock décode un bloc ETC1 (mot de 64 bits de la norme) en couleurs [x][y].
func etcBlock(w uint64) (out [4][4]color.NRGBA) {
	diff, flip := w>>33&1 == 1, w>>32&1 == 1
	var base [2][3]int
	for c := 0; c < 3; c++ {
		sh := uint(59 - 8*c) // R 63..59, G 55..51, B 47..43
		if diff {
			v := int(w >> sh & 0x1F)
			dv := int(w >> (sh - 3) & 7)
			if dv >= 4 {
				dv -= 8
			}
			v2 := v + dv
			base[0][c] = v<<3 | v>>2
			base[1][c] = (v2&0x1F)<<3 | (v2&0x1F)>>2
		} else {
			v1, v2 := int(w>>(sh+1)&0xF), int(w>>(sh-3)&0xF)
			base[0][c], base[1][c] = v1*17, v2*17
		}
	}
	cw := [2]int{int(w >> 37 & 7), int(w >> 34 & 7)}
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			sb := 0
			if (!flip && x >= 2) || (flip && y >= 2) {
				sb = 1
			}
			k := uint(x*4 + y)
			idx := int(w>>(k+16)&1)<<1 | int(w>>k&1)
			m := etcTable[cw[sb]][idx&1]
			if idx&2 != 0 {
				m = -m
			}
			out[x][y] = color.NRGBA{clamp(base[sb][0] + m), clamp(base[sb][1] + m), clamp(base[sb][2] + m), 255}
		}
	}
	return
}

// File : un fichier nommé d'un paquet d'interface.
type File struct {
	Name string
	Data []byte
}

// TM découpe un conteneur « TM » (relevé sur le Mac dans a/0/6/6 le 30/11) : 'T','M', u16 nombre
// d'éléments, puis une table d'offsets u32 (depuis le début). Chaque élément va de son offset au
// suivant (ou à la fin du fichier) ; une table de nombre+1 offsets donne aussi la fin du dernier.
func TM(d []byte) ([][]byte, error) {
	if len(d) < 8 || d[0] != 'T' || d[1] != 'M' {
		return nil, errors.New("pas un conteneur TM")
	}
	n := int(binary.LittleEndian.Uint16(d[2:]))
	if n == 0 || 4+4*n > len(d) {
		return nil, errors.New("conteneur TM illisible")
	}
	offs := make([]int, n+1)
	for i := 0; i < n; i++ {
		offs[i] = int(binary.LittleEndian.Uint32(d[4+4*i:]))
	}
	offs[n] = len(d)
	if 4+4*(n+1) <= len(d) {
		if end := int(binary.LittleEndian.Uint32(d[4+4*n:])); end > offs[n-1] && end <= len(d) {
			offs[n] = end
		}
	}
	out := make([][]byte, 0, n)
	for i := 0; i < n; i++ {
		if offs[i] < 4+4*n || offs[i] > offs[i+1] || offs[i+1] > len(d) {
			return nil, fmt.Errorf("élément %d du conteneur TM hors limites", i)
		}
		out = append(out, d[offs[i]:offs[i+1]])
	}
	return out, nil
}

// Pack ouvre un « paquet à noms » des interfaces de X/Y (ce n'est pas un darc) : u32 nombre de
// fichiers, puis un nom de 0x40 octets par fichier, puis les fichiers à la suite, dans l'ordre des
// noms. Seules les images sont rendues : la n-ième image du paquet (repérée par son pied « CLIM »,
// qui donne la taille du fichier) porte le n-ième nom en .bclim.
func Pack(d []byte) ([]File, error) {
	if len(d) < 4 {
		return nil, errors.New("paquet trop court")
	}
	n := int(le.Uint32(d))
	if n <= 0 || n > 1024 || 4+0x40*n > len(d) {
		return nil, errors.New("pas un paquet à noms")
	}
	var names []string
	for i := 0; i < n; i++ {
		raw := d[4+0x40*i : 4+0x40*(i+1)]
		end := 0
		for end < len(raw) && raw[end] != 0 {
			if raw[end] < 0x20 || raw[end] > 0x7E {
				return nil, errors.New("pas un paquet à noms")
			}
			end++
		}
		name := string(raw[:end])
		if !strings.Contains(name, ".") {
			return nil, errors.New("pas un paquet à noms")
		}
		if strings.HasSuffix(name, ".bclim") {
			names = append(names, name)
		}
	}
	var out []File
	for p := 4 + 0x40*n; p+0x28 <= len(d) && len(out) < len(names); p++ {
		if string(d[p:p+4]) != "CLIM" || le.Uint16(d[p+4:]) != 0xFEFF || string(d[p+0x14:p+0x18]) != "imag" {
			continue
		}
		size := int(le.Uint32(d[p+0x0C:]))
		end := p + 0x28
		if size < 0x28 || end-size < 0 {
			continue
		}
		out = append(out, File{names[len(out)], d[end-size : end]})
		p = end - 1
	}
	if len(out) != len(names) {
		return nil, fmt.Errorf("paquet à noms : %d image(s) pour %d nom(s)", len(out), len(names))
	}
	return out, nil
}

// Paletted reconnaît les icônes à palette de X/Y (icônes des Pokémon et des objets), rangées dans
// un BCLIM annoncé RGBA5551 : u16 = 2, u16 nombre de couleurs, palette RGBA5551, puis un indice par
// pixel (4 bits, demi-octet fort d'abord ; 8 bits au-delà de 16 couleurs).
func (t Texture) Paletted() bool {
	if t.Format != RGBA5551 || len(t.Data) < 4 || le.Uint16(t.Data) != 2 {
		return false
	}
	n := int(le.Uint16(t.Data[2:]))
	if n < 1 || n > 256 {
		return false
	}
	px := pow2(t.Width) * pow2(t.Height)
	if n <= 16 {
		px /= 2
	}
	return 4+2*n+px <= len(t.Data) && len(t.Data) < pow2(t.Width)*pow2(t.Height)*2+0x100
}

func (t Texture) decodePalette(flip bool) (*image.NRGBA, error) {
	n := int(le.Uint16(t.Data[2:]))
	pal := make([]color.NRGBA, n)
	for i := range pal {
		pal[i] = pixel(t.Data[4:], i, RGBA5551)
	}
	idx := t.Data[4+2*n:]
	sw, sh := pow2(t.Width), pow2(t.Height)
	out := image.NewNRGBA(image.Rect(0, 0, t.Width, t.Height))
	i := 0
	for ty := 0; ty < sh; ty += 8 {
		for tx := 0; tx < sw; tx += 8 {
			for k := 0; k < 64; k, i = k+1, i+1 {
				var c int
				if n > 16 {
					c = int(idx[i])
				} else if i&1 == 0 {
					c = int(idx[i/2] >> 4)
				} else {
					c = int(idx[i/2] & 15)
				}
				x, y := tx+mortonX(k), ty+mortonY(k)
				if flip {
					y = sh - 1 - y
				}
				if c < n && x < t.Width && y >= 0 && y < t.Height {
					out.SetNRGBA(x, y, pal[c])
				}
			}
		}
	}
	return out, nil
}
