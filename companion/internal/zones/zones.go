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

var (
	places     []string
	zonePlaces = map[uint16]uint16{}
)

// LoadPlaces lit places.json (noms des lieux de rencontre, par indice) et zoneplaces.json (zone ->
// indice du lieu), écrits par « coop lieux ». Renvoie le nombre de zones reliées à un lieu.
func LoadPlaces(placesPath, zonePlacesPath string) (int, error) {
	var ps []string
	if b, err := os.ReadFile(placesPath); err == nil {
		json.Unmarshal(b, &ps)
	}
	b, err := os.ReadFile(zonePlacesPath)
	if err != nil {
		mu.Lock()
		places = ps
		mu.Unlock()
		return 0, err
	}
	var m map[string]uint16
	if err := json.Unmarshal(b, &m); err != nil {
		return 0, err
	}
	mu.Lock()
	defer mu.Unlock()
	places = ps
	for k, v := range m {
		if n, err := strconv.ParseUint(k, 10, 16); err == nil {
			zonePlaces[uint16(n)] = v
		}
	}
	return len(zonePlaces), nil
}

// Place : nom d'un lieu de rencontre (champ « met » d'un Pokémon), ou « lieu N ».
func Place(idx uint16) string {
	mu.RLock()
	defer mu.RUnlock()
	if int(idx) < len(places) && places[idx] != "" {
		return places[idx]
	}
	return fmt.Sprintf("lieu %d", idx)
}

// PlaceOfZone : lieu de rencontre de la carte zone (faux si zoneplaces.json manque).
func PlaceOfZone(zone uint16) (uint16, bool) {
	mu.RLock()
	defer mu.RUnlock()
	p, ok := zonePlaces[zone]
	return p, ok
}

// SetForTest remplace les tables (tests).
func SetForTest(zoneNames map[uint16]string, placeNames []string, zp map[uint16]uint16) {
	mu.Lock()
	defer mu.Unlock()
	names, places, zonePlaces = zoneNames, placeNames, zp
	if names == nil {
		names = map[uint16]string{}
	}
	if zonePlaces == nil {
		zonePlaces = map[uint16]uint16{}
	}
}
