package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Noms des lieux : lus une seule fois dans le jeu du joueur (son propre fichier .3ds, sur sa machine),
// écrits dans le dossier de données (zones.json, places.json, zoneplaces.json). Rien n'est copié ni envoyé.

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
	return len(names), nil
}

// askPlaceNames : au premier lancement, propose de lire les noms des lieux dans le jeu du joueur.
func askPlaceNames(ask func(string) string) {
	_, e1 := os.Stat(zonesFile())
	_, e2 := os.Stat(filepath.Join(app.DataDir(), "zoneplaces.json")) // ajouté en 0.7 (Soul Link)
	if e1 == nil && e2 == nil {
		return
	}
	fmt.Println()
	fmt.Println("Une seule fois : pour afficher le nom du lieu où est votre ami, coop lit les noms dans")
	fmt.Println("VOTRE fichier du jeu (le .3ds ouvert dans Azahar). Rien n'est copié ni envoyé.")
	for {
		p := cleanPath(ask("Glissez ici votre fichier Pokémon X ou Y (.3ds) puis Entrée, ou Entrée seule pour passer : "))
		if p == "" {
			fmt.Println("Passé : les lieux s'afficheront « zone N ». Vous pourrez le faire au prochain lancement.")
			return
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
