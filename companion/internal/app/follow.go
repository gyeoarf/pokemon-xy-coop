package app

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Pokémon qui suit caché par le joueur (l'organisateur, 01/12 : « il faut juste une option pour cacher son
// Pokémon »). Réglage gardé d'une partie à l'autre dans le dossier de données, basculé depuis le menu
// Coop du jeu (Select), la fenêtre Coop XY ou « /suiveur cacher|montrer ». Il n'est vu que chez le joueur :
// le jeu de l'ami ne montre pas ce suiveur.

const followFile = "suiveur.json"

type followPref struct {
	Hidden bool `json:"cache"`
}

// FollowerHidden : le joueur a caché son Pokémon qui suit (dossier de données dir, DataDir() si vide).
func FollowerHidden(dir string) bool {
	if dir == "" {
		dir = DataDir()
	}
	var f followPref
	b, err := os.ReadFile(filepath.Join(dir, followFile))
	if err == nil {
		json.Unmarshal(b, &f)
	}
	return f.Hidden
}

// SetFollowerHidden enregistre le réglage.
func SetFollowerHidden(dir string, hidden bool) error {
	if dir == "" {
		dir = DataDir()
	}
	b, _ := json.Marshal(followPref{Hidden: hidden})
	return os.WriteFile(filepath.Join(dir, followFile), b, 0o644)
}

func followLine(hidden bool) string {
	if hidden {
		return "FOLLOW 0"
	}
	return "FOLLOW 1"
}

// setFollower cache ou montre le Pokémon qui suit : enregistré, envoyé au pilote, annoncé en jeu.
func (p *Player) setFollower(hidden bool) string {
	if err := SetFollowerHidden(p.Dir, hidden); err != nil {
		p.Log.Printf("Pokémon qui suit : réglage non enregistré : %v", err)
	}
	if p.br != nil {
		p.br.Send(followLine(hidden))
	}
	if p.Window {
		v := "0"
		if hidden {
			v = "1"
		}
		p.Log.Printf("@suiveur %s", v)
	}
	msg := "Pokémon qui suit : de retour"
	if hidden {
		msg = "Pokémon qui suit : caché"
	}
	p.notify(msg)
	return msg + "."
}
