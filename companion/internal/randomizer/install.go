package randomizer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// marker : fichier posé à côté du mod, pour ne jamais écraser ni retirer le mod de quelqu'un d'autre et
// ne pas refaire un tirage déjà en place.
const marker = "coop-randomiseur.json"

type mark struct {
	Seed  uint64   `json:"seed"`
	Algo  int      `json:"algo,omitempty"`  // version du tirage qui a fabriqué ces fichiers
	Opts  string   `json:"opts,omitempty"`  // options (Options.String)
	Files []string `json:"files,omitempty"` // fichiers posés (relatifs au dossier du mod) ; absent = romfs/a/0/1/2 seul
}

// Algo : version actuelle du tirage (2 : une espèce de remplacement par espèce d'origine, 30/11 ; 3 :
// dresseurs et starters ; 4 : starters à deux évolutions, dons sans doublon ; 5 : sauvages et dresseurs
// tirés par place et non par espèce, pour que X et Y donnent les mêmes Pokémon ; 6 : CT tirées parmi les
// attaques de X/Y seulement, 617 au lieu de 621).
//
// Un run Soul Link garde la version de sa création (soullink.RunData.Algo), quelle que soit la version du
// kit installée ensuite chez chacun : le même run donne donc les mêmes fichiers avant et après une mise à
// jour (choix de l'organisateur, 01/12). Règle pour toute modification future du tirage : monter Algo et
// garder l'ancien comportement derrière « if o.algo() < N », sans jamais le retirer tant que MinAlgo le
// couvre. Le test TestDrawFrozen (empreintes de chaque version) échoue sinon.
const Algo = 6

// MinAlgo : plus ancienne version encore reproductible. LegacyAlgo : version des runs créés avant que la
// version soit notée dans le run (01/12) ; leurs fichiers avaient tous été refaits en version 6.
const (
	MinAlgo    = 6
	LegacyAlgo = 6
)

// algo : version demandée (0 = actuelle).
func (o Options) algo() int {
	if o.Algo == 0 {
		return Algo
	}
	return o.Algo
}

// CheckAlgo : refuse une version que ce kit ne sait pas reproduire.
func (o Options) CheckAlgo() error {
	switch a := o.algo(); {
	case a > Algo:
		return fmt.Errorf("ce run a été tiré par une version plus récente de Coop XY (tirage %d, ce kit sait jusqu'au %d) : mettez Coop XY à jour", a, Algo)
	case a < MinAlgo:
		return fmt.Errorf("ce run a été tiré par une version trop ancienne (tirage %d, plus reproductible)", a)
	}
	return nil
}

// sameOpts : options identiques une fois relues (la forme écrite peut changer d'une version à l'autre).
func sameOpts(a string, o Options) bool {
	x, err := ParseOptions(a)
	return err == nil && x.String() == o.String()
}

// keeps : les fichiers posés sont déjà ceux de ce tirage (même graine, mêmes options, même version) : on
// n'y touche pas, même si le kit a changé depuis.
func (m mark) keeps(seed uint64, o Options) bool {
	return m.Seed == seed && m.Algo == o.algo() && sameOpts(m.Opts, o)
}

func modDir(userDir, title string) string { return filepath.Join(userDir, "load", "mods", title) }

// TitleOf : TitleID (dossier des mods) du jeu de ce fichier, X ou Y 1.0.
func TitleOf(rom string) (string, error) {
	c, err := romread.Inspect(rom)
	if err != nil {
		return "", err
	}
	if !c.IsPokemonXY() {
		return "", errors.New("ce fichier n'est pas Pokémon X ou Y")
	}
	return fmt.Sprintf("%016X", c.ProgramID), nil
}

func readMark(dir string) (mark, bool) {
	var m mark
	b, err := os.ReadFile(filepath.Join(dir, marker))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return m, false
	}
	if len(m.Files) == 0 {
		m.Files = []string{"romfs/" + Path}
	}
	return m, true
}

