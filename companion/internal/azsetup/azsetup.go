// Package azsetup trouve l'installation d'Azahar du joueur, vérifie et coche les réglages dont coop a
// besoin (serveur RPC, chargeur de plugins 3GX) et installe le plugin dans sa carte SD virtuelle.
//
// Emplacements et clés relevés dans le code d'Azahar (src/common/file_util.cpp, common_paths.h,
// citra_qt/configuration/config.cpp) le 30/11 :
//   - Windows : dossier « user » à côté d'azahar.exe (version portable), sinon %APPDATA%\Azahar ;
//   - macOS : ~/Library/Application Support/Azahar, sauf si les dossiers XDG d'une ancienne
//     installation existent (~/.local/share/azahar-emu et ~/.config/azahar-emu) ;
//   - Linux : $XDG_DATA_HOME/azahar-emu, réglages dans $XDG_CONFIG_HOME/azahar-emu.
//
// Réglages (qt-config.ini, format QSettings) : [Debugging] enable_rpc_server, [System] plugin_loader,
// [Data%20Storage] use_custom_storage + sdmc_directory (carte SD ailleurs), [UI] Paths\recentFiles.
// Azahar réécrit ce fichier en se fermant : on n'y touche que lorsqu'il est fermé.
package azsetup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proc"
)

type Azahar struct {
	UserDir    string // dossier des données d'Azahar
	ConfigFile string // qt-config.ini
	SDMC       string // carte SD virtuelle
}

// candidates renvoie les couples (données, réglages) possibles, du plus probable au moins probable.
func candidates() [][2]string {
	home, _ := os.UserHomeDir()
	xdg := func(env, def string) string {
		if v := os.Getenv(env); v != "" {
			return v
		}
		return filepath.Join(home, def)
	}
	var c [][2]string
	if d := os.Getenv("COOP_AZAHAR_DIR"); d != "" { // version portable, ou installation particulière
		c = append(c, [2]string{d, filepath.Join(d, "config")})
	}
	switch runtime.GOOS {
	case "windows":
		if a := os.Getenv("APPDATA"); a != "" {
			d := filepath.Join(a, "Azahar")
			c = append(c, [2]string{d, filepath.Join(d, "config")})
		}
	case "darwin":
		c = append(c, [2]string{
			filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "azahar-emu"),
			filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "azahar-emu"),
		})
		d := filepath.Join(home, "Library", "Application Support", "Azahar")
		c = append(c, [2]string{d, filepath.Join(d, "config")})
	default:
		c = append(c, [2]string{
			filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "azahar-emu"),
			filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "azahar-emu"),
		})
	}
	return c
}

// ErrNotFound : Azahar n'a jamais été lancé sur cet ordinateur (ou version portable non signalée).
var ErrNotFound = errors.New("dossier d'Azahar introuvable : lancez Azahar une fois, fermez-le, puis relancez coop (version portable : variable COOP_AZAHAR_DIR = le dossier « user » à côté d'azahar.exe)")

// Find trouve l'installation d'Azahar : la première dont le fichier de réglages existe.
func Find() (Azahar, error) {
	for _, c := range candidates() {
		cfg := filepath.Join(c[1], "qt-config.ini")
		if _, err := os.Stat(cfg); err == nil {
			a := Azahar{UserDir: c[0], ConfigFile: cfg, SDMC: filepath.Join(c[0], "sdmc")}
			if ini, err := readIni(cfg); err == nil {
				if ini.get("Data%20Storage", "use_custom_storage") == "true" {
					if d := ini.get("Data%20Storage", "sdmc_directory"); d != "" {
						a.SDMC = d
					}
				}
			}
			return a, nil
		}
	}
	return Azahar{}, ErrNotFound
}

// Settings dit si le serveur RPC et le chargeur de plugins sont cochés.
func (a Azahar) Settings() (rpc, plugins bool, err error) {
	ini, err := readIni(a.ConfigFile)
	if err != nil {
		return false, false, err
	}
	return ini.get("Debugging", "enable_rpc_server") == "true", ini.get("System", "plugin_loader") == "true", nil
}

// EnableSettings coche le serveur RPC et le chargeur de plugins. Azahar doit être fermé (sinon il
// remettrait ses propres réglages en se fermant). Une copie de l'ancien fichier est gardée à côté.
func (a Azahar) EnableSettings() error {
	if Running() {
		return errors.New("Azahar est ouvert : fermez-le d'abord")
	}
	b, err := os.ReadFile(a.ConfigFile)
	if err != nil {
		return err
	}
	ini := parseIni(string(b))
	ini.set("Debugging", "enable_rpc_server", "true")
	ini.set("Debugging", `enable_rpc_server\default`, "false")
	ini.set("System", "plugin_loader", "true")
	ini.set("System", `plugin_loader\default`, "false")
	if err := os.WriteFile(a.ConfigFile+".avant-coop", b, 0o644); err != nil {
		return err
	}
	return os.WriteFile(a.ConfigFile, []byte(ini.String()), 0o644)
}

