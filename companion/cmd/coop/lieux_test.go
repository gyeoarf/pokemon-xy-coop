package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
)

func TestCleanPath(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\Jeux\Pokemon X.3ds"`:                `C:\Jeux\Pokemon X.3ds`,
		`/Users/a/ROMs/Pokemon\ X\ \(EUR\).3ds `: `/Users/a/ROMs/Pokemon X (EUR).3ds`,
		`'/Users/a/Pokémon Y.3ds'`:               `/Users/a/Pokémon Y.3ds`,
	} {
		if got := cleanPath(in); got != want {
			t.Errorf("cleanPath(%q) = %q, attendu %q", in, got, want)
		}
	}
}

// Sans terminal et sans jeu retenu, coop host/join ne bloque pas : simple conseil.
func TestEnsurePlaceNamesNonInteractive(t *testing.T) {
	t.Setenv("COOP_DATA_DIR", t.TempDir())
	placeNamesAsked = false
	if placeFilesPresent() || refreshFromRemembered() {
		t.Fatal("dossier vide : rien ne devrait être présent")
	}
	ensurePlaceNames(false) // ne doit rien demander
	os.WriteFile(romChoiceFile(), []byte(`{"rom":"/nulle/part.3ds","langue":"fr"}`), 0o644)
	if refreshFromRemembered() {
		t.Fatal("jeu retenu introuvable : la relecture doit échouer sans planter")
	}
}

// names.json de la 0.8 (sans version : espèces et natures lues au mauvais numéro) doit être relu.
func TestNamesVersion(t *testing.T) {
	t.Setenv("COOP_DATA_DIR", t.TempDir())
	p := filepath.Join(app.DataDir(), "names.json")
	os.WriteFile(p, []byte(`{"attaques":["-","Ecras'Face"]}`), 0o644)
	if namesCurrent() {
		t.Fatal("names.json de la 0.8 pris pour à jour")
	}
	os.WriteFile(p, []byte(`{"attaques":["-"],"_version":["`+namesVersion+`"]}`), 0o644)
	if !namesCurrent() {
		t.Fatal("names.json à jour non reconnu")
	}
}
