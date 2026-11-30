// Package gametext : noms des attaques, talents, objets, espèces et natures, lus une fois dans le jeu du
// joueur (« coop lieux » écrit names.json dans le dossier de données ; rien n'est distribué). Sans ce
// fichier, ou pour un nom absent, on affiche un numéro.
package gametext

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

var (
	mu    sync.RWMutex
	lists = map[string][]string{}
)

// Load lit names.json ({"attaques":[...], "talents":[...], ...}). Renvoie le nombre de listes.
func Load(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var m map[string][]string
	if err := json.Unmarshal(b, &m); err != nil {
		return 0, err
	}
	Set(m)
	return len(m), nil
}

// Set remplace les listes (tests, ou après une nouvelle lecture du jeu).
func Set(m map[string][]string) {
	mu.Lock()
	defer mu.Unlock()
	lists = m
	if lists == nil {
		lists = map[string][]string{}
	}
}

func get(key string, id int) (string, bool) {
	mu.RLock()
	defer mu.RUnlock()
	l := lists[key]
	if id >= 0 && id < len(l) && l[id] != "" {
		return l[id], true
	}
	return "", false
}

func Move(id uint16) string {
	if s, ok := get("attaques", int(id)); ok {
		return s
	}
	return fmt.Sprintf("attaque %d", id)
}

func Ability(id uint16) string {
	if s, ok := get("talents", int(id)); ok {
		return s
	}
	return fmt.Sprintf("talent %d", id)
}

func Item(id uint16) string {
	if id == 0 {
		return "-"
	}
	if s, ok := get("objets", int(id)); ok {
		return s
	}
	return fmt.Sprintf("objet %d", id)
}

func Species(id uint16) string {
	if s, ok := get("especes", int(id)); ok {
		return s
	}
	return fmt.Sprintf("n° %d", id)
}

// Nature : nom dans la langue du jeu, sinon fallback (table française du compagnon).
func Nature(id uint8, fallback string) string {
	if s, ok := get("natures", int(id)); ok {
		return s
	}
	return fallback
}
