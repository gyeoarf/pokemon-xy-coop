// romgfx : outil de recherche, pour l'organisateur. Liste (et, avec -o, enregistre en PNG sur SA machine)
// les images contenues dans le dump du joueur : archives GARC, darc, compression LZ, textures BCLIM/BFLIM.
// Rien n'est copié ailleurs ; les PNG produits ne doivent jamais entrer dans le dépôt.
//
//	romgfx -rom jeu.3ds -chemin a/0/9/3            liste les images de ce fichier
//	romgfx -rom jeu.3ds -chemin a/0/9/3 -o sortie  enregistre aussi chaque image en PNG
//	romgfx -rom jeu.3ds -cherche 32x32             parcourt a/*/*/* et liste les images de cette taille
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gameimg"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gfx"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

var (
	outDir = flag.String("o", "", "dossier où enregistrer les PNG (sur votre machine seulement)")
	flip   = flag.Bool("retourner", false, "retourner les images verticalement")
	only   = flag.Int("index", -1, "seulement cette entrée de l'archive GARC")
	size   = flag.String("cherche", "", "parcourir tout a/*/*/* et lister les images de cette taille (ex. 32x32, ou * pour toutes)")
	ecran  = flag.Bool("ecran-equipe", false, "lire comme coop les images de l'écran d'équipe (icônes et interface) ; avec -o, les enregistrer")
	langue = flag.String("langue", "fr", "langue du jeu (pour -ecran-equipe)")
	sig    = flag.String("signature", "", "chercher cette signature (ex. CFNT) dans tous les fichiers du jeu, archives et compression comprises")
	noms   = flag.String("noms", "", "lister les fichiers nommés (archives darc et paquets) dont le nom contient l'un de ces mots, séparés par des virgules (ex. msgwin,yesno,pss,.bclyt) ; avec -o, les enregistrer tels quels")
	police = flag.String("police", "", "police à essayer : chemin[:entrée[:sous-fichier]][@position], écrit un échantillon PNG avec -o")
)

func main() {
	rom := flag.String("rom", "", "votre dump déchiffré (.3ds/.cci/.cxi)")
	path := flag.String("chemin", "", "fichier du RomFS, ex. a/0/9/3")
	flag.Parse()
	if *rom != "" && *sig != "" {
		searchSig(*rom, *sig)
		return
	}
	if *rom != "" && *police != "" {
		tryFont(*rom, *police)
		return
	}
	if *rom != "" && *ecran {
		teamScreen(*rom)
		return
	}
	if *noms != "" {
		*size = "\x00"
	}
	if *rom == "" || (*path == "" && *size == "") {
		flag.Usage()
		os.Exit(2)
	}
	r, err := romread.Open(*rom)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer r.Close()
	if *path != "" {
		scanFile(r, *path, "")
		return
	}
	for a := 0; a < 10; a++ {
		for b := 0; b < 10; b++ {
			for c := 0; c < 10; c++ {
				scanFile(r, fmt.Sprintf("a/%d/%d/%d", a, b, c), *size)
			}
		}
	}
}

func scanFile(r *romread.Rom, path, want string) {
	d, err := r.ReadFile(path)
	if err != nil {
		if want == "" {
			fmt.Fprintln(os.Stderr, err)
		}
		return
	}
	entries := [][]byte{d}
	if g, err := safeGarc(d); err == nil {
		entries = g
	}
	if want == "" {
		fmt.Printf("%s : %d entrée(s)\n", path, len(entries))
	}
	for i, e := range entries {
		if *only >= 0 && i != *only {
			continue
		}
		visit(fmt.Sprintf("%s/%d", path, i), e, want, 0)
	}
}

func safeGarc(d []byte) (out [][]byte, err error) {
	defer func() {
		if recover() != nil {
			out, err = nil, fmt.Errorf("GARC illisible")
		}
	}()
	return romread.Garc(d)
}

func magic(d []byte) string {
	if len(d) < 4 {
		return "?"
	}
	m := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '.'
		}
		return r
	}, string(d[:4]))
	return m
}

