package pilot

import (
	"encoding/json"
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
	in         bool
	zone       uint16
	foes       []azrpc.BattleMon
	mine       []azrpc.BattleMon
	caught     bool
	fainted    map[uint32]bool
	lastSeen   time.Time // dernier relevé « en combat » ou « fin de capture »
	lastCheck  time.Time
	capturedAt time.Time // fin du dernier combat terminé par une capture
}

// battleKind : d'abord le mot du genre de combat (0x102 dresseur, 0x100 sauvage ; candidat relevé sur
// un seul dresseur) ; un sauvage à 5 adversaires est une horde. Autre valeur : horde pour 5 adversaires
// (X/Y n'a pas d'autre combat sauvage à plusieurs), dresseur pour 2 à 4, « ? » pour un seul. La valeur
// part avec la ligne BATTLE (mode:XXX) pour être identifiée dans le journal.
func battleKind(mode uint16, foes int) string {
	switch {
	case mode == 0x102:
		return "dresseur"
	case mode == 0x100 && foes == 5:
		return "horde"
	case mode == 0x100:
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
	all0 := func(l []azrpc.BattleMon) bool {
		for _, m := range l {
			if m.HP > 0 {
				return false
			}
		}
		return len(l) > 0
	}
	switch {
	case all0(mine): // défaite : même écran de fin qu'une capture (relevé du 30/11)
		return "perdu"
	case all0(foes):
		return "ko"
	case caught: // cet écran suit aussi une fuite : le compagnon vérifie qu'un Pokémon est arrivé
		return "capture"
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
			mode, err := rd.BattleMode()
			if err != nil {
				mode = 0xFFFF
			}
			// Balls du sac au début du combat : sans Ball (avant le tuto de capture), une rencontre ne
			// compte pas pour le Soul Link (règle de l'organisateur, 02/12).
			balls := ""
			if n, err := rd.Balls(); err == nil {
				balls = fmt.Sprintf(" balls:%d", n)
			}
			send(fmt.Sprintf("BATTLE %d %s %s mode:%X%s", zone, battleKind(mode, len(b.Foes)), strings.Join(f, " "), mode, balls))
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
			out := battleOutcome(w.caught, w.mine, w.foes)
			send(fmt.Sprintf("BATTLEEND %s %d %d", out, sp, lv))
			w.in = false
			if out == "capture" {
				w.capturedAt = now
			}
		}
	}
}

// boxWatch : captures arrivées dans le PC (équipe pleine). Une première lecture sert de référence ; les
// boîtes sont relues 1, 4 et 10 s après un combat terminé par une capture, et toutes les 60 s (dons reçus
// avec l'équipe pleine). Chaque Pokémon nouveau part en BOXNEW <json>, que le compagnon traite comme une
// arrivée dans l'équipe. Plus de 3 nouveaux d'un coup : autre sauvegarde chargée, nouvelle référence.
type boxWatch struct {
	seen     map[uint32]bool
	lastScan time.Time
	after    time.Time // capture prise en compte
	done     int       // relectures faites après cette capture
}

var boxRescans = []time.Duration{time.Second, 4 * time.Second, 10 * time.Second}

func (w *boxWatch) step(rd *azrpc.Client, teamOK bool, captured time.Time, send func(string)) {
	now := time.Now()
	if !teamOK {
		return // jeu pas encore chargé : les boîtes ne veulent rien dire
	}
	if captured != w.after {
		w.after, w.done = captured, 0
	}
	due := w.seen == nil || now.Sub(w.lastScan) > 60*time.Second
	if !w.after.IsZero() && w.done < len(boxRescans) && now.Sub(w.after) > boxRescans[w.done] {
		due = true
		w.done++
	}
	if !due {
		return
	}
	w.lastScan = now
	box, err := rd.ReadBoxes()
	if err != nil {
		return
	}
	var fresh []azrpc.Mon
	for _, b := range box {
		if b.Mon.EC != 0 && !w.seen[b.Mon.EC] {
			fresh = append(fresh, b.Mon)
		}
	}
	first := w.seen == nil
	if first {
		w.seen = map[uint32]bool{}
	}
	for _, m := range fresh {
		w.seen[m.EC] = true
	}
	if first || len(fresh) == 0 || len(fresh) > 3 {
		return
	}
	if j, err := json.Marshal(fresh); err == nil {
		send("BOXNEW " + string(j))
	}
}
