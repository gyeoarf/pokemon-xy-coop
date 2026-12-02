package pilot

import (
	"context"
	"log"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/trace"
)

// Surveillance des gels (amis du 02/12 : jeu figé dans la forêt de Neuvartault, puis deux jeux figés
// en même temps, sans rien d'utile dans les journaux). Le code de la porte d'appel compte les tours de
// la boucle principale du jeu : si ce compteur ne bouge plus alors qu'Azahar répond, le jeu est figé
// (ou mis en pause). Un rapport est alors écrit tout seul : état du jeu à cet instant, dont le drapeau
// de la porte (2 = figé à l'intérieur d'une fonction appelée par coop), et les dernières traces.

// AzaharRunning dit si le programme Azahar tourne encore (azsetup.Running, posé par coop) : quand le jeu
// ne répond plus parce qu'Azahar a été fermé, pas de bandeau (essai du Mac du 02/12 : alarmant pour une
// fermeture voulue). Un plantage avec la fenêtre « Erreur fatale » laisse Azahar ouvert : bandeau.
var AzaharRunning func() bool

const lostTitle = "Azahar ne répond plus (fermé, planté ou jeu arrêté)"

const (
	freezeAfter = 5 * time.Second
	stateEvery  = time.Second
)

// WatchFreeze tourne jusqu'à la fin de ctx (une seule fois par coop, avec son propre client RPC).
func WatchFreeze(ctx context.Context, rpcAddr string, lg *log.Logger) {
	if rpcAddr == "" {
		rpcAddr = azrpc.DefaultAddr
	}
	c, err := azrpc.Dial(rpcAddr)
	if err != nil {
		return
	}
	defer c.Close()
	c.Tag = "surveillance"
	var w freezeWatch
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		w.step(c, time.Now(), func(title string) {
			p, err := trace.Report(title, c.Snapshot())
			if err != nil {
				lg.Printf("rapport de gel impossible : %v", err)
				return
			}
			if title == lostTitle && AzaharRunning != nil && !AzaharRunning() {
				// Azahar fermé (le plus souvent par le joueur) : rapport gardé, sans bandeau inquiétant.
				lg.Printf("Azahar fermé : rapport gardé au cas où dans %s", p)
				return
			}
			lg.Printf("%s : rapport enregistré dans %s (à envoyer pour comprendre le problème)", title, p)
			lg.Printf("@gel %s", p) // bandeau de la fenêtre, avec un bouton qui ouvre le dossier
		})
	}
}

// gateReader : ce dont la surveillance a besoin (azrpc.Client, ou un faux dans les tests).
type gateReader interface {
	Gate() (azrpc.GateState, error)
	PerfStats() (sysFPS, gameFPS, speed float64, err error)
}

type freezeWatch struct {
	frames    uint32
	moved     time.Time // dernier mouvement du compteur
	seen      bool      // compteur vu au moins une fois (porte posée)
	reported  bool      // rapport déjà écrit pour ce gel
	lastState time.Time
	failSince time.Time // première lecture ratée d'une suite
	lostSaid  bool
	perSec    float64
	liveSaid  bool
	gameSeen  bool      // porte vue au moins une fois depuis le lancement de coop
	darkSince time.Time // porte absente et jeu sans image depuis
	darkSaid  bool
}

// step : un relevé. report est appelé une fois par gel (ou par perte d'Azahar).
func (w *freezeWatch) step(c gateReader, now time.Time, report func(string)) {
	g, err := c.Gate()
	if err != nil {
		if w.failSince.IsZero() {
			w.failSince = now
		}
		if w.seen && !w.lostSaid && now.Sub(w.failSince) > freezeAfter {
			w.lostSaid = true
			trace.Printf("surveillance : Azahar ne répond plus (%v)", err)
			report(lostTitle)
		}
		return
	}
	if w.lostSaid {
		trace.Printf("surveillance : Azahar répond de nouveau")
	}
	w.failSince, w.lostSaid = time.Time{}, false
	if !g.Installed {
		if w.seen {
			trace.Printf("surveillance : porte d'appel absente (jeu relancé ou écran titre)")
			w.gameSeen = true
		}
		w.seen, w.reported = false, false
		// Sans porte (jeu relancé : logo, écran titre, chargement de la partie), un jeu sans image n'est pas
		// un gel (fausses alertes vues sur le Mac le 02/12 pendant une relance) : seulement noté.
		if _, gfps, _, err := c.PerfStats(); err == nil && w.gameSeen && gfps < 1 {
			if w.darkSince.IsZero() {
				w.darkSince = now
			} else if !w.darkSaid && now.Sub(w.darkSince) > freezeAfter {
				w.darkSaid = true
				trace.Printf("surveillance : porte absente et aucune image du jeu depuis 5 s (relance ?)")
			}
		} else {
			w.darkSince, w.darkSaid = time.Time{}, false
		}
		return
	}
	w.darkSince, w.darkSaid = time.Time{}, false
	if !w.seen || g.Frames != w.frames {
		if w.seen && !w.moved.IsZero() {
			if dt := now.Sub(w.moved).Seconds(); dt > 0 {
				w.perSec = float64(g.Frames-w.frames) / dt
			}
		}
		if w.reported {
			trace.Printf("surveillance : le jeu repart (compteur %d)", g.Frames)
		}
		w.frames, w.moved, w.seen, w.reported, w.liveSaid = g.Frames, now, true, false, false
	} else if !w.reported && now.Sub(w.moved) > freezeAfter {
		// Le compteur ne tourne peut-être pas partout (boucle d'un combat ?) : si le jeu affiche encore
		// des images, ce n'est pas un gel (noté une fois dans les traces).
		if _, gfps, _, err := c.PerfStats(); err == nil && gfps >= 1 {
			if !w.liveSaid {
				w.liveSaid = true
				trace.Printf("surveillance : compteur arrêté (%d) mais le jeu affiche %.0f images/s", g.Frames, gfps)
			}
			goto state
		}
		w.reported = true
		title := "Le jeu ne bouge plus depuis 5 secondes (gel, ou pause d'Azahar)"
		if g.Flag == 2 {
			title = "Le jeu est figé dans une fonction appelée par coop (" + azrpc.FnName(g.Fn) + ")"
		}
		trace.Printf("surveillance : %s (drapeau %d, compteur %d)", title, g.Flag, g.Frames)
		report(title)
	}
state:
	if now.Sub(w.lastState) >= stateEvery {
		w.lastState = now
		trace.Printf("surveillance : compteur %d (%.0f tours/s), porte %d %s", g.Frames, w.perSec, g.Flag, azrpc.FnName(g.Fn))
	}
}
