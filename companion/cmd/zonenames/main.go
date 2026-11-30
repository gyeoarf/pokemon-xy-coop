// zonenames : lit le dump du joueur et écrit zones.json (numéro de zone -> nom du lieu dans sa langue)
// dans le dossier de données du compagnon. Aucun fichier du jeu n'est copié ni envoyé.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

func main() {
	lang := flag.String("langue", "fr", "langue du jeu : ja, en, fr, it, de, es, ko")
	out := flag.String("sortie", filepath.Join(app.DataDir(), "zones.json"), "fichier écrit")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage : zonenames [-langue fr] <votre dump Pokémon X ou Y déchiffré (.3ds)>")
		os.Exit(2)
	}
	r, err := romread.Open(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
	defer r.Close()
	names, err := r.ZoneNames(*lang)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(names, "", " ")
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		os.Exit(1)
	}
	fmt.Printf("%d lieux écrits dans %s\n", len(names), *out)
	if places, err := r.PlaceNames(*lang); err == nil {
		pb, _ := json.MarshalIndent(places, "", " ")
		pp := filepath.Join(filepath.Dir(*out), "places.json")
		if os.WriteFile(pp, pb, 0o644) == nil {
			fmt.Printf("%d noms de lieux de rencontre écrits dans %s\n", len(places), pp)
		}
	}
	if zp, err := r.ZonePlaces(); err == nil { // Soul Link : lieu de rencontre de chaque carte
		zb, _ := json.Marshal(zp)
		zpp := filepath.Join(filepath.Dir(*out), "zoneplaces.json")
		if os.WriteFile(zpp, zb, 0o644) == nil {
			fmt.Printf("%d cartes reliées à leur lieu de rencontre dans %s\n", len(zp), zpp)
		}
	}
}
