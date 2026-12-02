// Fenêtre de coop : installation guidée (réglages d'Azahar, plugin, fichier du jeu) puis partie
// (héberger ou rejoindre, lien à copier, journal, discussion). La partie elle-même tourne dans le
// programme coop habituel, lancé en arrière-plan : la fenêtre n'en est qu'un habillage, et coop reste
// utilisable seul dans un terminal.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azsetup"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/battlemodel"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gameimg"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proc"
)

// App : méthodes appelées par la page de la fenêtre.
type App struct {
	ctx      context.Context
	emit     func(event string, data ...any)
	pickFile func() (string, error)
	// Fichier d'un Soul Link exporté : où l'enregistrer (nom proposé), lequel reprendre.
	saveRun func(name string) (string, error)
	pickRun func() (string, error)
	setClip func(string) error

	mu      sync.Mutex
	child   *exec.Cmd
	stdin   io.WriteCloser
	done    chan struct{}
	mode    string
	link    string
	journal []string
	soul    json.RawMessage
	alerte  string
	gel     string          // dernier rapport de gel écrit par coop (chemin)
	icons   *gameimg.Source // icônes des Pokémon, lues dans le jeu du joueur
	iconRom string
	refus   bool // l'hôte a refusé la connexion
	// relancer : le jeu doit être relancé dans Azahar (tirage posé ou retiré) ; effacé au prochain
	// lancement du jeu (plugin reconnecté) ou par « C'est fait ».
	relancer string
	// Partie en cours, lue dans les lignes de coop : réseau (« @etat ») et jeu trouvé ou non par le pilote.
	debut   time.Time
	perdu   time.Time // invité : connexion perdue depuis (zéro si connecté ou jamais connecté)
	reseau  etatReseau
	jeuEtat string // "" = pas encore de nouvelles, "attente", "ok"
	jeuMsg  string
	copying bool
	// Modèles des Pokémon qui suivent (coop suiveurs preparer) : en cours, avancement, dernière erreur.
	suivEnCours bool
	suivPct     int
	suivErreur  string
}

func NewApp() *App {
	return &App{emit: func(string, ...any) {}}
}

// Etat : tout ce que la page affiche.
type Etat struct {
	Version string `json:"version"`

	AzaharTrouve   bool     `json:"azaharTrouve"`
	AzaharErreur   string   `json:"azaharErreur"`
	AzaharOuvert   bool     `json:"azaharOuvert"`
	RPC            bool     `json:"rpc"`
	Plugins        bool     `json:"plugins"`
	PluginInstalle bool     `json:"pluginInstalle"`
	PluginDispo    bool     `json:"pluginDispo"`
	PluginAJour    bool     `json:"pluginAJour"`
	JeuxRecents    []string `json:"jeuxRecents"`

	Jeu          string `json:"jeu"`
	JeuNom       string `json:"jeuNom"`
	Langue       string `json:"langue"`
	JeuProbleme  string `json:"jeuProbleme"`
	JeuReparable bool   `json:"jeuReparable"`
	CopieEnCours bool   `json:"copieEnCours"`

	Pseudo  string   `json:"pseudo"`
	Pret    bool     `json:"pret"`
	EnCours bool     `json:"enCours"`
	Mode    string   `json:"mode"`
	Lien    string   `json:"lien"`
	Journal []string `json:"journal"`
	// Soul : état du run Soul Link envoyé par coop (voir app.WindowSoul), nil avant le premier.
	Soul json.RawMessage `json:"soul"`
	// Alerte : problème qui empêche de jouer ensemble (version différente, jeu mis à jour...).
	Alerte string `json:"alerte,omitempty"`
	Gel    string `json:"gel,omitempty"`
	// Relancer : bandeau « relancez le jeu » qui reste tant que le jeu n'a pas été relancé.
	Relancer string `json:"relancer,omitempty"`
	Refus    bool   `json:"refus,omitempty"`
	// Suiveurs : modèles des Pokémon qui suivent ("absent", "encours", "pret", "erreur" ; "" sans jeu).
	Suiveurs    string `json:"suiveurs"`
	SuiveursPct int    `json:"suiveursPct,omitempty"`
	SuiveursNb  int    `json:"suiveursNb,omitempty"`
	SuiveursMsg string `json:"suiveursMsg,omitempty"`
	// SuiveurCache : le joueur a caché son Pokémon qui suit (réglage de coop, app.FollowerHidden).
	SuiveurCache bool `json:"suiveurCache,omitempty"`
	// SuiveurMode : « tous », « cache » (le sien caché) ou « aucun » (aucun Pokémon qui suit dans ce jeu).
	SuiveurMode string `json:"suiveurMode,omitempty"`
	// Pendant la partie : réseau (connecté, nom de l'ami présent), et le jeu vu ou non dans Azahar.
	Connecte    bool   `json:"connecte"`
	Ami         string `json:"ami,omitempty"`
	JeuEtat     string `json:"jeuEtat,omitempty"`
	JeuMsg      string `json:"jeuMsg,omitempty"`
	Injoignable bool   `json:"injoignable,omitempty"` // invité jamais connecté au bout de 25 s : lien à vérifier
	// Perdu : invité qui était connecté et ne l'est plus depuis 30 s (l'organisateur a peut-être relancé : nouveau lien).
	Perdu bool `json:"perdu,omitempty"`
}

