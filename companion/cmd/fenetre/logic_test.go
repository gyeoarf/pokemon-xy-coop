//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Partie lancée par la fenêtre : un faux coop (script) écrit le lien, répète les messages reçus et
// s'arrête quand la fenêtre ferme son entrée, comme coop avec COOP_FENETRE=1.
func TestPartieDepuisLaFenetre(t *testing.T) {
	d := t.TempDir()
	t.Setenv("COOP_DATA_DIR", filepath.Join(d, "donnees"))
	t.Setenv("COOP_AZAHAR_DIR", filepath.Join(d, "azahar"))
	for _, v := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(v, filepath.Join(d, "vide"))
	}
	script := `#!/bin/sh
[ "$COOP_FENETRE" = 1 ] || exit 3
echo "serveur prêt"
echo "  ===> Lien à envoyer à votre ami :  https://abc-def.trycloudflare.com"
while read l; do echo "moi : $l" >&2; done
echo "fenêtre fermée : arrêt"
`
	if err := os.WriteFile(filepath.Join(d, "coop"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))

	a := NewApp()
	var mu sync.Mutex
	got := map[string][]string{}
	a.emit = func(ev string, data ...any) {
		mu.Lock()
		defer mu.Unlock()
		for _, x := range data {
			if s, ok := x.(string); ok {
				got[ev] = append(got[ev], s)
			}
		}
	}
	var clip string
	a.setClip = func(s string) error { clip = s; return nil }
	if err := a.Heberger(" "); err == nil {
		t.Fatal("pseudo vide accepté")
	}
	if err := a.Heberger("Lea"); err != nil {
		t.Fatal(err)
	}
	if err := a.Heberger("Lea"); err == nil {
		t.Fatal("deux parties en même temps")
	}
	wait := func(ev, want string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			mu.Lock()
			s := strings.Join(got[ev], "\n")
			mu.Unlock()
			if strings.Contains(s, want) {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("%s : %q attendu, reçu %q", ev, want, got[ev])
	}
	wait("lien", "https://abc-def.trycloudflare.com")
	if e := a.Etat(); !e.EnCours || e.Lien != "https://abc-def.trycloudflare.com" || e.Pseudo != "Lea" || e.AzaharTrouve {
		t.Fatalf("état : %+v", e)
	}
	if err := a.CopierLien(); err != nil || clip != "https://abc-def.trycloudflare.com" {
		t.Fatalf("presse-papiers : %q %v", clip, err)
	}
	a.Envoyer("salut\nTom")
	wait("journal", "moi : salut Tom")
	a.Arreter()
	wait("journal", "fenêtre fermée : arrêt")
	wait("fin", "")
	if a.Etat().EnCours {
		t.Fatal("partie toujours en cours")
	}
	if err := a.Envoyer("x"); err == nil {
		t.Fatal("message accepté sans partie")
	}
}