func visit(name string, d []byte, want string, depth int) {
	if d == nil || depth > 3 {
		return
	}
	lz := ""
	if len(d) > 0 && (d[0] == 0x10 || d[0] == 0x11) {
		if u, err := gfx.Decompress(d); err == nil {
			d, lz = u, " (LZ)"
		}
	}
	if files, err := gfx.Darc(d); err == nil {
		if want == "" {
			fmt.Printf("%s%s : darc, %d fichiers\n", name, lz, len(files))
		}
		keys := make([]string, 0, len(files))
		for k := range files {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			named(name+"/"+k, k, files[k])
			visit(name+"/"+k, files[k], want, depth+1)
		}
		return
	}
	if files, err := gfx.Pack(d); err == nil {
		if want == "" {
			fmt.Printf("%s%s : paquet à noms, %d image(s)\n", name, lz, len(files))
		}
		for _, f := range files {
			named(name+"/"+f.Name, f.Name, f.Data)
			visit(name+"/"+f.Name, f.Data, want, depth+1)
		}
		return
	}
	if want == "\x00" {
		return // recherche par noms : rien d'autre à afficher
	}
	if t, err := gfx.ParseLIM(d); err == nil {
		dims := fmt.Sprintf("%dx%d", t.Width, t.Height)
		if want != "" && want != "*" && want != dims {
			return
		}
		format := gfx.FormatNames[t.Format]
		if t.Paletted() {
			format = "à palette (annoncé " + format + ")"
		}
		fmt.Printf("%s%s : image %s %s\n", name, lz, dims, format)
		save(name, t)
		return
	}
	if want == "" {
		fmt.Printf("%s%s : %d octets, début « %s »\n", name, lz, len(d), magic(d))
	}
}

func save(name string, t gfx.Texture) {
	if *outDir == "" {
		return
	}
	img, err := t.Decode(*flip)
	if err != nil {
		fmt.Fprintln(os.Stderr, "  ", err)
		return
	}
	p := filepath.Join(*outDir, strings.NewReplacer("/", "_", "\\", "_").Replace(name)+".png")
	os.MkdirAll(*outDir, 0o755)
	f, err := os.Create(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "  ", err)
		return
	}
	defer f.Close()
	png.Encode(f, img)
}

// teamScreen : contrôle de gameimg.Load sur le vrai jeu (ce que coop enverra au plugin).
func teamScreen(rom string) {
	src, err := gameimg.Load(rom, *langue)
	if err != nil {
		fmt.Println("incomplet :", err)
	}
	if src == nil {
		os.Exit(1)
	}
	fmt.Println(src)
	names := make([]string, 0, len(src.UI))
	for n := range src.UI {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		b := src.UI[n].Rect
		fmt.Printf("  ui:%s %dx%d\n", n, b.Dx(), b.Dy())
		writePNG("ui_"+n, src.UI[n])
	}
	for _, c := range []struct {
		sp, form, gender int
		egg              bool
	}{{1, 0, 0, false}, {3, 0, 0, false}, {25, 0, 1, false},
		{150, 1, 2, false}, {521, 0, 1, false}, {656, 0, 0, false}, {658, 0, 0, false}, {1, 0, 0, true}} {
		n, img := src.Icon(c.sp, c.form, c.gender, c.egg)
		fmt.Printf("  espèce %d forme %d sexe %d œuf %v -> icône %d (%v)\n", c.sp, c.form, c.gender, c.egg, n, img != nil)
		if img != nil {
			writePNG(fmt.Sprintf("icone_%d", n), img)
		}
	}
}

func writePNG(name string, img *image.NRGBA) {
	if *outDir == "" {
		return
	}
	os.MkdirAll(*outDir, 0o755)
	f, err := os.Create(filepath.Join(*outDir, name+".png"))
	if err != nil {
		return
	}
	defer f.Close()
	png.Encode(f, img)
}