type etatReseau struct {
	Connecte bool   `json:"connecte"`
	Ami      string `json:"ami"`
}

// jeuLigne traduit une ligne du pilote en état du jeu pour la fenêtre ("" si la ligne n'en parle pas).
func jeuLigne(l string) (etat, msg string) {
	switch {
	case strings.Contains(l, "trouvé dans Azahar"):
		nom := "Pokémon X"
		if strings.Contains(l, "55E00") {
			nom = "Pokémon Y"
		}
		return "ok", nom + " trouvé dans Azahar."
	case strings.Contains(l, "en attente du jeu"), strings.Contains(l, "plus de réponse du jeu"):
		if strings.Contains(l, "n'est pas lancé") || strings.Contains(l, "aucun jeu lancé") {
			return "attente", "Lancez votre Pokémon X ou Y dans Azahar."
		}
		return "attente", "Ouvrez Azahar et lancez votre Pokémon X ou Y. Déjà fait ? Fermez Azahar, rouvrez-le, relancez le jeu."
	}
	return "", ""
}

type prefs struct {
	Pseudo string `json:"pseudo"`
	Pret   bool   `json:"pret,omitempty"` // première configuration terminée : la fenêtre s'ouvre sur le tableau de bord
}

func prefsFile() string { return filepath.Join(app.DataDir(), "fenetre.json") }

func loadPrefs() prefs {
	var p prefs
	if b, err := os.ReadFile(prefsFile()); err == nil {
		json.Unmarshal(b, &p)
	}
	return p
}

func savePrefs(p prefs) {
	os.MkdirAll(app.DataDir(), 0o755)
	b, _ := json.Marshal(p)
	os.WriteFile(prefsFile(), b, 0o644)
}

type romChoice struct {
	Rom  string `json:"rom"`
	Lang string `json:"langue"`
}

func currentGame() romChoice {
	var c romChoice
	if b, err := os.ReadFile(filepath.Join(app.DataDir(), "jeu.json")); err == nil {
		json.Unmarshal(b, &c)
	}
	if c.Lang == "" {
		c.Lang = "fr"
	}
	return c
}

