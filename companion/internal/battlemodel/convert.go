package battlemodel

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gfx"
)

// Archive des modèles de combat. Par forme, 8 entrées consécutives à partir de l'entrée E du modèle :
// E+0 « PC » (modèle), E+2 « PT » (textures), E+5 « PB » (animations de combat), E+6 « PK » (Poké Récré).
const BattlePath = "a/0/0/7"

// FieldPath : archive des modèles de carte, où les modèles convertis sont ajoutés à la suite.
const FieldPath = "a/0/2/1"

// Entries : lecture d'une entrée (premier sous-fichier, tel quel) ; n > 0 n'en lit que le début.
type Entries interface {
	Len() int
	Entry(i, n int) ([]byte, error)
}

// Form : espèce et forme de combat (_00 normale, _01… autres formes, _51/_52 méga-évolutions).
type Form struct{ Species, Form int }

func (f Form) String() string { return fmt.Sprintf("%d_%d", f.Species, f.Form) }

func unlz(b []byte) ([]byte, error) {
	if len(b) > 0 && b[0] == 0x11 {
		return gfx.Decompress(b)
	}
	return b, nil
}

func entry(g Entries, i int) ([]byte, error) {
	b, err := g.Entry(i, 0)
	if err != nil {
		return nil, err
	}
	return unlz(b)
}

// sub0 : premier sous-fichier d'un conteneur à deux lettres de l'entrée i (magie vérifiée).
func sub0(g Entries, i int, magic string) ([]byte, error) {
	b, err := entry(g, i)
	if err != nil {
		return nil, err
	}
	if len(b) < 4 || string(b[:2]) != magic {
		return nil, fmt.Errorf("entrée %d : conteneur %s attendu", i, magic)
	}
	c, err := Container(b)
	if err != nil {
		return nil, err
	}
	if len(c) == 0 {
		return nil, fmt.Errorf("entrée %d : conteneur vide", i)
	}
	return c[0], nil
}

// Index donne l'entrée E du modèle de combat de chaque espèce (forme normale), d'après la table du jeu :
// l'entrée 0 de a/0/0/7 a un enregistrement de 4 octets par espèce à partir de 1 (u16 premier rang de
// modèle, u8 nombre de modèles, u8 drapeaux), et E = 4 + 8 × rang. Les rangs suivants d'une espèce sont
// ses autres formes et méga-évolutions, dans un ordre non établi : seule la forme normale est donnée.
// Le nom « pmXXXX_YY » du modèle n'est pas fiable (numéro interne pour Kalos, nom partagé par Genesect).
func Index(g Entries, progress func(done, total int)) (map[Form]int, error) {
	t, err := entry(g, 0)
	if err != nil {
		return nil, err
	}
	out := map[Form]int{}
	n := g.Len()
	for sp := 1; sp <= 721 && 4*sp <= len(t); sp++ {
		r := t[4*(sp-1):]
		rank, count := int(le.Uint16(r)), int(r[2])
		if e := 4 + 8*rank; count > 0 && e+6 < n {
			out[Form{sp, 0}] = e
		}
	}
	if progress != nil {
		progress(1, 1)
	}
	if len(out) == 0 {
		return nil, errors.New("table des modèles de combat non reconnue dans " + BattlePath)
	}
	return out, nil
}

// Result : modèle de carte fabriqué, avec les étapes intermédiaires (pour comparer avec la référence).
type Result struct {
	Model, Tex []byte  // BCH du modèle et des textures, tels que lus dans le jeu
	Fusion     []byte  // BCH fusionné (textures réduites)
	Pack       []byte  // paquet d'animations de carte (173 emplacements)
	MM         []byte  // conteneur « MM » [Fusion, Pack], à compresser pour a/0/2/1
	K          float64 // échelle appliquée à l'os 0
	Top        float32 // haut de la boîte englobante du modèle de combat
}

// Field slots du paquet de carte : 1 arrêt, 3 marche, 4 course, 80 recopie de l'arrêt.
const fieldSlots = 173

// Convert fabrique le modèle de carte de la forme dont le modèle de combat est à l'entrée e ; les
// textures RGBA8 sont réduites d'un facteur f, les autres formats à octets entiers (RGB8, LA8, L8…)
// d'un facteur body (1 : pas de réduction).
func Convert(g Entries, e, f, body int) (*Result, error) {
	model, err := sub0(g, e, "PC")
	if err != nil {
		return nil, err
	}
	tex, err := sub0(g, e+2, "PT")
	if err != nil {
		return nil, err
	}
	pbRaw, err := sub0(g, e+5, "PB")
	if err != nil {
		return nil, err
	}
	pkRaw, err := sub0(g, e+6, "PK")
	if err != nil {
		return nil, err
	}
	pb, extra, err := PackEntries(pbRaw)
	if err != nil {
		return nil, err
	}
	pk, _, err := PackEntries(pkRaw)
	if err != nil {
		return nil, err
	}
	if len(pb[0]) == 0 || len(pb[1]) == 0 {
		return nil, errors.New("animations de combat sans squelette ou sans attente")
	}
	k, top, err := Scale(model)
	if err != nil {
		return nil, err
	}
	walk := pk[26]
	if len(walk) == 0 {
		walk = pk[24]
	}
	if len(walk) == 0 {
		walk = pb[1]
	}
	t := tex
	if f > 1 || body > 1 {
		if t, err = ShrinkTextures(tex, f, body); err != nil {
			return nil, err
		}
	}
	fusion, err := Merge(model, t)
	if err != nil {
		return nil, err
	}
	pack, err := PackMulti(map[int][]byte{0: pb[0], 1: pb[1], 3: walk, 4: walk, 80: pb[1]}, extra, k, fieldSlots)
	if err != nil {
		return nil, err
	}
	return &Result{Model: model, Tex: tex, Fusion: fusion, Pack: pack, MM: MM(fusion, pack), K: k, Top: top}, nil
}

