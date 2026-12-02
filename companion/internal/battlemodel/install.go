package battlemodel

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/randomizer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Installation des Pokémon qui suivent : chaque forme ordinaire (pas les méga-évolutions) est convertie
// une fois, chez le joueur, depuis son jeu, et ajoutée à la suite de a/0/2/1 dans le dossier des mods
// d'Azahar. Le pilote charge ensuite n'importe quel Pokémon de tête sans relancer le jeu. Le marqueur
// donne le rang de chaque forme : modèle 0x1800 + rang, ressource Base + rang.

// ErrOutdated : modèles préparés par une version précédente (ou avec un autre réglage) ; la fenêtre les
// refait d'elle-même.
var ErrOutdated = errors.New("modèles des Pokémon qui suivent d'une version précédente : refaites-les depuis la fenêtre Coop")

// Marker : fichier posé à côté du mod (distinct de celui du randomiseur).
const Marker = "coop-suiveurs.json"

// algo : version de la conversion ; une installation plus ancienne est refaite.
const algo = 4 // 2 : index par la table du jeu (Kalos compris) ; 3 : taille de chaque modèle ; 4 : textures RGB8, LA8, L8… réduites aussi

// ModelBase : numéro de modèle du premier Pokémon converti (le jeu n'en utilise pas à partir de là).
const ModelBase = 0x1800

// TemplateModel : modèle de carte dont l'entrée de 0x18 octets (a/0/2/2) sert de patron.
const TemplateModel = 0x1012

// DefaultShrink : réduction des textures (2 et 4 essayées en jeu ; 4 divise encore la mémoire occupée,
// donc plus de Pokémon différents par carte avant le garde-fou).
const DefaultShrink = 4

// Enabled : modèles convertis utilisés par le pilote et préparés par la fenêtre, par défaut depuis le
// 01/12 (le jeu gèle quand trop de modèles convertis sont chargés sur une carte : garde-fou de 2 Mo dans
// le pilote ; un passage de porte rend la mémoire, vérifié en jeu). COOP_SUIVEURS_CONVERTIS=0 les coupe.
func Enabled() bool { return os.Getenv("COOP_SUIVEURS_CONVERTIS") != "0" }

// BodyShrink : réduction des textures autres que RGBA8 (RGB8, LA8, L8… : surtout le corps). Mesure du Mac
// le 02/12 : laissées entières, elles faisaient 60 à 90 % du poids (Feunnec 1,4 Mo, deux starters ne
// tenaient pas ensemble sous la limite de 2 Mo). Quart par défaut ; COOP_SUIVEURS_REDUCTION_CORPS=1, 2
// ou 4 pour comparer le rendu (les modèles sont alors refaits).
func BodyShrink() int {
	switch os.Getenv("COOP_SUIVEURS_REDUCTION_CORPS") {
	case "1":
		return 1
	case "2":
		return 2
	}
	return 4
}

type marker struct {
	Algo   int            `json:"algo"`
	Shrink int            `json:"reduction"`
	Body   int            `json:"reductionCorps,omitempty"`
	Base   int            `json:"base"`  // nombre d'entrées de a/0/2/1 dans le jeu
	Size   int64          `json:"size"`  // taille du fichier posé (pour voir s'il a été remplacé)
	Forms  map[string]int `json:"forms"` // "espèce_forme" -> rang
	Sizes  map[string]int `json:"sizes"` // "espèce_forme" -> taille du modèle décompressé (mémoire du jeu)
}

// Installed : Pokémon convertis en place pour ce jeu.
type Installed struct {
	Base   int
	Shrink int
	Forms  map[Form]int
	Sizes  map[Form]int // taille du modèle décompressé : ce qu'il occupe dans la mémoire du jeu
}

func modDir(userDir, title string) string { return filepath.Join(userDir, "load", "mods", title) }

func fieldFile(dir string) string {
	return filepath.Join(dir, "romfs", filepath.FromSlash(FieldPath))
}

func readMarker(dir string) (marker, bool) {
	var m marker
	b, err := os.ReadFile(filepath.Join(dir, Marker))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return m, false
	}
	return m, true
}

func parseForm(s string) (Form, bool) {
	a, b, ok := strings.Cut(s, "_")
	if !ok {
		return Form{}, false
	}
	sp, e1 := strconv.Atoi(a)
	fo, e2 := strconv.Atoi(b)
	return Form{sp, fo}, e1 == nil && e2 == nil
}