// coopBinary : le programme coop livré à côté de la fenêtre.
func coopBinary() (string, error) {
	name := "coop"
	if runtime.GOOS == "windows" {
		name = "coop.exe"
	}
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		for _, p := range []string{filepath.Join(filepath.Dir(exe), name), filepath.Join(filepath.Dir(exe), "fichiers", name)} {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", errors.New("programme coop introuvable : gardez Coop XY dans le dossier du kit, à côté du dossier « fichiers »")
}

// majInstallee : une mise à jour du jeu (1.5) est installée dans Azahar, qui la charge par-dessus la 1.0.
const majInstallee = "Une mise à jour de ce jeu est installée dans Azahar : Coop X/Y ne marche qu'avec la version 1.0. Désinstallez la mise à jour dans Azahar (clic droit sur le jeu), puis revenez ici."

// Etat renvoie l'état de l'installation et de la partie.
func (a *App) Etat() Etat {
	e := Etat{Version: app.AppVersion}
	az, azErr := azsetup.Find()
	if err := azErr; err != nil {
		e.AzaharErreur = err.Error()
	} else {
		e.AzaharTrouve = true
		e.RPC, e.Plugins, _ = az.Settings()
		e.PluginInstalle = az.PluginInstalled()
		if src, err := azsetup.PluginSource(); err == nil {
			e.PluginDispo = true
			e.PluginAJour = e.PluginInstalle && !pluginChanged(src, az)
		}
		for _, p := range az.RecentGames() {
			if c, err := romread.Inspect(p); err == nil && c.IsPokemonXY() {
				e.JeuxRecents = append(e.JeuxRecents, p)
			}
		}
	}
	e.AzaharOuvert = azsetup.Running()
	g := currentGame()
	e.Langue = g.Lang
	if g.Rom != "" {
		e.Jeu, e.JeuNom = g.Rom, filepath.Base(g.Rom)
		if c, err := romread.Inspect(g.Rom); err != nil {
			e.JeuProbleme = "fichier du jeu illisible : " + err.Error()
		} else if pb := c.Problem(); pb != "" {
			e.JeuProbleme = pb
			e.JeuReparable = c.Decrypted
		} else if azErr == nil && az.UpdateInstalled(c.ProgramID) {
			e.JeuProbleme = majInstallee
		}
	}
	pr := loadPrefs()
	e.Pseudo, e.Pret = pr.Pseudo, pr.Pret
	a.mu.Lock()
	e.CopieEnCours = a.copying
	e.EnCours = a.child != nil
	e.Mode, e.Lien = a.mode, a.link
	e.Journal = append([]string{}, a.journal...)
	e.Soul = a.soul
	e.Alerte, e.Refus, e.Relancer, e.Gel = a.alerte, a.refus, a.relancer, a.gel
	e.Connecte, e.Ami, e.JeuEtat, e.JeuMsg = a.reseau.Connecte, a.reseau.Ami, a.jeuEtat, a.jeuMsg
	e.Injoignable = a.child != nil && a.mode == "invite" && !a.reseau.Connecte && !a.debut.IsZero() && time.Since(a.debut) > 25*time.Second && !a.refus
	e.Perdu = a.child != nil && a.mode == "invite" && !a.reseau.Connecte && !a.perdu.IsZero() && time.Since(a.perdu) > 30*time.Second && !a.refus
	suivEnCours, suivPct, suivErreur := a.suivEnCours, a.suivPct, a.suivErreur
	a.mu.Unlock()
	e.SuiveurCache = app.FollowerHidden("")
	e.SuiveurMode = app.FollowerMode("")
	switch {
	case suivEnCours:
		e.Suiveurs, e.SuiveursPct = "encours", suivPct
	case g.Rom == "" || !e.AzaharTrouve || !battlemodel.Enabled():
	default:
		az, _ := azsetup.Find()
		in, err := battlemodel.Load(az.UserDir, g.Rom)
		switch {
		case in != nil:
			e.Suiveurs, e.SuiveursNb = "pret", len(in.Forms)
		case suivErreur != "":
			e.Suiveurs, e.SuiveursMsg = "erreur", suivErreur
		case errors.Is(err, battlemodel.ErrOutdated):
			e.Suiveurs = "absent" // version précédente : refaits d'eux-mêmes, comme une première fois
		case err != nil:
			e.Suiveurs, e.SuiveursMsg = "erreur", err.Error()
		default:
			e.Suiveurs = "absent"
		}
	}
	return e
}

// BasculerSuiveur cache ou montre le Pokémon qui suit, avant ou pendant une partie (même réglage que le
// menu Coop du jeu). Renvoie le nouvel état (vrai = caché).
// Trois réglages à tour de rôle : tous, le vôtre caché, aucun (rien à construire : plus fluide).
func (a *App) BasculerSuiveur() (bool, error) {
	mode := map[string]string{"tous": "cache", "cache": "aucun", "aucun": "tous"}[app.FollowerMode("")]
	hidden := mode != "tous"
	a.mu.Lock()
	running := a.stdin != nil
	a.mu.Unlock()
	if running { // coop enregistre, prévient le jeu et le pilote
		cmd := map[string]string{"tous": "/suiveur montrer", "cache": "/suiveur cacher", "aucun": "/suiveur aucun"}[mode]
		return hidden, a.Envoyer(cmd)
	}
	return hidden, app.SetFollowerMode("", mode)
}

var progressRE = regexp.MustCompile(`^@progression suiveurs (\d+)$`)

// PreparerSuiveurs fabrique en arrière-plan, depuis le jeu du joueur, les modèles de tous les Pokémon
// qui peuvent le suivre (coop suiveurs preparer). Avancement envoyé à la page : « suiveurs » (pourcentage),
// puis « suiveurs-fin » (erreur ou "", et le message de coop).
func (a *App) PreparerSuiveurs() error {
	bin, err := coopBinary()
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.suivEnCours {
		a.mu.Unlock()
		return nil
	}
	a.suivEnCours, a.suivPct, a.suivErreur = true, 0, ""
	a.mu.Unlock()
	cmd := proc.Command(bin, "suiveurs", "preparer")
	out, err := cmd.StdoutPipe()
	if err == nil {
		cmd.Stderr = cmd.Stdout
		err = cmd.Start()
	}
	if err != nil {
		a.mu.Lock()
		a.suivEnCours, a.suivErreur = false, err.Error()
		a.mu.Unlock()
		return err
	}
	go func() {
		var last string
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if m := progressRE.FindStringSubmatch(l); m != nil {
				var pc int
				fmt.Sscan(m[1], &pc)
				a.mu.Lock()
				a.suivPct = pc
				a.mu.Unlock()
				a.emit("suiveurs", pc)
			} else if l != "" {
				last = l
			}
		}
		werr := cmd.Wait()
		msg := ""
		if werr != nil {
			msg = last
			if i := strings.Index(msg, "erreur : "); i >= 0 {
				msg = msg[i+len("erreur : "):]
			}
			if msg == "" {
				msg = werr.Error()
			}
		}
		a.mu.Lock()
		a.suivEnCours, a.suivErreur = false, msg
		a.mu.Unlock()
		a.emit("suiveurs-fin", msg, last)
	}()
	return nil
}

