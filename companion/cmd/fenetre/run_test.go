package main

import (
	"strings"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/randomizer"
)

func TestCommandeRun(t *testing.T) {
	if c := commandeRun(RunOptions{Doublons: true, DonsAPart: true, Dresseurs: true}); c != "/soullink nouveau" {
		t.Fatalf("sans aléatoire, options du randomiseur ignorées : %q", c)
	}
	c := commandeRun(RunOptions{Aleatoire: "chacun", Sauvages: true, Especes: "stade", Legendes: true, Dresseurs: true, Starters: true, CT: true, Objets: true, Apprenants: "apprenants-famille", Talents: "talents-famille", Attaques: true})
	want := "/soullink nouveau sans-doublons dons-au-lieu aleatoire-chacun stade legendaires dresseurs starters ct objets apprenants-famille talents-famille attaques"
	if c != want {
		t.Fatalf("%q", c)
	}
	if c := commandeRun(RunOptions{Aleatoire: "identique"}); c != "/soullink nouveau sans-doublons dons-au-lieu" {
		t.Fatalf("rien de coché : %q", c)
	}
	if c := commandeRun(RunOptions{Aleatoire: "identique", Dresseurs: true}); c != "/soullink nouveau sans-doublons dons-au-lieu aleatoire sans-sauvages dresseurs" {
		t.Fatalf("dresseurs seuls : %q", c)
	}
	// Chaque mot du randomiseur doit être compris par coop.
	rand := strings.Join(strings.Fields(c)[5:], " ")
	if o, err := randomizer.ParseOptions(rand); err != nil || o.Learners != "apprenants-famille" || !o.Items || o.Abilities != "talents-famille" || !o.Moves {
		t.Fatalf("%v %+v", err, o)
	}
}
