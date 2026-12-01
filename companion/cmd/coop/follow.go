package main

import (
	"encoding/binary"
	"errors"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azsetup"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/battlemodel"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/pilot"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// convertedFollowers ajoute à models les entrées des modèles de combat convertis (coop suiveurs
// preparer) et renvoie le modèle de chaque forme et la mémoire que chacun occupe ; nil s'ils ne sont
// pas préparés.
func convertedFollowers(models map[uint16][]byte) (map[uint32]uint16, map[uint16]int, error) {
	rom, err := rememberedRom()
	if err != nil {
		return nil, nil, err
	}
	a, err := azsetup.Find()
	if err != nil {
		return nil, nil, err
	}
	in, err := battlemodel.Load(a.UserDir, rom)
	if err != nil || in == nil {
		return nil, nil, err
	}
	entries, byForm, err := in.Entries(models[battlemodel.TemplateModel])
	if err != nil {
		return nil, nil, err
	}
	for m, e := range entries {
		models[m] = e
	}
	out := map[uint32]uint16{}
	for f, m := range byForm {
		out[pilot.FormKey(uint16(f.Species), uint8(f.Form))] = m
	}
	return out, in.Costs(), nil
}

// fieldModels lit dans le jeu du joueur la table des modèles de carte (a/0/2/2 : une entrée de 0x18
// octets par modèle, u16 du modèle en tête) et garde celles des Pokémon de carte (0x1000 à 0x10FF).
func fieldModels() (map[uint16][]byte, error) {
	rom, err := rememberedRom()
	if err != nil {
		return nil, err
	}
	r, err := romread.Open(rom)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	g, err := r.ReadFile("a/0/2/2")
	if err != nil {
		return nil, err
	}
	entries, err := romread.Garc(g)
	if err != nil {
		return nil, err
	}
	out := map[uint16][]byte{}
	for _, e := range entries {
		if len(e) != 0x18 {
			continue
		}
		if m := binary.LittleEndian.Uint16(e); m >= 0x1000 && m < 0x1100 {
			out[m] = append([]byte{}, e...)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("table des modèles de carte non reconnue")
	}
	return out, nil
}
