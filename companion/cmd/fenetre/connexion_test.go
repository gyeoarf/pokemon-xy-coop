//go:build !windows

package main

import (
	"testing"
	"time"
)

// Invité refusé (partie pleine) puis admis quand une place se libère : la fenêtre ne reste pas
// sur « Connexion refusée ». Invité connecté puis coupé longtemps : la fenêtre dit que le lien a
// peut-être changé.
func TestRefusPuisAdmisEtLienChange(t *testing.T) {
	a := NewApp()
	a.mode = "invite"
	a.line("12:00:01 @refus Partie pleine.")
	if !a.refus || a.alerte == "" {
		t.Fatal("refus non vu")
	}
	a.line(`12:00:11 @etat {"connecte":true,"ami":"Léa"}`)
	if a.refus || a.alerte != "" {
		t.Fatalf("refus resté après l'admission : %v %q", a.refus, a.alerte)
	}
	a.line(`12:05:00 @etat {"connecte":false,"ami":""}`)
	if a.perdu.IsZero() {
		t.Fatal("coupure non notée")
	}
	a.perdu = time.Now().Add(-31 * time.Second)
	a.mu.Lock()
	perdu := !a.reseau.Connecte && time.Since(a.perdu) > 30*time.Second
	a.mu.Unlock()
	if !perdu {
		t.Fatal("coupure longue non vue")
	}
	a.line(`12:06:00 @etat {"connecte":true,"ami":"Léa"}`)
	if !a.perdu.IsZero() {
		t.Fatal("coupure restée après le retour")
	}
}
