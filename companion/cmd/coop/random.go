package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azsetup"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/randomizer"
)

// Randomiseur de coop : rencontres sauvages tirées avec une graine, fabriquées depuis le jeu du joueur
// et posées dans le dossier des mods d'Azahar (jamais distribuées).

func rememberedRom() (string, error) {
	b, err := os.ReadFile(romChoiceFile())
	if err != nil {
		return "", errors.New("jeu pas encore donné à coop : lancez « coop lieux <votre jeu .3ds> »")
	}
	var c romChoice
	if json.Unmarshal(b, &c) != nil || c.Rom == "" {
		return "", errors.New("jeu pas encore donné à coop : lancez « coop lieux <votre jeu .3ds> »")
	}
	return c.Rom, nil
}

func installRandom(seed uint64, opts string, algo int) (bool, error) {
	o, err := randomizer.ParseOptions(opts)
	if err != nil {
		return false, err
	}
	o.Algo = algo // version du tirage du run, gardée après une mise à jour
	rom, err := rememberedRom()
	if err != nil {
		return false, err
	}
	a, err := azsetup.Find()
	if err != nil {
		return false, err
	}
	changed, _, err := randomizer.Install(a.UserDir, rom, seed, o)
	return changed, err
}

// attachRandomizer : le Soul Link pose lui-même les rencontres d'un run « aleatoire ».
func attachRandomizer(p *app.Player) {
	p.Randomize = installRandom
	p.RandomInstalled = func() uint64 {
		rom, err := rememberedRom()
		if err != nil {
			return 0
		}
		a, err := azsetup.Find()
		if err != nil {
			return 0
		}
		s, _ := randomizer.Installed(a.UserDir, rom)
		return s
	}
	p.Unrandomize = func() (bool, error) {
		rom, err := rememberedRom()
		if err != nil {
			return false, err
		}
		a, err := azsetup.Find()
		if err != nil {
			return false, err
		}
		return randomizer.Remove(a.UserDir, rom)
	}
}

// cmdRandom : coop randomiser [<graine> [base|stade] [legendaires] [dresseurs] [starters] [ct] [objets] [apprenants|apprenants-famille] [talents|talents-famille] [attaques] | retirer].
func cmdRandom(args []string) error {
	rom, err := rememberedRom()
	if err != nil {
		return err
	}
	a, err := azsetup.Find()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
		if s, opts := randomizer.Installed(a.UserDir, rom); s != 0 {
			fmt.Printf("Tirage aléatoire en place (graine %d, options : %s). « coop randomiser retirer » pour revenir au jeu normal.\n", s, opts)
		} else {
			fmt.Println("Rencontres normales. « coop randomiser <graine> » pour les tirer au hasard.")
		}
		return nil
	case args[0] == "retirer":
		ok, err := randomizer.Remove(a.UserDir, rom)
		if err == nil && ok {
			fmt.Println("Rencontres normales rétablies : relancez le jeu dans Azahar.")
		} else if err == nil {
			fmt.Println("Rien à retirer.")
		}
		return err
	}
	seed, err := strconv.ParseUint(args[0], 10, 64)
	if err != nil || seed == 0 {
		return errors.New("graine attendue : un nombre entier non nul")
	}
	o, err := randomizer.ParseOptions(strings.Join(args[1:], " "))
	if err != nil {
		return err
	}
	changed, rep, err := randomizer.Install(a.UserDir, rom, seed, o)
	if err != nil {
		return err
	}
	if changed {
		fmt.Printf("%d zones, %d cases, %d Pokémon de dresseurs, %d starters et dons, %d CT, %d objets, %d listes de CT apprenables, %d fiches de talents, %d listes d'attaques tirés (graine %d). Fermez le jeu dans Azahar et relancez-le.\n", rep.Zones, rep.Slots, rep.Trainer, rep.Gifts, rep.TMs, rep.Items, rep.Learners, rep.Abilities, rep.Moves, seed)
	} else {
		fmt.Println("Ce tirage est déjà en place.")
	}
	return nil
}
