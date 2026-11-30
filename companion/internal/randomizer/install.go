package randomizer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// marker : fichier posé à côté du mod, pour ne jamais écraser ni retirer le mod de quelqu'un d'autre et
// ne pas refaire un tirage déjà en place.
const marker = "coop-randomiseur.json"

type mark struct {
	Seed uint64 `json:"seed"`
	Algo int    `json:"algo,omitempty"` // version du tirage : un tirage plus ancien est refait
	Opts string `json:"opts,omitempty"` // options (Options.String)
}

// algo : version du tirage (2 : une espèce de remplacement par espèce d'origine, 30/11).
const algo = 2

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

// Install fabrique a/0/1/2 tiré avec cette graine à partir de la ROM du joueur et l'écrit dans le
// dossier des mods d'Azahar. Renvoie faux si ce tirage était déjà en place. Le jeu doit être relancé
// pour le prendre en compte.
func Install(userDir, rom string, seed uint64, o Options) (bool, Report, error) {
	title, err := TitleOf(rom)
	if err != nil {
		return false, Report{}, err
	}
	dir := modDir(userDir, title)
	dst := filepath.Join(dir, "romfs", filepath.FromSlash(Path))
	var m mark
	b, merr := os.ReadFile(filepath.Join(dir, marker))
	if merr == nil && json.Unmarshal(b, &m) == nil && m.Seed == seed && m.Algo == algo && m.Opts == o.String() {
		if _, err := os.Stat(dst); err == nil {
			return false, Report{}, nil
		}
	}
	if _, err := os.Stat(dst); err == nil && merr != nil {
		return false, Report{}, fmt.Errorf("un autre mod remplace déjà les rencontres (%s) : retirez-le d'abord", dst)
	}
	r, err := romread.Open(rom)
	if err != nil {
		return false, Report{}, err
	}
	defer r.Close()
	garc, err := r.ReadFile(Path)
	if err != nil {
		return false, Report{}, err
	}
	var stages map[uint16]int
	if o.Stage != "" {
		evo, err := r.ReadFile(EvoPath)
		if err != nil {
			return false, Report{}, err
		}
		if stages, err = Stages(evo); err != nil {
			return false, Report{}, err
		}
	}
	out, rep, err := RandomizeWith(garc, seed, o, stages)
	if err != nil {
		return false, rep, err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, rep, err
	}
	if err := os.WriteFile(dst, out, 0o644); err != nil {
		return false, rep, err
	}
	mb, _ := json.Marshal(mark{Seed: seed, Algo: algo, Opts: o.String()})
	return true, rep, os.WriteFile(filepath.Join(dir, marker), mb, 0o644)
}

// Remove retire le fichier posé par Install (et seulement lui). Faux s'il n'y avait rien à retirer.
func Remove(userDir, rom string) (bool, error) {
	title, err := TitleOf(rom)
	if err != nil {
		return false, err
	}
	dir := modDir(userDir, title)
	if _, err := os.Stat(filepath.Join(dir, marker)); err != nil {
		return false, nil
	}
	os.Remove(filepath.Join(dir, "romfs", filepath.FromSlash(Path)))
	// Dossiers vides laissés par le mod : retirés (sans toucher à ce qu'un autre mod y aurait mis).
	for _, d := range []string{"a/0/1", "a/0", "a", ""} {
		os.Remove(filepath.Join(dir, "romfs", filepath.FromSlash(d)))
	}
	return true, os.Remove(filepath.Join(dir, marker))
}

// Installed : graine du tirage en place pour ce jeu (0 si aucun).
func Installed(userDir, rom string) uint64 {
	title, err := TitleOf(rom)
	if err != nil {
		return 0
	}
	var m mark
	if b, err := os.ReadFile(filepath.Join(modDir(userDir, title), marker)); err == nil && json.Unmarshal(b, &m) == nil {
		return m.Seed
	}
	return 0
}