// searchSig : parcourt tout le RomFS (fichiers jusqu'à 256 Mo), entre dans les GARC (tous les
// sous-fichiers) et la compression LZ, et donne chaque position de la signature.
// named affiche un fichier nommé d'une archive si son nom contient l'un des mots de -noms.
func named(where, name string, d []byte) {
	if *noms == "" {
		return
	}
	low := strings.ToLower(name)
	for _, w := range strings.Split(strings.ToLower(*noms), ",") {
		if w = strings.TrimSpace(w); w != "" && strings.Contains(low, w) {
			fmt.Printf("%s : %d octets, début « %s »\n", where, len(d), magic(d))
			if *outDir != "" {
				out := filepath.Join(*outDir, strings.NewReplacer("/", "_", " ", "_").Replace(where))
				os.MkdirAll(*outDir, 0o755)
				os.WriteFile(out, d, 0o644)
			}
			return
		}
	}
}

func searchSig(rom, magic string) {
	r, err := romread.Open(rom)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer r.Close()
	var paths []string
	r.Walk(func(p string, size int64) {
		if size > 0 && size <= 256<<20 {
			paths = append(paths, p)
		}
	})
	found := 0
	look := func(where string, d []byte) {
		for off := 0; ; {
			i := strings.Index(string(d[off:]), magic)
			if i < 0 {
				return
			}
			off += i
			size := 0
			if off+0x10 <= len(d) {
				size = int(uint32(d[off+0xC]) | uint32(d[off+0xD])<<8 | uint32(d[off+0xE])<<16 | uint32(d[off+0xF])<<24)
			}
			fmt.Printf("%s@%d : %s (taille annoncée %d)\n", where, off, magic, size)
			found++
			off += len(magic)
		}
	}
	for _, p := range paths {
		d, err := r.ReadFile(p)
		if err != nil {
			continue
		}
		look(p, d)
		if len(d) < 4 || string(d[:4]) != "CRAG" {
			if u, err := gfx.Decompress(d); err == nil {
				look(p+" (LZ)", u)
			}
			continue
		}
		for i := 0; ; i++ {
			subs, err := romread.GarcEntry(d, i)
			if err != nil {
				break
			}
			for j, s := range subs {
				if len(s) > 0 && (s[0] == 0x10 || s[0] == 0x11) {
					if u, err := gfx.Decompress(s); err == nil {
						look(fmt.Sprintf("%s:%d:%d (LZ)", p, i, j), u)
						continue
					}
				}
			}
		}
	}
	fmt.Printf("%d trouvé(s) dans %d fichiers\n", found, len(paths))
}

// tryFont : lit une police à l'endroit donné et écrit un échantillon (dans les deux sens de feuille).
func tryFont(rom, spec string) {
	r, err := romread.Open(rom)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer r.Close()
	off := 0
	if at := strings.LastIndex(spec, "@"); at >= 0 {
		fmt.Sscan(spec[at+1:], &off)
		spec = spec[:at]
	}
	parts := strings.Split(spec, ":")
	d, err := r.ReadFile(parts[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(parts) > 1 {
		var e, s int
		fmt.Sscan(parts[1], &e)
		if len(parts) > 2 {
			fmt.Sscan(parts[2], &s)
		}
		subs, err := romread.GarcEntry(d, e)
		if err != nil || s >= len(subs) {
			fmt.Fprintln(os.Stderr, "entrée introuvable", err)
			os.Exit(1)
		}
		d = gfx.MaybeDecompress(subs[s])
	} else {
		d = gfx.MaybeDecompress(d)
	}
	if off > len(d) {
		fmt.Fprintln(os.Stderr, "position hors du fichier")
		os.Exit(1)
	}
	for _, flip := range []bool{false, true} {
		f, err := gfx.ParseFont(d[off:], flip)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("police : hauteur de ligne %d, cellule %dx%d, ligne de base %d\n", f.LineFeed, f.CellW, f.CellH, f.Baseline)
		if rs := f.Runes(); len(rs) <= 200 && !flip {
			fmt.Print("caractères :")
			for _, r := range rs {
				fmt.Printf(" U+%04X(%q)", r, r)
			}
			fmt.Println()
		}
		name := "police_endroit"
		if flip {
			name = "police_retournee"
		}
		writePNG(name, f.Render("Grenousse N. 36  21 / 21  ♂ ♀ Éé", 38, 2))
	}
}