// PluginSource cherche le dossier « luma » du plugin livré avec coop : à côté du programme, dans les
// ressources d'une application macOS, ou dans le dossier courant.
func PluginSource() (string, error) {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		d := filepath.Dir(exe)
		dirs = append(dirs, d, filepath.Join(d, "fichiers"), filepath.Join(d, "..", "Resources"), filepath.Join(d, "..", "..", ".."))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	for _, d := range dirs {
		p := filepath.Join(d, "plugin-optionnel", "luma", "plugins")
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("plugin introuvable : gardez le dossier du kit tel qu'il a été décompressé (dossier « fichiers » compris)")
}

// PluginTitles : jeux pour lesquels le plugin existe (X et Y 1.0).
var PluginTitles = []string{"0004000000055D00", "0004000000055E00"}

// InstallPlugin copie le plugin (src = …/luma/plugins) dans la carte SD d'Azahar. Renvoie le nombre de
// fichiers copiés. Fonctionne Azahar ouvert : le plugin est lu au lancement du jeu.
func (a Azahar) InstallPlugin(src string) (int, error) {
	n := 0
	for _, t := range PluginTitles {
		from := filepath.Join(src, t, "coop.3gx")
		if _, err := os.Stat(from); err != nil {
			continue
		}
		dir := filepath.Join(a.SDMC, "luma", "plugins", t)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return n, err
		}
		if err := copyFile(from, filepath.Join(dir, "coop.3gx")); err != nil {
			return n, err
		}
		n++
	}
	if n == 0 {
		return 0, fmt.Errorf("aucun plugin dans %s", src)
	}
	return n, nil
}

// PluginInstalled dit si le plugin est déjà dans la carte SD (pour X et Y).
func (a Azahar) PluginInstalled() bool {
	for _, t := range PluginTitles {
		if _, err := os.Stat(filepath.Join(a.SDMC, "luma", "plugins", t, "coop.3gx")); err != nil {
			return false
		}
	}
	return true
}

// RecentGames renvoie les fichiers récemment ouverts dans Azahar qui existent encore.
func (a Azahar) RecentGames() []string {
	ini, err := readIni(a.ConfigFile)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range qtList(ini.get("UI", `Paths\recentFiles`)) {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// Running dit si Azahar est ouvert.
func Running() bool {
	// Sous Windows, liste des processus lue directement : plus de « tasklist », dont l'invite
	// de commandes s'ouvrait à chaque rafraîchissement de la fenêtre Coop XY.
	return proc.Running("azahar.exe")
}

// Count : nombre d'Azahar ouverts (-1 si inconnu). Plusieurs sur un même ordinateur pour les essais.
func Count() int { return proc.Count("azahar.exe") }

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// UpdateInstalled dit si une mise à jour du jeu (titre 0004000E…) est installée dans la carte SD
// d'Azahar : sdmc/Nintendo 3DS/<id0>/<id1>/title/0004000e/<titre bas>/content. Le mod ne marche
// qu'avec la 1.0 ; Azahar charge la mise à jour par-dessus le jeu. programID : titre du jeu (X ou Y).
func (a Azahar) UpdateInstalled(programID uint64) bool {
	if a.SDMC == "" {
		return false
	}
	low := fmt.Sprintf("%08x", uint32(programID))
	m, _ := filepath.Glob(filepath.Join(a.SDMC, "Nintendo 3DS", "*", "*", "title", "0004000e", low, "content", "*.app"))
	return len(m) > 0
}

// TestedVersion : version d'Azahar avec laquelle le kit est vérifié.
const TestedVersion = "2127.0.1"

var versionRE = regexp.MustCompile(`Azahar Version: ([0-9][0-9.]*)`)

// Version : version d'Azahar lue au début de son journal (« Azahar Version: 2127.0.1 | … », écrit à
// chaque lancement) ; vide si le journal manque ou ne la donne pas.
func (a Azahar) Version() string {
	f, err := os.Open(filepath.Join(a.UserDir, "log", "azahar_log.txt"))
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 16<<10)
	n, _ := io.ReadFull(f, b)
	if m := versionRE.FindSubmatch(b[:n]); m != nil {
		return string(m[1])
	}
	return ""
}
