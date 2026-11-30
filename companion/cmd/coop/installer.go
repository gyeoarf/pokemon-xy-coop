package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azsetup"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

func yes(r string, def bool) bool {
	r = strings.ToLower(strings.TrimSpace(r))
	if r == "" {
		return def
	}
	return r == "o" || r == "oui" || r == "y" || r == "yes"
}

// setupAzahar vérifie les réglages d'Azahar et le plugin, et propose de les faire à la place du joueur.
// Renvoie faux si Azahar n'est pas prêt (le joueur est prévenu de ce qui manque).
func setupAzahar(ask func(string) string) bool {
	a, err := azsetup.Find()
	if err != nil {
		fmt.Println("Azahar :", err)
		return false
	}
	ready := true
	rpc, plugins, err := a.Settings()
	if err != nil {
		fmt.Println("Réglages d'Azahar illisibles :", err)
		return false
	}
	if !rpc || !plugins {
		var miss []string
		if !rpc {
			miss = append(miss, "« Enable RPC server » (indispensable)")
		}
		if !plugins {
			miss = append(miss, "« Enable 3GX plugin loader » (écran d'équipe de l'ami, menu A)")
		}
		fmt.Println("Dans les réglages d'Azahar, à cocher :", strings.Join(miss, " et "))
		if yes(ask("coop peut les cocher pour vous (Azahar doit être fermé). On y va ? (O/n) : "), true) {
			for azsetup.Running() {
				if !yes(ask("Azahar est ouvert : fermez-le (votre partie sauvegardée), puis Entrée. (n pour abandonner) : "), true) {
					break
				}
			}
			if err := a.EnableSettings(); err != nil {
				fmt.Println("Réglages non modifiés :", err)
				ready = rpc
			} else {
				fmt.Println("Réglages d'Azahar cochés. Vous pouvez rouvrir Azahar.")
			}
		} else {
			ready = rpc
		}
	}
	if src, err := azsetup.PluginSource(); err == nil {
		switch {
		case !a.PluginInstalled():
			if yes(ask("Installer le plugin de coop dans Azahar (écran d'équipe de l'ami, menu A) ? (O/n) : "), true) {
				if _, err := a.InstallPlugin(src); err != nil {
					fmt.Println("Plugin non installé :", err)
				} else {
					fmt.Println("Plugin installé. Il se charge au prochain lancement du jeu.")
				}
			}
		case pluginChanged(src, a):
			if _, err := a.InstallPlugin(src); err == nil {
				fmt.Println("Plugin mis à jour (relancez le jeu dans Azahar pour le charger).")
			}
		}
	}
	return ready
}

// pluginChanged dit si le plugin livré avec ce coop diffère de celui installé.
func pluginChanged(src string, a azsetup.Azahar) bool {
	for _, t := range azsetup.PluginTitles {
		x, err1 := os.ReadFile(filepath.Join(src, t, "coop.3gx"))
		y, err2 := os.ReadFile(filepath.Join(a.SDMC, "luma", "plugins", t, "coop.3gx"))
		if err1 == nil && (err2 != nil || !bytes.Equal(x, y)) {
			return true
		}
	}
	return false
}

// guessGame propose le jeu Pokémon X ou Y ouvert récemment dans Azahar. "" si aucun ou refusé.
func guessGame(ask func(string) string) string {
	a, err := azsetup.Find()
	if err != nil {
		return ""
	}
	for _, p := range a.RecentGames() {
		c, err := romread.Inspect(p)
		if err != nil || !c.IsPokemonXY() {
			continue
		}
		if yes(ask(fmt.Sprintf("Jeu trouvé dans Azahar : %s. C'est bien le vôtre ? (O/n) : ", filepath.Base(p))), true) {
			return p
		}
	}
	return ""
}

// coop installer : réglages d'Azahar, plugin, vérification du jeu.
func cmdInstall(args []string) error {
	in := bufio.NewReader(os.Stdin)
	ask := func(q string) string {
		fmt.Print(q)
		s, _ := in.ReadString('\n')
		return strings.TrimSpace(s)
	}
	if !setupAzahar(ask) {
		return fmt.Errorf("Azahar n'est pas encore prêt (voir ci-dessus)")
	}
	if p := guessGame(ask); p != "" {
		checkGame(p, ask)
	}
	fmt.Println("Azahar est prêt pour coop.")
	return nil
}