func pluginChanged(src string, az azsetup.Azahar) bool {
	for _, t := range azsetup.PluginTitles {
		x, err1 := os.ReadFile(filepath.Join(src, t, "coop.3gx"))
		y, err2 := os.ReadFile(filepath.Join(az.SDMC, "luma", "plugins", t, "coop.3gx"))
		if err1 == nil && (err2 != nil || string(x) != string(y)) {
			return true
		}
	}
	return false
}

// CocherReglages coche le serveur RPC et le chargeur de plugins (Azahar fermé).
func (a *App) CocherReglages() error {
	az, err := azsetup.Find()
	if err != nil {
		return err
	}
	return az.EnableSettings()
}

// InstallerPlugin copie (ou met à jour) le plugin dans la carte SD d'Azahar.
func (a *App) InstallerPlugin() error {
	az, err := azsetup.Find()
	if err != nil {
		return err
	}
	src, err := azsetup.PluginSource()
	if err != nil {
		return err
	}
	_, err = az.InstallPlugin(src)
	return err
}

// ChoisirJeu ouvre le sélecteur de fichiers puis retient le jeu choisi.
func (a *App) ChoisirJeu(lang string) error {
	if a.pickFile == nil {
		return errors.New("sélecteur de fichiers indisponible")
	}
	p, err := a.pickFile()
	if err != nil || p == "" {
		return err
	}
	return a.UtiliserJeu(p, lang)
}

