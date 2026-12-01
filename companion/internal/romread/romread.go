// Package romread : lecture locale du dump 3DS du joueur (déchiffré) pour en tirer des tables
// propres à SON jeu, par exemple le nom des lieux dans sa langue. Rien n'est distribué :
// le résultat reste sur la machine du joueur.
package romread

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
)

var le = binary.LittleEndian

type Rom struct {
	f                 *os.File
	ncch              int64
	l3                int64
	dirMeta, fileMeta []byte
	fileData          int64
}

func (r *Rom) at(off int64, n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := r.f.ReadAt(b, off)
	return b, err
}

// Open ouvre un fichier .3ds/.cci (NCSD) ou .cxi (NCCH) déchiffré.
func Open(path string) (*Rom, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	r := &Rom{f: f}
	h, err := r.at(0x100, 0x100)
	if err != nil {
		return nil, err
	}
	var ncch int64
	switch string(h[:4]) {
	case "NCSD":
		ncch = int64(le.Uint32(h[0x20:])) * 0x200
	case "NCCH":
	default:
		return nil, errors.New("ce fichier n'est pas un dump 3DS (.3ds, .cci ou .cxi)")
	}
	nh, err := r.at(ncch+0x100, 0x100)
	if err != nil || string(nh[:4]) != "NCCH" {
		return nil, errors.New("partition du jeu introuvable")
	}
	r.ncch = ncch
	romfs := ncch + int64(le.Uint32(nh[0xB0:]))*0x200
	iv, err := r.at(romfs, 0x60)
	if err != nil || string(iv[:4]) != "IVFC" {
		return nil, errors.New("données du jeu illisibles : le dump est-il bien déchiffré ?")
	}
	r.l3 = romfs + int64((0x60+le.Uint32(iv[8:])+0xFFF)&^0xFFF)
	l3, err := r.at(r.l3, 40)
	if err != nil {
		return nil, err
	}
	if r.dirMeta, err = r.at(r.l3+int64(le.Uint32(l3[12:])), int(le.Uint32(l3[16:]))); err != nil {
		return nil, err
	}
	if r.fileMeta, err = r.at(r.l3+int64(le.Uint32(l3[28:])), int(le.Uint32(l3[32:]))); err != nil {
		return nil, err
	}
	r.fileData = r.l3 + int64(le.Uint32(l3[36:]))
	return r, nil
}

func (r *Rom) Close() { r.f.Close() }

func name16(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = le.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

// ReadFile lit un fichier du RomFS, par exemple « a/0/7/5 ».
func (r *Rom) ReadFile(path string) ([]byte, error) {
	off, size, err := r.locate(path)
	if err != nil {
		return nil, err
	}
	return r.at(off, int(size))
}

// locate : position et taille d'un fichier du jeu dans le dump.
func (r *Rom) locate(path string) (int64, int64, error) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	dir := uint32(0)
	for i, p := range parts {
		if int(dir)+24 > len(r.dirMeta) {
			return 0, 0, errors.New("table des dossiers corrompue")
		}
		child, file := le.Uint32(r.dirMeta[dir+8:]), le.Uint32(r.dirMeta[dir+12:])
		if i == len(parts)-1 {
			for fo := file; fo != 0xFFFFFFFF && int(fo)+32 <= len(r.fileMeta); fo = le.Uint32(r.fileMeta[fo+4:]) {
				nl := le.Uint32(r.fileMeta[fo+28:])
				if name16(r.fileMeta[fo+32:fo+32+nl]) == p {
					off, size := le.Uint64(r.fileMeta[fo+8:]), le.Uint64(r.fileMeta[fo+16:])
					return r.fileData + int64(off), int64(size), nil
				}
			}
			return 0, 0, fmt.Errorf("fichier %s introuvable dans le jeu", path)
		}
		found := false
		for c := child; c != 0xFFFFFFFF && int(c)+24 <= len(r.dirMeta); c = le.Uint32(r.dirMeta[c+4:]) {
			nl := le.Uint32(r.dirMeta[c+20:])
			if name16(r.dirMeta[c+24:c+24+nl]) == p {
				dir, found = c, true
				break
			}
		}
		if !found {
			return 0, 0, fmt.Errorf("dossier %s introuvable dans le jeu", p)
		}
	}
	return 0, 0, errors.New("chemin vide")
}