// Build fabrique, depuis la ROM du joueur, les fichiers tirés avec cette graine (chemin relatif au dossier
// du mod : romfs/… ou exefs/code.ips -> contenu).
func Build(r *romread.Rom, seed uint64, o Options) (map[string][]byte, Report, error) {
	if err := o.CheckAlgo(); err != nil {
		return nil, Report{}, err
	}
	var stages map[uint16]int
	var starters []uint16
	var evo []byte
	if o.Stage != "" || o.Gifts || o.Learners != "" || o.Abilities != "" {
		var err error
		if evo, err = r.ReadFile(EvoPath); err != nil {
			return nil, Report{}, err
		}
		if stages, err = Stages(evo); err != nil {
			return nil, Report{}, err
		}
		if starters, err = StarterBases(evo); err != nil {
			return nil, Report{}, err
		}
	}
	files := map[string][]byte{}
	var rep Report
	if !o.NoWild {
		garc, err := r.ReadFile(Path)
		if err != nil {
			return nil, Report{}, err
		}
		out, rp, err := RandomizeWith(garc, seed, o, stages)
		if err != nil {
			return nil, rp, err
		}
		files["romfs/"+Path], rep = out, rp
	}
	if o.Trainers {
		td, err := r.ReadFile(TrData)
		if err != nil {
			return nil, rep, err
		}
		tp, err := r.ReadFile(TrPoke)
		if err != nil {
			return nil, rep, err
		}
		a, b, n, err := RandomizeTrainers(td, tp, seed, o, stages)
		if err != nil {
			return nil, rep, err
		}
		files["romfs/"+TrData], files["romfs/"+TrPoke], rep.Trainer = a, b, n
	}
	if o.Gifts {
		f, err := r.ReadFile(FieldCRO)
		if err != nil {
			return nil, rep, err
		}
		s, err := r.ReadFile(SelectCRO)
		if err != nil {
			return nil, rep, err
		}
		a, b, n, err := RandomizeGifts(f, s, seed, o, stages, starters)
		if err != nil {
			return nil, rep, err
		}
		files["romfs/"+FieldCRO], files["romfs/"+SelectCRO], rep.Gifts = a, b, n
	}
	if o.TMs {
		code, err := r.Code()
		if err != nil {
			return nil, rep, err
		}
		ips, _, err := TMPatch(code, seed)
		if err != nil {
			return nil, rep, err
		}
		files[exefsIPS], rep.TMs = ips, tmCount-(hmLast-hmFirst+1)
	}
	if o.Items {
		g, err := r.ReadFile(ScriptPath)
		if err != nil {
			return nil, rep, err
		}
		out, n, err := RandomizeItems(g, seed)
		if err != nil {
			return nil, rep, err
		}
		files["romfs/"+ScriptPath], rep.Items = out, n
	}
	if o.Learners != "" {
		g, err := r.ReadFile(PersonalPath)
		if err != nil {
			return nil, rep, err
		}
		out, n, err := RandomizeTMCompat(g, evo, seed, o.Learners == "apprenants-famille")
		if err != nil {
			return nil, rep, err
		}
		files["romfs/"+PersonalPath], rep.Learners = out, n
	}
	if o.Abilities != "" {
		g := files["romfs/"+PersonalPath] // après les CT apprenables, sur le même fichier
		if g == nil {
			var err error
			if g, err = r.ReadFile(PersonalPath); err != nil {
				return nil, rep, err
			}
		}
		out, n, err := RandomizeAbilities(g, evo, seed, o.Abilities == "talents-famille")
		if err != nil {
			return nil, rep, err
		}
		files["romfs/"+PersonalPath], rep.Abilities = out, n
	}
	if o.Moves {
		g, err := r.ReadFile(LevelUpPath)
		if err != nil {
			return nil, rep, err
		}
		out, n, err := RandomizeLevelUp(g, seed)
		if err != nil {
			return nil, rep, err
		}
		files["romfs/"+LevelUpPath], rep.Moves = out, n
	}
	return files, rep, nil
}

// Install fabrique les fichiers tirés avec cette graine à partir de la ROM du joueur et les écrit dans le
// dossier des mods d'Azahar. Renvoie faux si ce tirage était déjà en place. Le jeu doit être relancé.
func Install(userDir, rom string, seed uint64, o Options) (bool, Report, error) {
	title, err := TitleOf(rom)
	if err != nil {
		return false, Report{}, err
	}
	dir := modDir(userDir, title)
	m, ours := readMark(dir)
	if err := o.CheckAlgo(); err != nil {
		return false, Report{}, err
	}
	if ours && m.keeps(seed, o) {
		return false, Report{}, nil
	}
	r, err := romread.Open(rom)
	if err != nil {
		return false, Report{}, err
	}
	defer r.Close()
	files, rep, err := Build(r, seed, o)
	if err != nil {
		return false, rep, err
	}
	for p := range files {
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if _, err := os.Stat(dst); err == nil && !(ours && contains(m.Files, p)) {
			return false, rep, fmt.Errorf("un autre mod remplace déjà %s : retirez-le d'abord", dst)
		}
	}
	if ours {
		removeFiles(dir, m.Files) // tirage précédent (peut-être avec d'autres fichiers)
	}
	var names []string
	for p, data := range files {
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return false, rep, err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return false, rep, err
		}
		names = append(names, p)
	}
	mb, _ := json.Marshal(mark{Seed: seed, Algo: o.algo(), Opts: o.String(), Files: names})
	return true, rep, os.WriteFile(filepath.Join(dir, marker), mb, 0o644)
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// removeFiles retire ces fichiers du mod et les dossiers devenus vides (sans toucher au reste).
func removeFiles(dir string, files []string) {
	for _, p := range files {
		os.Remove(filepath.Join(dir, filepath.FromSlash(p)))
		for d := filepath.Dir(p); d != "." && d != "/"; d = filepath.Dir(d) {
			os.Remove(filepath.Join(dir, filepath.FromSlash(d)))
		}
	}
}

// Remove retire les fichiers posés par Install (et seulement eux). Faux s'il n'y avait rien à retirer.
func Remove(userDir, rom string) (bool, error) {
	title, err := TitleOf(rom)
	if err != nil {
		return false, err
	}
	dir := modDir(userDir, title)
	m, ours := readMark(dir)
	if !ours {
		return false, nil
	}
	removeFiles(dir, m.Files)
	err = os.Remove(filepath.Join(dir, marker))
	os.Remove(dir)
	return true, err
}

// Installed : graine et options du tirage en place pour ce jeu (0 si aucun).
func Installed(userDir, rom string) (uint64, string) {
	title, err := TitleOf(rom)
	if err != nil {
		return 0, ""
	}
	if m, ok := readMark(modDir(userDir, title)); ok {
		return m.Seed, strings.TrimSpace(m.Opts)
	}
	return 0, ""
}