// UtiliserJeu vérifie le fichier puis y fait lire les noms et images par coop (coop lieux).
func (a *App) UtiliserJeu(path, lang string) error {
	c, err := romread.Inspect(path)
	if err != nil {
		return err
	}
	if !c.IsPokemonXY() {
		return errors.New("ce fichier n'est pas Pokémon X ou Y")
	}
	if !c.Decrypted {
		return errors.New(c.Problem())
	}
	if lang == "" {
		lang = "fr"
	}
	bin, err := coopBinary()
	if err != nil {
		return err
	}
	cmd := proc.Command(bin, "lieux", "-langue", lang, path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("lecture du jeu impossible : %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// CopieCorrigee écrit à côté du jeu une copie avec le bon marquage, puis la retient.
// Avancement envoyé à la page : « copie » (pourcentage), puis « copie-fin » (erreur ou "").
func (a *App) CopieCorrigee() error {
	g := currentGame()
	if g.Rom == "" {
		return errors.New("aucun jeu choisi")
	}
	a.mu.Lock()
	if a.copying {
		a.mu.Unlock()
		return errors.New("copie déjà en cours")
	}
	a.copying = true
	a.mu.Unlock()
	go func() {
		dst := romread.FixedName(g.Rom)
		last := -1
		err := romread.WriteFixedCopy(g.Rom, dst, func(done, total int64) {
			if pc := int(done * 100 / total); pc != last {
				last = pc
				a.emit("copie", pc)
			}
		})
		if err == nil {
			err = a.UtiliserJeu(dst, g.Lang)
		}
		a.mu.Lock()
		a.copying = false
		a.mu.Unlock()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		a.emit("copie-fin", msg, filepath.Base(dst))
	}()
	return nil
}

var linkRE = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// lienSansHTTPS : le lien recopié sans « https:// » (ou avec « http:// »).
var lienSansHTTPS = regexp.MustCompile(`(?:^|[^a-z0-9.-])(?:http://)?([a-z0-9][a-z0-9-]*\.trycloudflare\.com)\b`)

func (a *App) start(mode string, args []string, pseudo string) error {
	pseudo = strings.TrimSpace(pseudo)
	if pseudo == "" {
		return errors.New("choisissez un pseudo")
	}
	pr := loadPrefs()
	pr.Pseudo = pseudo
	savePrefs(pr)
	bin, err := coopBinary()
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.child != nil {
		return errors.New("une partie est déjà lancée")
	}
	cmd := proc.Command(bin, append(args, "-name", pseudo)...)
	cmd.Env = append(os.Environ(), "COOP_FENETRE=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		return err
	}
	a.child, a.stdin, a.mode, a.link, a.journal, a.soul, a.alerte, a.refus = cmd, in, mode, "", nil, nil, "", false
	a.debut, a.perdu, a.reseau, a.jeuEtat, a.jeuMsg = time.Now(), time.Time{}, etatReseau{}, "", ""
	a.done = make(chan struct{})
	go func() {
		jf := openJournalFile()
		if jf != nil {
			defer jf.Close()
		}
		written := 0
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			l := sc.Text()
			if jf != nil && written < journalFileMax && !strings.Contains(l, "@soullink ") {
				n, _ := fmt.Fprintf(jf, "%s %s\n", time.Now().Format("15:04:05"), strings.TrimRight(l, "\r"))
				written += n
			}
			a.line(l)
		}
	}()
	go func(done chan struct{}) {
		err := cmd.Wait()
		w.Close()
		a.mu.Lock()
		a.child, a.stdin, a.mode = nil, nil, ""
		a.mu.Unlock()
		close(done)
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		a.emit("fin", msg)
	}(a.done)
	return nil
}

func (a *App) line(l string) {
	l = strings.TrimRight(l, "\r")
	if strings.TrimSpace(l) == "" {
		return
	}
	if i := strings.Index(l, "@soullink "); i >= 0 {
		raw := json.RawMessage(l[i+len("@soullink "):])
		if json.Valid(raw) {
			a.mu.Lock()
			a.soul = raw
			a.mu.Unlock()
			a.emit("soullink", string(raw))
		}
		return
	}
	if i := strings.Index(l, "@relancer "); i >= 0 {
		a.mu.Lock()
		a.relancer = strings.TrimSpace(l[i+len("@relancer "):])
		a.mu.Unlock()
		a.emit("etat")
		return
	}
	if strings.Contains(l, "plugin connecté") { // jeu relancé : le tirage est chargé
		a.mu.Lock()
		was := a.relancer != ""
		a.relancer = ""
		a.mu.Unlock()
		if was {
			a.emit("etat")
		}
	}
	if i := strings.Index(l, "@etat "); i >= 0 { // réseau : connecté, ami présent
		var r etatReseau
		if json.Unmarshal([]byte(l[i+len("@etat "):]), &r) == nil {
			a.mu.Lock()
			switch {
			case r.Connecte:
				a.perdu = time.Time{}
				if a.refus { // partie pleine ou identité occupée, puis admis : le refus est passé
					a.refus, a.alerte = false, ""
				}
			case a.reseau.Connecte:
				a.perdu = time.Now()
			}
			a.reseau = r
			a.mu.Unlock()
			a.emit("etat")
		}
		return
	}
	if st, msg := jeuLigne(l); st != "" {
		a.mu.Lock()
		changed := st != a.jeuEtat || msg != a.jeuMsg
		a.jeuEtat, a.jeuMsg = st, msg
		a.mu.Unlock()
		if changed {
			a.emit("etat")
		}
	}
	if strings.Contains(l, "n'est pas la version 1.0") {
		a.mu.Lock()
		a.alerte = majInstallee
		a.mu.Unlock()
		a.emit("alerte", majInstallee)
	}
	if i := strings.Index(l, "@suiveur "); i >= 0 { // basculé depuis le menu Coop du jeu
		a.emit("suiveur", strings.TrimSpace(l[i+len("@suiveur "):]) == "1")
		return
	}
	if i := strings.Index(l, "@gel "); i >= 0 { // rapport de gel écrit tout seul par coop
		p := strings.TrimSpace(l[i+len("@gel "):])
		a.mu.Lock()
		a.gel = p
		a.mu.Unlock()
		a.emit("gel", p)
		return
	}
	for _, tag := range []string{"@alerte ", "@refus "} {
		if i := strings.Index(l, tag); i >= 0 {
			t := strings.TrimSpace(l[i+len(tag):])
			a.mu.Lock()
			a.alerte, a.refus = t, a.refus || tag == "@refus "
			a.mu.Unlock()
			a.emit("alerte", t)
			return
		}
	}
	note := ""
	if i := strings.Index(l, "@note "); i >= 0 { // message du mod, montré dans la fenêtre plutôt qu'en jeu
		note = strings.TrimSpace(l[i+len("@note "):])
		l = l[:i] + note
	}
	a.mu.Lock()
	a.journal = append(a.journal, l)
	if len(a.journal) > 500 {
		a.journal = a.journal[len(a.journal)-500:]
	}
	newLink := ""
	if a.link == "" && strings.Contains(l, "Lien à envoyer") {
		if m := linkRE.FindString(l); m != "" {
			a.link, newLink = m, m
		}
	}
	a.mu.Unlock()
	a.emit("journal", l)
	if note != "" {
		a.emit("note", note)
	}
	if newLink != "" {
		a.emit("lien", newLink)
	}
}

// Heberger lance la partie en hôte (lien Cloudflare à envoyer à l'ami).
func (a *App) Heberger(pseudo string) error { return a.start("hote", []string{"host"}, pseudo) }

// Rejoindre lance la partie avec le lien reçu.
func (a *App) Rejoindre(lien, pseudo string) error {
	lien, err := nettoyerLien(lien)
	if err != nil {
		return err
	}
	return a.start("invite", []string{"join", lien}, pseudo)
}

// nettoyerLien garde le lien de l'organisateur dans ce qui a été collé (un message entier passe), et
// refuse un lien coupé ou un texte qui n'en est pas un, avant de lancer quoi que ce soit.
func nettoyerLien(lien string) (string, error) {
	lien = strings.TrimSpace(lien)
	low := strings.ToLower(lien)
	switch {
	case lien == "":
		return "", errors.New("collez le lien reçu de l'organisateur")
	case linkRE.MatchString(low):
		return linkRE.FindString(low), nil
	case lienSansHTTPS.MatchString(low): // « http:// » ou rien devant : c'est bien le lien de l'organisateur
		m := lienSansHTTPS.FindStringSubmatch(low)
		return "https://" + m[1], nil
	case strings.Contains(low, "trycloud"):
		return "", errors.New("lien incomplet : recopiez tout le lien envoyé par l'organisateur (il finit par .trycloudflare.com)")
	case strings.ContainsAny(lien, " \t"):
		return "", errors.New("ce n'est pas un lien : collez le lien envoyé par l'organisateur (https://….trycloudflare.com)")
	}
	return lien, nil
}

// Envoyer envoie un message de discussion à l'ami (ou une commande « /… » de coop).
func (a *App) Envoyer(msg string) error {
	msg = strings.TrimSpace(strings.ReplaceAll(msg, "\n", " "))
	if msg == "" {
		return nil
	}
	a.mu.Lock()
	in := a.stdin
	a.mu.Unlock()
	if in == nil {
		return errors.New("aucune partie en cours")
	}
	_, err := io.WriteString(in, msg+"\n")
	return err
}

// CopierLien met le lien dans le presse-papiers.
func (a *App) CopierLien() error {
	a.mu.Lock()
	l := a.link
	a.mu.Unlock()
	if l == "" || a.setClip == nil {
		return errors.New("pas encore de lien")
	}
	return a.setClip(l)
}

// Arreter arrête la partie : coop se termine proprement en voyant son entrée fermée (tunnel compris).
func (a *App) Arreter() {
	a.mu.Lock()
	cmd, in, done := a.child, a.stdin, a.done
	a.mu.Unlock()
	if cmd == nil {
		return
	}
	in.Close()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		cmd.Process.Kill()
		<-done
	}
}

// RunOptions : réglages d'un nouveau run choisis dans la fenêtre.
type RunOptions struct {
	Doublons       bool   `json:"doublons"`       // clause doublons
	DonsAPart      bool   `json:"donsAPart"`      // dons dans un lien « Don » à part
	Aleatoire      string `json:"aleatoire"`      // "", "identique" ou "chacun" (vaut pour tout ce qui est tiré)
	Sauvages       bool   `json:"sauvages"`       // Pokémon sauvages tirés
	Especes        string `json:"especes"`        // "", "base" ou "stade"
	Legendes       bool   `json:"legendes"`       // légendaires possibles
	Dresseurs      bool   `json:"dresseurs"`      // Pokémon des dresseurs
	Starters       bool   `json:"starters"`       // starters, dons et Pokémon fixes
	StartersHasard bool   `json:"startersHasard"` // starters complètement au hasard (sinon formes de base à trois stades)
	CT             bool   `json:"ct"`             // attaques des CT
	Apprenants     string `json:"apprenants"`     // "", "apprenants" ou "apprenants-famille"
	Objets         bool   `json:"objets"`         // objets au sol et cachés
	Talents        string `json:"talents"`        // "", "talents" ou "talents-famille"
	Attaques       bool   `json:"attaques"`       // attaques apprises par niveau
	Fixes          string `json:"fixes"`          // légendaires fixes : "" au hasard, "inchanges", "legendaires"
	Megas          string `json:"megas"`          // méga des dresseurs : "" au hasard, "gardees", "echange"
	Paires         string `json:"paires"`         // règle des paires : "" libre, "avertissement", "strict"
}

// commandeRun : la commande « /soullink nouveau … » équivalente (options du randomiseur seulement avec
// des rencontres aléatoires).
func commandeRun(o RunOptions) string {
	w := []string{"/soullink", "nouveau"}
	if !o.Doublons {
		w = append(w, "sans-doublons")
	}
	if !o.DonsAPart {
		w = append(w, "dons-au-lieu")
	}
	switch o.Paires {
	case "avertissement":
		w = append(w, "paires-avertissement")
	case "strict":
		w = append(w, "paires-strictes")
	}
	if !o.Sauvages && !o.Dresseurs && !o.Starters && !o.CT && !o.Objets && o.Apprenants == "" && o.Talents == "" && !o.Attaques {
		return strings.Join(w, " ") // rien à tirer
	}
	switch o.Aleatoire {
	case "identique":
		w = append(w, "aleatoire")
	case "chacun":
		w = append(w, "aleatoire-chacun")
	default:
		return strings.Join(w, " ")
	}
	if !o.Sauvages {
		w = append(w, "sans-sauvages")
	}
	if o.Especes == "base" || o.Especes == "stade" {
		w = append(w, o.Especes)
	}
	for _, f := range []struct {
		on bool
		w  string
	}{{o.Legendes, "legendaires"}, {o.Dresseurs, "dresseurs"}, {o.Starters, "starters"}, {o.CT, "ct"}, {o.Objets, "objets"}} {
		if f.on {
			w = append(w, f.w)
		}
	}
	if o.Apprenants == "apprenants" || o.Apprenants == "apprenants-famille" {
		w = append(w, o.Apprenants)
	}
	if o.Talents == "talents" || o.Talents == "talents-famille" {
		w = append(w, o.Talents)
	}
	if o.Attaques {
		w = append(w, "attaques")
	}
	if o.Starters && o.StartersHasard {
		w = append(w, "starters-hasard")
	}
	if o.Starters && (o.Fixes == "inchanges" || o.Fixes == "legendaires") {
		w = append(w, "fixes-"+o.Fixes)
	}
	if o.Dresseurs && (o.Megas == "gardees" || o.Megas == "echange") {
		w = append(w, "megas-"+o.Megas)
	}
	return strings.Join(w, " ")
}

// NouveauRun crée un run Soul Link avec l'ami (les deux joueurs doivent être connectés).
func (a *App) NouveauRun(o RunOptions) error {
	if err := a.seulHote(); err != nil {
		return err
	}
	return a.Envoyer(commandeRun(o))
}

// seulHote : commencer ou reprendre un Soul Link est réservé à l'organisateur.
func (a *App) seulHote() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.mode == "invite" {
		return errors.New("seul l'organisateur commence un Soul Link et choisit le hasard")
	}
	return nil
}

