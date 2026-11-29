// Package zones : nom lisible d'une zone (carte) de Pokémon X/Y à partir de son numéro.
//
// Les noms viennent du jeu du joueur lui-même : la commande « zonenames <dump> » écrit zones.json
// dans le dossier de données du compagnon (rien n'est distribué). Sans ce fichier, une zone
// s'affiche « zone N ».
package zones

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync"
)

var (
	mu    sync.RWMutex
	names = map[uint16]string{}
)

// Load lit zones.json ({"0":"Bourg Croquis", ...}). Renvoie le nombre de lieux chargés.
func Load(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		return 0, err
	}
	mu.Lock()
	defer mu.Unlock()
	for k, v := range m {
		if n, err := strconv.ParseUint(k, 10, 16); err == nil && v != "" {
			names[uint16(n)] = v
		}
	}
	return len(names), nil
}

// Name renvoie le nom de la zone, ou « zone N » si elle est inconnue.
func Name(id uint16) string {
	mu.RLock()
	defer mu.RUnlock()
	if n, ok := names[id]; ok {
		return n
	}
	return fmt.Sprintf("zone %d", id)
}
