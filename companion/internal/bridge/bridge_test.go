package bridge

import "testing"

func TestFold(t *testing.T) {
	got := Fold("BOT Réseau : 12 ms aller-retour vers l'hôte, ça marche « très » bien…")
	want := "BOT Reseau : 12 ms aller-retour vers l'hote, ca marche \" tres \" bien..."
	if got != want {
		t.Fatalf("Fold = %q, attendu %q", got, want)
	}
}