// RencontreRatee note une rencontre ratée sur la carte où vous êtes.
func (a *App) RencontreRatee() error { return a.Envoyer("/soullink rate") }

// ReprendreRun reprend le Soul Link d'une session précédente (en pause au lancement).
func (a *App) ReprendreRun() error { return a.Envoyer("/soullink reprendre") }

// ArreterRun arrête le Soul Link en cours (pour les deux joueurs).
func (a *App) ArreterRun() error { return a.Envoyer("/soullink arreter") }

// ContinuerRun poursuit un run terminé.
func (a *App) ContinuerRun() error { return a.Envoyer("/soullink continuer") }

// ExporterRun enregistre le Soul Link (en cours, sinon le dernier) dans un fichier choisi.
func (a *App) ExporterRun() (bool, error) {
	if a.saveRun == nil {
		return false, errors.New("sélecteur de fichiers indisponible")
	}
	p, err := a.saveRun("Soul Link.json")
	if err != nil || p == "" {
		return false, err
	}
	return true, a.Envoyer("/soullink exporter " + p)
}

// ImporterRun reprend un Soul Link exporté : il redevient le run en cours pour tous les joueurs.
func (a *App) ImporterRun() (bool, error) {
	if err := a.seulHote(); err != nil {
		return false, err
	}
	if a.pickRun == nil {
		return false, errors.New("sélecteur de fichiers indisponible")
	}
	p, err := a.pickRun()
	if err != nil || p == "" {
		return false, err
	}
	return true, a.Envoyer("/soullink importer " + p)
}

