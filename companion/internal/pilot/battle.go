package pilot

import (
	"fmt"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

// battleWatch suit les combats (relevés du 30/11) pour le Soul Link automatique :
//   - BATTLE <zone> <genre> <sp>:<niv> ... au début (genre : sauvage, horde, dresseur ou ? quand le jeu
//     ne permet pas encore de le savoir : un seul adversaire) ;
//   - BFAINT <ec> quand un Pokémon du joueur tombe à 0 PV pendant le combat (vu même si un Rappel le
//     soigne avant la fin) ;
//   - BATTLEEND <issue> <sp> <niv> à la fin : capture, ko (adversaires K.O.), perdu, fuite.
type battleWatch struct {
	in        bool
	zone      uint16
	foes      []azrpc.BattleMon
	mine      []azrpc.BattleMon
	caught    bool
	fainted   map[uint32]bool
	lastSeen  time.Time // dernier relevé « en combat » ou « fin de capture »
	lastCheck time.Time
}

// battleKind : d'abord les drapeaux du combat (sauvage ou dresseur, bit 3) ; un combat sauvage à 5
// adversaires est une horde. Drapeaux illisibles : horde pour 5 adversaires (X/Y n'a pas d'autre combat
// sauvage à plusieurs), dresseur pour 2 à 4, « ? » pour un seul.
func battleKind(flags string, foes int) string {
	switch {
	case flags == "dresseur":
		return "dresseur"
	case flags == "sauvage" && foes == 5:
		return "horde"
	case flags == "sauvage":
		return "sauvage"
	case foes == 5:
		return "horde"
	case foes >= 2:
		return "dresseur"
	}
	return "?"
}

// battleOutcome : issue d'un combat d'après son dernier relevé.
func battleOutcome(caught bool, mine, foes []azrpc.BattleMon) string {
	if caught {
		return "capture"
	}
	all0 := func(l []azrpc.BattleMon) bool {
		for _, m := range l {
			if m.HP > 0 {
				return false
			}
		}
		return len(l) > 0
	}
	switch {
	case all0(foes):
		return "ko"
	case all0(mine):
		return "perdu"
	}
	return "fuite"
}

// partyEC retrouve un Pokémon de combat dans l'équipe (même espèce, niveau et PV max).
func partyEC(team []azrpc.Mon, m azrpc.BattleMon) uint32 {
	var ec uint32
	for _, t := range team {
		if t.Species == m.Species && t.Level == m.Level && t.HPMax == m.HPMax && !t.Egg {
			if ec != 0 {
				return 0 // deux Pokémon identiques : on ne sait pas lequel
			}
			ec = t.EC
		}
	}
	return ec
}

// step est appelé à chaque tour de boucle du pilote ; il lit le jeu au plus toutes les 250 ms.
func (w *battleWatch) step(rd *azrpc.Client, team []azrpc.Mon, send func(string)) {
	if time.Since(w.lastCheck) < 250*time.Millisecond {
		return
	}
	w.lastCheck = time.Now()
	kind, _, err := rd.Proc()
	if err != nil {
		return
	}
	now := time.Now()
	switch kind {
	case azrpc.ProcBattle:
		b, err := rd.ReadBattle()
		if err != nil {
			w.lastSeen = now // en place ou en train de finir : toujours en combat
			return
		}
		if !w.in {
			zone, err := rd.Zone()
			if err != nil {
				return
			}
			*w = battleWatch{in: true, zone: zone, fainted: map[uint32]bool{}, lastCheck: w.lastCheck}
			var f []string
			for _, m := range b.Foes {
				f = append(f, fmt.Sprintf("%d:%d", m.Species, m.Level))
			}
			send(fmt.Sprintf("BATTLE %d %s %s", zone, battleKind(b.Kind(), len(b.Foes)), strings.Join(f, " ")))
			// Déjà à 0 PV au début (Pokémon bloqué) : ce n'est pas un K.O. de ce combat.
			for _, m := range b.Mine {
				if m.HP == 0 {
					if ec := partyEC(team, m); ec != 0 {
						w.fainted[ec] = true
					}
				}
			}
		}
		w.lastSeen, w.foes, w.mine = now, b.Foes, b.Mine
		for _, m := range b.Mine {
			if m.HP == 0 {
				if ec := partyEC(team, m); ec != 0 && !w.fainted[ec] {
					w.fainted[ec] = true
					send(fmt.Sprintf("BFAINT %08X", ec))
				}
			}
		}
	case azrpc.ProcCatch:
		if w.in {
			w.caught, w.lastSeen = true, now
		}
	default:
		// Fin : joueur libre, ou plus de combat depuis 3 s (scène, menu après le combat).
		if w.in && (kind == azrpc.ProcFree || now.Sub(w.lastSeen) > 3*time.Second) {
			var sp uint16
			var lv uint8
			if len(w.foes) > 0 {
				sp, lv = w.foes[0].Species, w.foes[0].Level
			}
			send(fmt.Sprintf("BATTLEEND %s %d %d", battleOutcome(w.caught, w.mine, w.foes), sp, lv))
			w.in = false
		}
	}
}
