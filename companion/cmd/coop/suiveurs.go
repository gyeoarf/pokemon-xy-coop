package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azsetup"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/battlemodel"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// cmdFollowers : modèles des Pokémon qui suivent, convertis depuis les modèles de combat du jeu du joueur.
//
//	coop suiveurs                 état
//	coop suiveurs preparer [réduction]  convertit (textures réduites de 2 par défaut, ou 1, 4), toutes les formes (lignes « @progression suiveurs <fait> <total> »)
//	coop suiveurs retirer         retire ce qui a été posé
//	coop suiveurs essai <espèce> [forme] [réduction] [corps]   tailles, SHA-256 et poids des textures, rien d'écrit
func cmdFollowers(args []string) error {
	rom, err := rememberedRom()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "essai" {
		return followerTrial(rom, args[1:])
	}
	a, err := azsetup.Find()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
		in, err := battlemodel.Load(a.UserDir, rom)
		switch {
		case err != nil:
			fmt.Println(err)
		case in == nil:
			fmt.Println("Modèles des Pokémon qui suivent pas encore préparés : « coop suiveurs preparer ».")
		default:
			fmt.Printf("%d Pokémon peuvent vous suivre (textures réduites de %d).\n", len(in.Forms), in.Shrink)
			if !battlemodel.Enabled() {
				fmt.Println("Coupés par COOP_SUIVEURS_CONVERTIS=0.")
			}
		}
		return nil
	case args[0] == "retirer":
		ok, err := battlemodel.Remove(a.UserDir, rom)
		if err == nil && ok {
			fmt.Println("Modèles des Pokémon qui suivent retirés : relancez le jeu dans Azahar.")
		} else if err == nil {
			fmt.Println("Rien à retirer.")
		}
		return err
	case args[0] == "preparer":
		t0 := time.Now()
		last := ""
		shrink := battlemodel.DefaultShrink
		if len(args) > 1 {
			if shrink, err = strconv.Atoi(args[1]); err != nil {
				return errors.New("réduction des textures : 1, 2 ou 4")
			}
		}
		changed, n, err := battlemodel.Install(a.UserDir, rom, shrink, func(step string, done, total int) {
			pct := 0
			if total > 0 {
				pct = done * 100 / total
			}
			// Index : 0 à 10 %, conversion : 10 à 95 %, écriture : 95 à 100 %.
			switch step {
			case "index":
				pct = pct / 10
			case "conversion":
				pct = 10 + pct*85/100
			default:
				pct = 95 + pct*5/100
			}
			if l := fmt.Sprintf("@progression suiveurs %d", pct); l != last {
				last = l
				fmt.Println(l)
			}
		})
		if !changed && err == nil {
			fmt.Printf("Déjà prêt : %d Pokémon peuvent vous suivre.\n", n)
			return nil
		}
		if changed {
			fmt.Printf("%d Pokémon convertis en %s. Fermez le jeu dans Azahar et relancez-le.\n", n, time.Since(t0).Round(time.Second))
		}
		return err
	}
	return errors.New("usage : coop suiveurs [preparer [réduction]|retirer|essai <espèce> [forme] [réduction]]")
}

func followerTrial(rom string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage : coop suiveurs essai <espèce> [forme] [réduction] [réduction du corps]")
	}
	num := func(i, def int) (int, error) {
		if len(args) <= i {
			return def, nil
		}
		return strconv.Atoi(args[i])
	}
	sp, err := num(0, 0)
	if err != nil {
		return err
	}
	fo, err := num(1, 0)
	if err != nil {
		return err
	}
	shrink, err := num(2, battlemodel.DefaultShrink)
	if err != nil {
		return err
	}
	body, err := num(3, battlemodel.BodyShrink())
	if err != nil {
		return err
	}
	r, err := romread.Open(rom)
	if err != nil {
		return err
	}
	defer r.Close()
	g, err := r.OpenGarc(battlemodel.BattlePath)
	if err != nil {
		return err
	}
	t0 := time.Now()
	idx, err := battlemodel.Index(g, nil)
	if err != nil {
		return err
	}
	fmt.Printf("index : %d formes en %s\n", len(idx), time.Since(t0).Round(time.Millisecond))
	e, ok := idx[battlemodel.Form{Species: sp, Form: fo}]
	if !ok {
		return fmt.Errorf("forme %d_%d absente de %s", sp, fo, battlemodel.BattlePath)
	}
	t0 = time.Now()
	res, err := battlemodel.Convert(g, e, shrink, body)
	if err != nil {
		return err
	}
	fmt.Printf("forme %d_%d : entrée %d, échelle %.6f, haut %.3f, %s\n", sp, fo, e, res.K, res.Top, time.Since(t0).Round(time.Millisecond))
	for _, s := range []struct {
		n string
		b []byte
	}{{"modele", res.Model}, {"textures", res.Tex}, {"fusion", res.Fusion}, {"paquet", res.Pack}, {"mm", res.MM}} {
		fmt.Printf("%-9s %8d %x\n", s.n, len(s.b), sha256.Sum256(s.b))
	}
	// Répartition du poids (02/12 : quelques modèles convertis trop lourds pour tenir à deux sur une carte).
	for _, s := range []struct {
		n string
		b []byte
	}{{"modele", res.Model}, {"textures", res.Tex}, {"fusion", res.Fusion}} {
		if sz, nrel, err := battlemodel.SectionSizes(s.b); err == nil {
			fmt.Printf("%-9s contenu %d, chaînes %d, commandes %d, brut %d, relocations %d\n", s.n, sz[0], sz[1], sz[2], sz[3], nrel)
		}
	}
	if list, err := battlemodel.TextureList(res.Tex, shrink, body); err != nil {
		fmt.Println("textures illisibles :", err)
	} else {
		tot, kept := 0, 0
		for i, x := range list {
			after := x.Bytes / (x.Factor * x.Factor)
			tot += x.Bytes
			kept += after
			fmt.Printf("texture %2d : %-7s %4dx%-4d %8d octets -> %8d%s\n", i, battlemodel.FormatName(x.Format), x.W, x.H, x.Bytes, after, map[bool]string{true: fmt.Sprintf(" (réduite de %d)", x.Factor), false: ""}[x.Factor > 1])
		}
		fmt.Printf("textures : %d au total, %d après réduction\n", tot, kept)
	}
	return nil
}