// RetirerAleatoire remet le jeu normal (fichiers du randomiseur retirés du dossier d'Azahar).
func (a *App) RetirerAleatoire() (string, error) {
	bin, err := coopBinary()
	if err != nil {
		return "", err
	}
	cmd := proc.Command(bin, "randomiser", "retirer")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	a.mu.Lock()
	if a.child != nil {
		a.relancer = "Jeu normal rétabli. Fermez le jeu dans Azahar (« Emulation > Stop ») et relancez-le."
	}
	a.mu.Unlock()
	return strings.TrimSpace(string(out)), nil
}

// RelanceFaite efface le bandeau « relancez le jeu » (le joueur dit l'avoir fait).
func (a *App) RelanceFaite() {
	a.mu.Lock()
	a.relancer = ""
	a.mu.Unlock()
}

// ChoisirPseudo retient le pseudo (assistant de première configuration).
func (a *App) ChoisirPseudo(pseudo string) error {
	pseudo = strings.TrimSpace(pseudo)
	if pseudo == "" {
		return errors.New("choisissez un pseudo")
	}
	pr := loadPrefs()
	pr.Pseudo = pseudo
	savePrefs(pr)
	return nil
}

// TerminerConfig : fin de l'assistant ; les prochaines ouvertures arrivent sur le tableau de bord.
// Avec faux, l'assistant est proposé de nouveau.
func (a *App) TerminerConfig(pret bool) {
	pr := loadPrefs()
	pr.Pret = pret
	savePrefs(pr)
}