// Garc découpe une archive GARC et renvoie le premier sous-fichier de chaque entrée.
func Garc(d []byte) ([][]byte, error) {
	if len(d) < 0x1C || string(d[:4]) != "CRAG" {
		return nil, errors.New("archive GARC attendue")
	}
	hl, dataOff := le.Uint32(d[4:]), le.Uint32(d[0x10:])
	o := hl
	if string(d[o:o+4]) != "OTAF" {
		return nil, errors.New("GARC : table OTAF absente")
	}
	n := int(le.Uint16(d[o+8:]))
	b := o + le.Uint32(d[o+4:])
	out := make([][]byte, n)
	for i := 0; i < n; i++ {
		p := b + 12 + le.Uint32(d[o+12+uint32(4*i):])
		bits := le.Uint32(d[p:])
		if bits == 0 {
			continue
		}
		st, ln := le.Uint32(d[p+4:]), le.Uint32(d[p+12:])
		out[i] = d[dataOff+st : dataOff+st+ln]
	}
	return out, nil
}

// Text déchiffre un fichier de texte X/Y (clé de ligne 0x7C89, pas 0x2983).
func Text(d []byte) []string {
	if len(d) < 0x10 {
		return nil
	}
	lines := int(le.Uint16(d[2:]))
	base := le.Uint32(d[12:])
	key := uint16(0x7C89)
	out := make([]string, 0, lines)
	for i := 0; i < lines; i++ {
		e := base + 4 + uint32(8*i)
		if int(e)+8 > len(d) {
			break
		}
		off, ln := base+le.Uint32(d[e:]), int(le.Uint16(d[e+4:]))
		k := key
		var u []uint16
		for j := 0; j < ln && int(off)+2*j+2 <= len(d); j++ {
			c := le.Uint16(d[off+uint32(2*j):]) ^ k
			k = k<<3 | k>>13
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		out = append(out, string(utf16.Decode(u)))
		key += 0x2983
	}
	return out
}

// Langues : numéro du fichier de texte dans a/0/7/.
var Langs = map[string]string{"ja": "2", "en": "4", "fr": "5", "it": "6", "de": "7", "es": "8", "ko": "9"}

// ZonePlaces renvoie, pour chaque numéro de zone, l'indice de son nom de lieu (en-tête de zone, +0x1C,
// 10 bits). C'est la même numérotation que le « lieu de rencontre » des Pokémon (PK6, +0xDA) : le
// Soul Link s'en sert pour noter une rencontre ratée sur la carte où est le joueur.
func (r *Rom) ZonePlaces() (map[uint16]uint16, error) {
	zd, err := r.ReadFile("a/0/1/2")
	if err != nil {
		return nil, err
	}
	zg, err := Garc(zd)
	if err != nil || len(zg) == 0 {
		return nil, errors.New("données de zone illisibles")
	}
	hdr := zg[len(zg)-1]
	out := map[uint16]uint16{}
	for z := 0; (z+1)*0x38 <= len(hdr); z++ {
		out[uint16(z)] = le.Uint16(hdr[z*0x38+0x1C:]) & 0x3FF
	}
	return out, nil
}

// ZoneNames renvoie, pour chaque numéro de zone, le nom du lieu dans la langue demandée.
// En-têtes de zone : dernier fichier de a/0/1/2, 0x38 octets par zone, indice du nom en +0x1C (10 bits).
// Noms des lieux : fichier de texte 72 de a/0/7/<langue>.
func (r *Rom) ZoneNames(lang string) (map[uint16]string, error) {
	n, ok := Langs[lang]
	if !ok {
		return nil, fmt.Errorf("langue inconnue : %s (ja, en, fr, it, de, es, ko)", lang)
	}
	td, err := r.ReadFile("a/0/7/" + n)
	if err != nil {
		return nil, err
	}
	tg, err := Garc(td)
	if err != nil || len(tg) <= 72 {
		return nil, errors.New("textes du jeu illisibles")
	}
	places := Text(tg[72])
	zd, err := r.ReadFile("a/0/1/2")
	if err != nil {
		return nil, err
	}
	zg, err := Garc(zd)
	if err != nil || len(zg) == 0 {
		return nil, errors.New("données de zone illisibles")
	}
	hdr := zg[len(zg)-1]
	out := map[uint16]string{}
	for z := 0; (z+1)*0x38 <= len(hdr); z++ {
		idx := int(le.Uint16(hdr[z*0x38+0x1C:]) & 0x3FF)
		if idx < len(places) && places[idx] != "" {
			out[uint16(z)] = places[idx]
		}
	}
	return out, nil
}

// PlaceNames renvoie les noms de lieux du jeu par indice. C'est l'indice enregistré dans chaque
// Pokémon comme « lieu de rencontre » (PK6, +0xDA) : utile pour afficher où une capture a eu lieu.
func (r *Rom) PlaceNames(lang string) ([]string, error) {
	n, ok := Langs[lang]
	if !ok {
		return nil, fmt.Errorf("langue inconnue : %s", lang)
	}
	td, err := r.ReadFile("a/0/7/" + n)
	if err != nil {
		return nil, err
	}
	tg, err := Garc(td)
	if err != nil || len(tg) <= 72 {
		return nil, errors.New("textes du jeu illisibles")
	}
	return Text(tg[72]), nil
}

// GameNames : noms tirés des textes du jeu du joueur, dans sa langue (fichiers de a/0/7/<langue>).
// Indices des fichiers vérifiés sur X (fr) et Y (en) 1.0 le 30/11/2026 [V] : 13 attaques (618 entrées),
// 34 talents (189), 96 objets (718 ; le 98 est une seconde liste d'objets), 80 espèces (800, 0 = Œuf),
// 47 natures (26, la dernière est un gabarit de texte, retirée ; le 51 contient les rubans).
// Un fichier dont le nombre d'entrées ne colle pas est ignoré (le compagnon affiche alors des numéros).
func (r *Rom) GameNames(lang string) (map[string][]string, error) {
	n, ok := Langs[lang]
	if !ok {
		return nil, fmt.Errorf("langue inconnue : %s", lang)
	}
	td, err := r.ReadFile("a/0/7/" + n)
	if err != nil {
		return nil, err
	}
	tg, err := Garc(td)
	if err != nil {
		return nil, errors.New("textes du jeu illisibles")
	}
	want := []struct {
		key      string
		file     int
		min, max int
	}{{"attaques", 13, 617, 640}, {"talents", 34, 188, 200}, {"objets", 96, 717, 800}, {"especes", 80, 722, 820}, {"natures", 47, 25, 26}}
	out := map[string][]string{}
	for _, w := range want {
		if w.file >= len(tg) {
			continue
		}
		t := Text(tg[w.file])
		if len(t) >= w.min && len(t) <= w.max {
			if w.key == "natures" && len(t) > 25 {
				t = t[:25] // 26e entrée : gabarit de texte, pas une nature
			}
			out[w.key] = t
		}
	}
	if len(out) == 0 {
		return nil, errors.New("aucun nom reconnu dans les textes du jeu")
	}
	return out, nil
}

// Walk appelle fn pour chaque fichier du RomFS (chemin complet, taille).
func (r *Rom) Walk(fn func(path string, size int64)) {
	var walk func(dir uint32, prefix string, depth int)
	walk = func(dir uint32, prefix string, depth int) {
		if depth > 16 || int(dir)+24 > len(r.dirMeta) {
			return
		}
		child, file := le.Uint32(r.dirMeta[dir+8:]), le.Uint32(r.dirMeta[dir+12:])
		for fo, n := file, 0; fo != 0xFFFFFFFF && int(fo)+32 <= len(r.fileMeta) && n < 100000; n++ {
			nl := le.Uint32(r.fileMeta[fo+28:])
			if int(fo+32+nl) > len(r.fileMeta) {
				break
			}
			fn(prefix+name16(r.fileMeta[fo+32:fo+32+nl]), int64(le.Uint64(r.fileMeta[fo+16:])))
			fo = le.Uint32(r.fileMeta[fo+4:])
		}
		for c, n := child, 0; c != 0xFFFFFFFF && int(c)+24 <= len(r.dirMeta) && n < 100000; n++ {
			nl := le.Uint32(r.dirMeta[c+20:])
			if int(c+24+nl) > len(r.dirMeta) {
				break
			}
			walk(c, prefix+name16(r.dirMeta[c+24:c+24+nl])+"/", depth+1)
			c = le.Uint32(r.dirMeta[c+4:])
		}
	}
	walk(0, "", 0)
}

// GarcFile : archive GARC lue à la demande dans le dump (pour les grosses archives comme a/0/0/7, sans
// tout charger en mémoire).
type GarcFile struct {
	r       *Rom
	base    int64
	dataOff int64
	entries [][2]int64 // début et taille du premier sous-fichier de chaque entrée (taille -1 : vide)
}

// OpenGarc lit les tables d'une archive GARC du jeu.
func (r *Rom) OpenGarc(path string) (*GarcFile, error) {
	base, size, err := r.locate(path)
	if err != nil {
		return nil, err
	}
	h, err := r.at(base, 0x1C)
	if err != nil || string(h[:4]) != "CRAG" {
		return nil, errors.New("archive GARC attendue")
	}
	hl, dataOff := int64(le.Uint32(h[4:])), int64(le.Uint32(h[0x10:]))
	if dataOff > size {
		return nil, errors.New("GARC : en-tête invalide")
	}
	head, err := r.at(base, int(dataOff))
	if err != nil {
		return nil, err
	}
	o := hl
	if o+12 > int64(len(head)) || string(head[o:o+4]) != "OTAF" {
		return nil, errors.New("GARC : table OTAF absente")
	}
	n := int64(le.Uint16(head[o+8:]))
	b := o + int64(le.Uint32(head[o+4:]))
	if o+12+4*n > int64(len(head)) || b+12 > int64(len(head)) {
		return nil, errors.New("GARC : tables hors de l'en-tête")
	}
	g := &GarcFile{r: r, base: base, dataOff: dataOff, entries: make([][2]int64, n)}
	for i := int64(0); i < n; i++ {
		p := b + 12 + int64(le.Uint32(head[o+12+4*i:]))
		if p+16 > int64(len(head)) {
			return nil, errors.New("GARC : table BTAF corrompue")
		}
		if le.Uint32(head[p:]) == 0 {
			g.entries[i] = [2]int64{0, -1}
			continue
		}
		st, ln := int64(le.Uint32(head[p+4:])), int64(le.Uint32(head[p+12:]))
		if dataOff+st+ln > size {
			return nil, errors.New("GARC : sous-fichier hors de l'archive")
		}
		g.entries[i] = [2]int64{st, ln}
	}
	return g, nil
}

// Len : nombre d'entrées.
func (g *GarcFile) Len() int { return len(g.entries) }

// Entry lit le premier sous-fichier de l'entrée i (tel quel, éventuellement compressé) ; n > 0 ne lit que
// ses n premiers octets.
func (g *GarcFile) Entry(i int, n int) ([]byte, error) {
	if i < 0 || i >= len(g.entries) || g.entries[i][1] < 0 {
		return nil, fmt.Errorf("GARC : entrée %d absente", i)
	}
	ln := g.entries[i][1]
	if n > 0 && int64(n) < ln {
		ln = int64(n)
	}
	return g.r.at(g.base+g.dataOff+g.entries[i][0], int(ln))
}

// EntrySize : taille du premier sous-fichier de l'entrée i (-1 si vide).
func (g *GarcFile) EntrySize(i int) int64 {
	if i < 0 || i >= len(g.entries) {
		return -1
	}
	return g.entries[i][1]
}