// Load : Pokémon convertis en place pour ce jeu (nil s'il n'y en a pas, ou si le fichier a changé).
func Load(userDir, rom string) (*Installed, error) {
	title, err := randomizer.TitleOf(rom)
	if err != nil {
		return nil, err
	}
	dir := modDir(userDir, title)
	m, ok := readMarker(dir)
	if !ok {
		return nil, nil
	}
	st, err := os.Stat(fieldFile(dir))
	if err != nil || st.Size() != m.Size {
		return nil, errors.New("modèles des Pokémon qui suivent absents ou remplacés : refaites-les depuis la fenêtre Coop")
	}
	if m.Algo != algo || m.Body != BodyShrink() && m.Algo >= 4 {
		return nil, ErrOutdated
	}
	in := &Installed{Base: m.Base, Shrink: m.Shrink, Forms: map[Form]int{}, Sizes: map[Form]int{}}
	for k, r := range m.Forms {
		if f, ok := parseForm(k); ok {
			in.Forms[f] = r
			in.Sizes[f] = m.Sizes[k]
		}
	}
	return in, nil
}

// Costs : taille en mémoire de chaque modèle converti (numéro de modèle -> octets).
func (in *Installed) Costs() map[uint16]int {
	out := map[uint16]int{}
	for f, r := range in.Forms {
		out[uint16(ModelBase+r)] = in.Sizes[f]
	}
	return out
}

// Entries : entrées de la table des modèles de carte pour les Pokémon convertis, faites sur le patron
// (entrée du modèle TemplateModel), et modèle de chaque forme.
func (in *Installed) Entries(template []byte) (map[uint16][]byte, map[Form]uint16, error) {
	if len(template) != 0x18 {
		return nil, nil, errors.New("entrée de modèle patron inattendue")
	}
	entries := map[uint16][]byte{}
	models := map[Form]uint16{}
	for f, r := range in.Forms {
		m := uint16(ModelBase + r)
		e := append([]byte{}, template...)
		le.PutUint16(e, m)
		le.PutUint32(e[0x14:], uint32(in.Base+r))
		entries[m] = e
		models[f] = m
	}
	return entries, models, nil
}

// Progress : avancement (étape, fait, total).
type Progress func(step string, done, total int)