// Icones renvoie l'icône de chaque espèce demandée (image PNG en data:), lue dans le jeu du joueur.
// Rien ne sort de son ordinateur : la fenêtre les lit dans sa propre ROM, comme le plugin.
func (a *App) Icones(especes []int) map[int]string {
	rom := currentGame().Rom
	a.mu.Lock()
	src, have := a.icons, a.iconRom
	a.mu.Unlock()
	if rom == "" {
		return nil
	}
	if have != rom {
		s, err := gameimg.LoadIcons(rom)
		if err != nil {
			s = nil
		}
		src = s
		a.mu.Lock()
		a.icons, a.iconRom = s, rom
		a.mu.Unlock()
	}
	if !src.HasIcons() {
		return nil
	}
	out := map[int]string{}
	for _, sp := range especes {
		if sp <= 0 || sp > 721 {
			continue
		}
		if _, img := src.Icon(sp, 0, 0, false); img != nil {
			var b bytes.Buffer
			if png.Encode(&b, img) == nil {
				out[sp] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
			}
		}
	}
	return out
}

// Journal de coop gardé dans un fichier du dossier de données (journal-coop.txt), pour pouvoir l'envoyer
// après un problème : la fenêtre seule le perdait à la fermeture (plantage chez les amis le 02/12). La
// partie précédente reste dans journal-coop-avant.txt (après un plantage, on relance avant d'envoyer).
const journalFileMax = 20 << 20

func journalFilePath() string { return filepath.Join(app.DataDir(), "journal-coop.txt") }

func openJournalFile() *os.File {
	p := journalFilePath()
	if st, err := os.Stat(p); err == nil && st.Size() > 0 {
		os.Rename(p, filepath.Join(filepath.Dir(p), "journal-coop-avant.txt"))
	}
	f, err := os.Create(p)
	if err != nil {
		return nil
	}
	return f
}

// rapportsDir : dossier des traces et des rapports de gel de coop.
func rapportsDir() string { return filepath.Join(app.DataDir(), "rapports") }

// OuvrirRapports ouvre le dossier des rapports (à envoyer après un gel) et retire le bandeau.
func (a *App) OuvrirRapports() error {
	d := rapportsDir()
	os.MkdirAll(d, 0o755)
	a.mu.Lock()
	a.gel = ""
	a.mu.Unlock()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = proc.Command("explorer", d)
	case "darwin":
		cmd = proc.Command("open", d)
	default:
		cmd = proc.Command("xdg-open", d)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// FermerGel retire le bandeau du rapport de gel.
func (a *App) FermerGel() {
	a.mu.Lock()
	a.gel = ""
	a.mu.Unlock()
}
