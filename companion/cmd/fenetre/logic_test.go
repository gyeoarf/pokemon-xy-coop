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

func TestNettoyerLien(t *testing.T) {
	ok := map[string]string{
		"https://abc-def.trycloudflare.com":                          "https://abc-def.trycloudflare.com",
		"  voici le lien : https://Abc-Def.trycloudflare.com merci ": "https://abc-def.trycloudflare.com",
		"192.168.1.20:47800":                                         "192.168.1.20:47800",
		"abc-def.trycloudflare.com":                                  "https://abc-def.trycloudflare.com",
		"http://abc-def.trycloudflare.com/":                          "https://abc-def.trycloudflare.com",
		"lien : abc-def.trycloudflare.com.":                          "https://abc-def.trycloudflare.com",
		"<https://abc-def.trycloudflare.com>":                        "https://abc-def.trycloudflare.com",
	}
	for in, want := range ok {
		if got, err := nettoyerLien(in); err != nil || got != want {
			t.Errorf("%q : %q %v, attendu %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "https://abc-def.trycloud", "abc-def.trycloudflare", "le lien de Léa"} {
		if _, err := nettoyerLien(in); err == nil {
			t.Errorf("%q accepté", in)
		}
	}
}

func TestEtatPartieLu(t *testing.T) {
	a := NewApp()
	a.line("12:00:01 en attente du jeu : pas de réponse du serveur RPC d'Azahar (option « Enable RPC server » cochée ? jeu lancé ?)")
	if a.jeuEtat != "attente" || !strings.Contains(a.jeuMsg, "Ouvrez Azahar") {
		t.Fatalf("Azahar muet : %q %q", a.jeuEtat, a.jeuMsg)
	}
	a.line("12:00:03 en attente du jeu : Pokémon X ou Y n'est pas lancé dans Azahar")
	if !strings.HasPrefix(a.jeuMsg, "Lancez votre") {
		t.Fatalf("jeu pas lancé : %q", a.jeuMsg)
	}
	a.line("12:00:05 jeu 0004000000055E00 trouvé dans Azahar (pilote abc)")
	if a.jeuEtat != "ok" || a.jeuMsg != "Pokémon Y trouvé dans Azahar." {
		t.Fatalf("jeu trouvé : %q %q", a.jeuEtat, a.jeuMsg)
	}
	a.line(`12:00:06 @etat {"connecte":true,"ami":"Léa"}`)
	if !a.reseau.Connecte || a.reseau.Ami != "Léa" {
		t.Fatalf("réseau : %+v", a.reseau)
	}
	for _, l := range a.journal {
		if strings.Contains(l, "@etat") {
			t.Fatal("@etat affiché dans le journal")
		}
	}
	a.line("12:00:07 plus de réponse du jeu dans Azahar")
	if a.jeuEtat != "attente" {
		t.Fatal("jeu fermé non vu")
	}
}

// Bandeau « relancez le jeu » : reste jusqu'au prochain lancement du jeu (plugin reconnecté) ou « C'est fait ».
func TestRelancerJusquAuLancement(t *testing.T) {
	a := NewApp()
	a.line("12:00:01 @relancer Tirage au hasard installé. Fermez le jeu dans Azahar et relancez-le.")
	if !strings.HasPrefix(a.relancer, "Tirage au hasard installé") {
		t.Fatalf("bandeau : %q", a.relancer)
	}
	a.line("12:00:02 plus de réponse du jeu dans Azahar")
	a.line("12:00:03 jeu 0004000000055D00 trouvé dans Azahar (pilote abc)")
	if a.relancer == "" {
		t.Fatal("bandeau effacé avant le lancement du plugin")
	}
	a.line("12:00:04 plugin connecté : protocole 9, titre 0004000000055D00 (X), version 0")
	if a.relancer != "" {
		t.Fatal("bandeau resté après le relancement du jeu")
	}
	a.line("12:00:05 @relancer Jeu normal rétabli.")
	a.RelanceFaite()
	if a.relancer != "" {
		t.Fatal("« C'est fait » sans effet")
	}
	for _, l := range a.journal {
		if strings.Contains(l, "@relancer") {
			t.Fatal("@relancer affiché dans le journal")
		}
	}
}

// Seul l'organisateur commence ou reprend un Soul Link.
func TestSoulLinkReserveALOrganisateur(t *testing.T) {
	a := NewApp()
	a.mode = "invite"
	if err := a.NouveauRun(RunOptions{}); err == nil || !strings.Contains(err.Error(), "organisateur") {
		t.Fatalf("invité : %v", err)
	}
	if _, err := a.ImporterRun(); err == nil || !strings.Contains(err.Error(), "organisateur") {
		t.Fatalf("invité, reprise : %v", err)
	}
}

// Messages du mod (« @note ») : dans le journal sans l'étiquette.
func TestNoteDansLeJournal(t *testing.T) {
	a := NewApp()
	a.line("12:00:01 @note Soul Link : 1re rencontre de Route 2, c'est elle qui compte")
	if len(a.journal) != 1 || a.journal[0] != "12:00:01 Soul Link : 1re rencontre de Route 2, c'est elle qui compte" {
		t.Fatalf("journal : %q", a.journal)
	}
}
