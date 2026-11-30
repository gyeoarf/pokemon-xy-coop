package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gameimg"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Noms des lieux : lus une seule fois dans le jeu du joueur (son propre fichier .3ds, sur sa machine),
// écrits dans le dossier de données (zones.json, places.json, zoneplaces.json, names.json). Rien n'est copié ni envoyé.

func zonesFile() string { return filepath.Join(app.DataDir(), "zones.json") }

// cleanPath : chemin glissé dans la fenêtre (guillemets, espaces échappés par le Terminal du Mac).
func cleanPath(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	if !strings.Contains(s, `\\`) && strings.Contains(s, `\ `) {
		s = strings.ReplaceAll(s, `\ `, " ")
	}
	for _, c := range []string{"(", ")", "&", "'", "[", "]"} {
		s = strings.ReplaceAll(s, `\`+c, c)
	}
	return s
}

func writePlaceNames(rom, lang string) (int, error) {
	r, err := romread.Open(rom)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	names, err := r.ZoneNames(lang)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(app.DataDir(), 0o755); err != nil {
		return 0, err
	}
	b, _ := json.MarshalIndent(names, "", " ")
	if err := os.WriteFile(zonesFile(), b, 0o644); err != nil {
		return 0, err
	}
	if places, err := r.PlaceNames(lang); err == nil {
		pb, _ := json.MarshalIndent(places, "", " ")
		os.WriteFile(filepath.Join(app.DataDir(), "places.json"), pb, 0o644)
	}
	if zp, err := r.ZonePlaces(); err == nil { // Soul Link : rencontre ratée notée au lieu de la carte
		zb, _ := json.Marshal(zp)
		os.WriteFile(filepath.Join(app.DataDir(), "zoneplaces.json"), zb, 0o644)
	}
	if gn, err := r.GameNames(lang); err == nil { // attaques, talents, objets... (écran d'équipe de l'ami)
		gn[namesVersionKey] = []string{namesVersion}
		nb, _ := json.Marshal(gn)
		os.WriteFile(filepath.Join(app.DataDir(), "names.json"), nb, 0o644)
	}
	// Chemin du jeu gardé sur cet ordinateur seulement : une version suivante qui a besoin d'autres
	// tables les relit toute seule, sans redemander le fichier.
	jb, _ := json.Marshal(romChoice{Rom: rom, Lang: lang})
	os.WriteFile(romChoiceFile(), jb, 0o644)
	return len(names), nil
}

type romChoice struct {
	Rom  string `json:"rom"`
	Lang string `json:"langue"`
}

func romChoiceFile() string { return filepath.Join(app.DataDir(), "jeu.json") }

// Version des tables de names.json : à augmenter quand les fichiers lus changent, pour que coop les
// relise tout seul. 2 = 0.8.1 (espèces 80 et natures 47, vérifiés en jeu ; la 0.8 lisait 98 et 51).
const namesVersionKey, namesVersion = "_version", "2"

func namesCurrent() bool {
	b, err := os.ReadFile(filepath.Join(app.DataDir(), "names.json"))
	if err != nil {
		return false
	}
	var m map[string][]string
	if json.Unmarshal(b, &m) != nil {
		return false
	}
	v := m[namesVersionKey]
	return len(v) == 1 && v[0] == namesVersion
}

func placeFilesPresent() bool {
	_, e1 := os.Stat(zonesFile())
	_, e2 := os.Stat(filepath.Join(app.DataDir(), "zoneplaces.json")) // ajouté en 0.7 (Soul Link)
	return e1 == nil && e2 == nil && namesCurrent()                   // names.json : 0.8 (écran d'équipe)
}

// refreshFromRemembered relit les tables dans le jeu déjà donné une fois (jeu.json), sans rien demander.
func refreshFromRemembered() bool {
	b, err := os.ReadFile(romChoiceFile())
	if err != nil {
		return false
	}
	var c romChoice
	if json.Unmarshal(b, &c) != nil || c.Rom == "" {
		return false
	}
	if c.Lang == "" {
		c.Lang = "fr"
	}
	n, err := writePlaceNames(c.Rom, c.Lang)
	if err != nil {
		return false
	}
	fmt.Printf("Noms des lieux relus dans votre jeu (%d lieux).\n", n)
	return true
}

var placeNamesAsked bool // déjà demandé dans ce lancement (menu), ne pas redemander

// ensurePlaceNames : avant coop host / coop join. Tables complètes : rien. Sinon, relecture du jeu déjà
// donné ; sinon question dans la fenêtre si c'est un terminal ; sinon simple conseil.
func ensurePlaceNames(canAsk bool) {
	if placeNamesAsked || placeFilesPresent() || refreshFromRemembered() {
		return
	}
	if canAsk {
		in := bufio.NewReader(os.Stdin)
		askPlaceNames(func(q string) string {
			fmt.Print(q)
			s, _ := in.ReadString('\n')
			return strings.TrimSpace(s)
		})
		return
	}
	fmt.Println("Noms des lieux absents ou incomplets : lancez une fois « coop lieux <votre jeu .3ds> » (Soul Link : rencontre ratée).")
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// askPlaceNames : au premier lancement, propose de lire les noms des lieux dans le jeu du joueur.
func askPlaceNames(ask func(string) string) {
	placeNamesAsked = true
	if placeFilesPresent() || refreshFromRemembered() {
		return
	}
	fmt.Println()
	fmt.Println("Une seule fois : coop lit dans VOTRE jeu les noms des lieux et les images de l'écran")
	fmt.Println("d'équipe, pour afficher ceux de votre ami comme dans le jeu. Rien n'est copié ni envoyé.")
	fmt.Println("Le fichier à donner est celui que vous ouvrez dans Azahar (Pokémon X ou Y, .3ds ou .cci) :")
	fmt.Println("glissez-le depuis le Finder ou l'Explorateur dans cette fenêtre, puis Entrée.")
	guess := guessGame(ask)
	for {
		p := guess
		guess = ""
		if p == "" {
			p = cleanPath(ask("Fichier du jeu (ou Entrée seule pour passer) : "))
		}
		if p == "" {
			fmt.Println("Passé : les lieux s'afficheront « zone N ». Vous pourrez le faire au prochain lancement.")
			return
		}
		if !checkGame(p, ask) {
			continue
		}
		lang := strings.ToLower(ask("Langue de votre partie (fr, en, de, it, es) [fr] : "))
		if lang == "" {
			lang = "fr"
		}
		n, err := writePlaceNames(p, lang)
		if err == nil {
			fmt.Printf("%d lieux trouvés.\n", n)
			return
		}
		fmt.Println("Impossible de lire ce fichier :", err)
	}
}

// checkGame dit si Azahar acceptera ce jeu et, s'il est seulement mal marqué, propose d'en écrire
// une copie corrigée. Faux si le fichier ne peut pas servir (pas un jeu 3DS, contenu chiffré).
func checkGame(path string, ask func(string) string) bool {
	c, err := romread.Inspect(path)
	if err != nil {
		fmt.Println("Impossible de lire ce fichier :", err)
		return false
	}
	pb := c.Problem()
	if pb == "" {
		return true
	}
	fmt.Println("Attention :", pb)
	if !c.Decrypted {
		return false
	}
	dst := romread.FixedName(path)
	if _, err := os.Stat(dst); err == nil {
		fmt.Printf("La copie corrigée existe déjà : %s. Ouvrez-la dans Azahar à la place de l'originale.\n", dst)
		return true
	}
	st, _ := os.Stat(path)
	q := fmt.Sprintf("Écrire la copie corrigée « %s » (%.1f Go, votre fichier n'est pas modifié) ? (o/N) : ", filepath.Base(dst), float64(st.Size())/1e9)
	if r := strings.ToLower(ask(q)); r != "o" && r != "oui" && r != "y" {
		fmt.Println("Pas de copie : si Azahar refuse le jeu, relancez coop ou lancez « coop verifier-jeu <fichier> ».")
		return true // le contenu est lisible : les noms des lieux peuvent être lus quand même
	}
	last := -1
	err = romread.WriteFixedCopy(path, dst, func(done, total int64) {
		if pc := int(done * 100 / total); pc/10 != last/10 {
			last = pc
			fmt.Printf("  %d %%\n", pc)
		}
	})
	if err != nil {
		fmt.Println("Copie impossible :", err)
		return true
	}
	fmt.Printf("Copie écrite : %s\nDans Azahar, ouvrez désormais ce fichier-là (File > Load File, ou glissez-le dans la fenêtre).\n", dst)
	return true
}

// coop verifier-jeu <jeu.3ds> : dit si Azahar acceptera ce jeu, propose la copie corrigée sinon.
func cmdCheckGame(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage : coop verifier-jeu <votre Pokémon X ou Y (.3ds)>")
	}
	p := cleanPath(args[0])
	in := bufio.NewReader(os.Stdin)
	if checkGame(p, func(q string) string {
		fmt.Print(q)
		s, _ := in.ReadString('\n')
		return strings.TrimSpace(s)
	}) {
		if c, _ := romread.Inspect(p); c.Problem() == "" {
			fmt.Println("Ce jeu convient : Azahar peut le lancer.")
		}
		return nil
	}
	return fmt.Errorf("ce fichier ne peut pas servir")
}

// coop lieux [-langue fr] <dump.3ds>
func cmdPlaceNames(args []string) error {
	fs := flag.NewFlagSet("lieux", flag.ExitOnError)
	lang := fs.String("langue", "fr", "langue du jeu : ja, en, fr, it, de, es, ko")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage : coop lieux [-langue fr] <votre Pokémon X ou Y déchiffré (.3ds)>")
	}
	n, err := writePlaceNames(cleanPath(fs.Arg(0)), *lang)
	if err != nil {
		return err
	}
	fmt.Printf("%d lieux écrits dans %s\n", n, zonesFile())
	return nil
}

// attachGameImages lit dans le jeu retenu (jeu.json) les icônes et images de l'écran d'équipe, pour le
// plugin. Sans jeu retenu ou en cas d'échec, le plugin garde son dessin de repli.
func attachGameImages(p *app.Player) {
	b, err := os.ReadFile(romChoiceFile())
	if err != nil {
		return
	}
	var c romChoice
	if json.Unmarshal(b, &c) != nil || c.Rom == "" {
		return
	}
	if c.Lang == "" {
		c.Lang = "fr"
	}
	src, err := gameimg.Load(c.Rom, c.Lang)
	if err != nil {
		fmt.Println("Images du jeu incomplètes :", err)
	}
	if src == nil {
		return
	}
	if src.HasIcons() {
		p.Icon = func(m proto.TeamMon) (string, *image.NRGBA) {
			n, img := src.Icon(int(m.Species), int(m.Form), int(m.Gender), m.Egg)
			return fmt.Sprintf("icon:%d", n), img
		}
	}
	p.UI = src.UI
	if src.Font != nil || src.OutlineFont != nil {
		p.Text = src.Text
	}
	fmt.Printf("Images du jeu lues dans votre fichier (%s).\n", src)
}
