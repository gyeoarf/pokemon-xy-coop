package main

import "testing"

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
