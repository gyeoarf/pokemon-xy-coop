// Package zones : nom lisible d'une zone (carte) de Pokémon X/Y à partir de son identifiant.
//
// La table est saisie à la main au fil des vérifications en jeu (aucune donnée extraite du jeu).
// Une zone inconnue s'affiche « zone N » ; compléter la table quand on la traverse.
package zones

import "fmt"

var names = map[uint16]string{
	0:   "Bourg Croquis",
	2:   "Bourg Croquis (maison)",
	8:   "Quenelles",
	258: "Route 1",
}

// Name renvoie le nom de la zone, ou « zone N » si elle n'est pas encore dans la table.
func Name(id uint16) string {
	if n, ok := names[id]; ok {
		return n
	}
	return fmt.Sprintf("zone %d", id)
}