// Install convertit toutes les formes ordinaires du jeu et écrit a/0/2/1 avec les modèles ajoutés.
// Renvoie faux si c'était déjà fait. Le jeu doit être relancé une fois ensuite.
func Install(userDir, rom string, shrink int, progress Progress) (bool, int, error) {
	if progress == nil {
		progress = func(string, int, int) {}
	}
	if shrink != 1 && shrink != 2 && shrink != 4 {
		return false, 0, errors.New("réduction des textures : 1, 2 ou 4")
	}
	title, err := randomizer.TitleOf(rom)
	if err != nil {
		return false, 0, err
	}
	dir := modDir(userDir, title)
	dst := fieldFile(dir)
	m, ours := readMarker(dir)
	body := BodyShrink()
	if ours && m.Algo == algo && m.Shrink == shrink && m.Body == body {
		if st, err := os.Stat(dst); err == nil && st.Size() == m.Size {
			return false, len(m.Forms), nil
		}
	}
	if _, err := os.Stat(dst); err == nil && !ours {
		return false, 0, fmt.Errorf("un autre mod remplace déjà %s : retirez-le d'abord", dst)
	}
	r, err := romread.Open(rom)
	if err != nil {
		return false, 0, err
	}
	defer r.Close()
	field, err := r.ReadFile(FieldPath)
	if err != nil {
		return false, 0, err
	}
	g, err := r.OpenGarc(BattlePath)
	if err != nil {
		return false, 0, err
	}
	idx, err := Index(g, func(d, t int) { progress("index", d, t) })
	if err != nil {
		return false, 0, err
	}
	var forms []Form
	for f := range idx {
		if f.Form < 50 && f.Species >= 1 && f.Species <= 721 { // pas de méga-évolution sur la carte
			forms = append(forms, f)
		}
	}
	sort.Slice(forms, func(i, j int) bool {
		if forms[i].Species != forms[j].Species {
			return forms[i].Species < forms[j].Species
		}
		return forms[i].Form < forms[j].Form
	})
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".suiveurs-*")
	if err != nil {
		return false, 0, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	// Conversion en parallèle, écriture dans l'ordre des formes (rang = ordre des réussites).
	type result struct {
		i    int
		lz   []byte
		size int
		err  error
	}
	jobs := make(chan int)
	results := make(chan result)
	var wg sync.WaitGroup
	workers := max(1, runtime.NumCPU()-1)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				res, err := Convert(g, idx[forms[i]], shrink, body)
				if err != nil {
					results <- result{i: i, err: err}
					continue
				}
				results <- result{i: i, lz: randomizer.CompressLZ11(res.MM), size: len(res.MM)}
			}
		}()
	}
	go func() {
		for i := range forms {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()
	bw := bufio.NewWriterSize(tmp, 1<<20)
	pending := map[int]result{}
	next, done := 0, 0
	var sizes []int
	ranks, msizes := map[string]int{}, map[string]int{}
	var failed []string
	var werr error
	for res := range results {
		pending[res.i] = res
		done++
		progress("conversion", done, len(forms))
		for {
			p, ok := pending[next]
			if !ok {
				break
			}
			delete(pending, next)
			if p.err != nil {
				failed = append(failed, fmt.Sprintf("%s (%v)", forms[next], p.err))
			} else if werr == nil {
				ranks[forms[next].String()] = len(sizes)
				msizes[forms[next].String()] = p.size
				sizes = append(sizes, len(p.lz))
				if _, err := bw.Write(p.lz); err != nil {
					werr = err
				}
				for n := len(p.lz); n%4 != 0; n++ {
					bw.WriteByte(0xFF)
				}
			}
			next++
		}
	}
	if werr == nil {
		werr = bw.Flush()
	}
	if werr != nil {
		return false, 0, werr
	}
	if len(sizes) == 0 {
		return false, 0, fmt.Errorf("aucun modèle converti : %s", strings.Join(failed, ", "))
	}
	head, orig, base, err := appendHead(field, sizes)
	if err != nil {
		return false, 0, err
	}
	progress("ecriture", 0, 1)
	out, err := os.CreateTemp(filepath.Dir(dst), ".a021-*")
	if err != nil {
		return false, 0, err
	}
	defer os.Remove(out.Name())
	ow := bufio.NewWriterSize(out, 1<<20)
	ow.Write(head)
	for _, f := range orig {
		ow.Write(f)
		for n := len(f); n%4 != 0; n++ {
			ow.WriteByte(0xFF)
		}
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		out.Close()
		return false, 0, err
	}
	if _, err := io.Copy(ow, tmp); err != nil {
		out.Close()
		return false, 0, err
	}
	if err := ow.Flush(); err != nil {
		out.Close()
		return false, 0, err
	}
	size, _ := out.Seek(0, io.SeekCurrent)
	if err := out.Close(); err != nil {
		return false, 0, err
	}
	os.Remove(dst) // Windows : Rename n'écrase pas
	if err := os.Rename(out.Name(), dst); err != nil {
		return false, 0, fmt.Errorf("écriture de %s impossible (fermez le jeu dans Azahar) : %w", dst, err)
	}
	mb, _ := json.Marshal(marker{Algo: algo, Shrink: shrink, Body: body, Base: base, Size: size, Forms: ranks, Sizes: msizes})
	if err := os.WriteFile(filepath.Join(dir, Marker), mb, 0o644); err != nil {
		return false, 0, err
	}
	progress("ecriture", 1, 1)
	if len(failed) > 0 {
		return true, len(sizes), fmt.Errorf("%d formes non converties : %s", len(failed), strings.Join(failed, ", "))
	}
	return true, len(sizes), nil
}

// Remove retire a/0/2/1 et le marqueur posés par Install (et seulement eux).
func Remove(userDir, rom string) (bool, error) {
	title, err := randomizer.TitleOf(rom)
	if err != nil {
		return false, err
	}
	dir := modDir(userDir, title)
	if _, ours := readMarker(dir); !ours {
		return false, nil
	}
	os.Remove(fieldFile(dir))
	for d := filepath.Dir(fieldFile(dir)); d != dir && strings.HasPrefix(d, dir); d = filepath.Dir(d) {
		os.Remove(d) // seulement s'il est vide
	}
	err = os.Remove(filepath.Join(dir, Marker))
	os.Remove(dir)
	return true, err
}