// AppendGarc ajoute des entrées (octets déjà compressés, un sous-fichier chacune) à la fin d'une archive
// GARC v4 dont chaque entrée n'a qu'un sous-fichier ; renvoie l'archive et l'index de la première ajoutée.
func AppendGarc(d []byte, extra [][]byte) ([]byte, int, error) {
	sizes := make([]int, len(extra))
	for i, e := range extra {
		sizes[i] = len(e)
	}
	head, orig, first, err := appendHead(d, sizes)
	if err != nil {
		return nil, 0, err
	}
	out := head
	for _, f := range append(orig, extra...) {
		out = pad4(append(out, f...), len(head))
	}
	return out, first, nil
}

// pad4 complète par 0xFF jusqu'à un multiple de 4 (compté depuis le début des données, à base).
func pad4(b []byte, base int) []byte {
	for (len(b)-base)%4 != 0 {
		b = append(b, 0xFF)
	}
	return b
}

// appendHead : en-tête (jusqu'au bloc BMIF compris) de l'archive d avec des entrées de ces tailles en plus,
// sous-fichiers d'origine, index de la première entrée ajoutée. Les données suivent l'en-tête : chaque
// sous-fichier complété par 0xFF jusqu'à un multiple de 4.
func appendHead(d []byte, extra []int) ([]byte, [][]byte, int, error) {
	if len(d) < 0x1C || string(d[:4]) != "CRAG" {
		return nil, nil, 0, errors.New("archive GARC attendue")
	}
	hl, dataOff := int(le.Uint32(d[4:])), int(le.Uint32(d[0x10:]))
	o := hl
	if o+12 > len(d) || string(d[o:o+4]) != "OTAF" {
		return nil, nil, 0, errors.New("GARC : table OTAF absente")
	}
	n := int(le.Uint16(d[o+8:]))
	b := o + int(le.Uint32(d[o+4:]))
	if o+12+4*n > len(d) || b+12 > len(d) || string(d[b:b+4]) != "BTAF" {
		return nil, nil, 0, errors.New("GARC : table BTAF absente")
	}
	files := make([][]byte, 0, n)
	sizes := make([]int, 0, n+len(extra))
	for i := 0; i < n; i++ {
		p := b + 12 + int(le.Uint32(d[o+12+4*i:]))
		if p+16 > len(d) {
			return nil, nil, 0, errors.New("GARC : table BTAF corrompue")
		}
		if le.Uint32(d[p:]) != 1 {
			return nil, nil, 0, fmt.Errorf("GARC : entrée %d à plusieurs sous-fichiers", i)
		}
		st, ln := dataOff+int(le.Uint32(d[p+4:])), int(le.Uint32(d[p+12:]))
		if st < 0 || st+ln > len(d) {
			return nil, nil, 0, errors.New("GARC : sous-fichier hors de l'archive")
		}
		files = append(files, d[st:st+ln])
		sizes = append(sizes, ln)
	}
	sizes = append(sizes, extra...)
	N := len(sizes)
	if N > 0xFFFF {
		return nil, nil, 0, errors.New("GARC : trop d'entrées")
	}
	var fato, fatb bytes.Buffer
	fato.WriteString("OTAF")
	fato.Write(le.AppendUint32(nil, uint32(12+4*N)))
	fato.Write(le.AppendUint16(nil, uint16(N)))
	fato.Write([]byte{0xFF, 0xFF})
	for i := 0; i < N; i++ {
		fato.Write(le.AppendUint32(nil, uint32(16*i)))
	}
	fatb.WriteString("BTAF")
	fatb.Write(le.AppendUint32(nil, uint32(12+16*N)))
	fatb.Write(le.AppendUint32(nil, uint32(N)))
	big := le.Uint32(d[0x18:])
	pos := 0
	for _, ln := range sizes {
		st := pos
		pos = (pos + ln + 3) &^ 3
		for _, v := range []uint32{1, uint32(st), uint32(pos), uint32(ln)} {
			fatb.Write(le.AppendUint32(nil, v))
		}
		big = max(big, uint32(ln))
	}
	head := append([]byte{}, d[:hl]...)
	doff := hl + fato.Len() + fatb.Len() + 12
	le.PutUint32(head[0x10:], uint32(doff))
	le.PutUint32(head[0x14:], uint32(doff+pos))
	if hl >= 0x1C {
		le.PutUint32(head[0x18:], big)
	}
	head = append(head, fato.Bytes()...)
	head = append(head, fatb.Bytes()...)
	head = append(head, "BMIF"...)
	head = le.AppendUint32(head, 12)
	head = le.AppendUint32(head, uint32(pos))
	return head, files, n, nil
}
