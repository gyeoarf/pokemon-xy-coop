package azrpc

import (
	"encoding/binary"
	"errors"
)

// Combats (relevés du 30/11 sur X 1.0 et Y 1.0, mêmes adresses, vérifiés en direct sur 4 combats sauvages).
//
// Le processus courant du jeu est un pointeur en 0x08C6701C (0 quand le joueur est libre). Le premier
// mot de l'objet (sa table virtuelle) donne son type : combat, dialogue, menu, fin de capture.
// En combat : proc -> [proc+4] -> [+0x18] -> conteneur à +0x15C, qui tient l'équipe du joueur (6
// pointeurs à +0x04, nombre à +0x1C) et l'équipe adverse (6 pointeurs à +0x20, nombre à +0x38). Chaque
// Pokémon de combat : +0x0C espèce, +0x0E PV max, +0x10 PV, +0x18 niveau. Ces PV sont à jour à chaque
// tour, alors que l'équipe normale n'est réécrite qu'à la fin du combat.
// Hors combat ces zones contiennent n'importe quoi : on ne suit le chemin qu'avec la table du combat,
// et on valide chaque valeur.
const (
	procPtr       = 0x08C6701C
	vtBattle      = 0x00599294
	vtScript      = 0x005991A8
	vtMenu        = 0x005990FC
	vtCatchAnim   = 0x00599014
	vtCatchDex    = 0x00599054
	bContainerOff = 0x15C
)

// ProcKind : ce que fait le jeu en ce moment.
type ProcKind int

const (
	ProcFree   ProcKind = iota // joueur libre
	ProcBattle                 // combat
	ProcCatch                  // fin d'une capture (animation, Pokédex, surnom)
	ProcScript                 // dialogue ou scène
	ProcMenu                   // menu
	ProcOther
)

// BattleMon : Pokémon tel que le combat le voit.
type BattleMon struct {
	Species, HPMax, HP uint16
	Level              uint8
}

// Battle : état d'un combat en cours.
type Battle struct {
	Mine, Foes []BattleMon
}

// Proc renvoie le type du processus courant du jeu.
func (c *Client) Proc() (ProcKind, uint32, error) {
	b, err := c.Read(procPtr, 4)
	if err != nil {
		return ProcOther, 0, err
	}
	p := binary.LittleEndian.Uint32(b)
	if p == 0 {
		return ProcFree, 0, nil
	}
	if p < heapLo || p >= heapHi {
		return ProcOther, p, nil
	}
	v, err := c.Read(p, 4)
	if err != nil {
		return ProcOther, p, err
	}
	switch binary.LittleEndian.Uint32(v) {
	case vtBattle:
		return ProcBattle, p, nil
	case vtCatchAnim, vtCatchDex:
		return ProcCatch, p, nil
	case vtScript:
		return ProcScript, p, nil
	case vtMenu:
		return ProcMenu, p, nil
	}
	return ProcOther, p, nil
}

var errNoBattle = errors.New("pas de combat lisible")

// battleModeAddr : u16 en zone fixe (relevé du 30/11 au soir, X 1.0, CANDIDAT à un seul dresseur) :
// 0x3D1 hors combat, 0x100 pendant un combat sauvage (6 combats), 0x102 pendant un combat de dresseur.
// Horde, Pokémon fixe lancé par un script et Y pas encore relevés [H].
const battleModeAddr = 0x08D03400

// BattleMode lit ce mot pendant un combat.
func (c *Client) BattleMode() (uint16, error) {
	b, err := c.Read(battleModeAddr, 2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b), nil
}

// ReadBattle lit les deux équipes du combat en cours ; erreur si le jeu n'est pas en combat ou si une
// valeur est invalide (le combat se met en place ou se termine).
func (c *Client) ReadBattle() (*Battle, error) {
	kind, proc, err := c.Proc()
	if err != nil {
		return nil, err
	}
	if kind != ProcBattle {
		return nil, errNoBattle
	}
	ptr := func(a uint32) (uint32, error) {
		b, err := c.Read(a, 4)
		if err != nil {
			return 0, err
		}
		v := binary.LittleEndian.Uint32(b)
		if v < heapLo || v >= heapHi {
			return 0, errNoBattle
		}
		return v, nil
	}
	a, err := ptr(proc + 4)
	if err != nil {
		return nil, err
	}
	b, err := ptr(a + 0x18)
	if err != nil {
		return nil, err
	}
	box, err := c.Read(b+bContainerOff, 0x3C)
	if err != nil {
		return nil, err
	}
	side := func(ptrs, count int) ([]BattleMon, error) {
		n := int(binary.LittleEndian.Uint32(box[count:]))
		if n < 1 || n > 6 {
			return nil, errNoBattle
		}
		var out []BattleMon
		for i := 0; i < n; i++ {
			mp := binary.LittleEndian.Uint32(box[ptrs+4*i:])
			if mp < heapLo || mp >= heapHi {
				return nil, errNoBattle
			}
			d, err := c.Read(mp+0x0C, 0x10)
			if err != nil {
				return nil, err
			}
			m := BattleMon{Species: binary.LittleEndian.Uint16(d[0:]), HPMax: binary.LittleEndian.Uint16(d[2:]),
				HP: binary.LittleEndian.Uint16(d[4:]), Level: d[0x0C]}
			if m.Species == 0 || m.Species > 721 || m.HPMax == 0 || m.HP > m.HPMax || m.Level == 0 || m.Level > 100 {
				return nil, errNoBattle
			}
			out = append(out, m)
		}
		return out, nil
	}
	mine, err := side(0x04, 0x1C)
	if err != nil {
		return nil, err
	}
	foes, err := side(0x20, 0x38)
	if err != nil {
		return nil, err
	}
	return &Battle{Mine: mine, Foes: foes}, nil
}

func (k ProcKind) String() string {
	switch k {
	case ProcFree:
		return "libre"
	case ProcBattle:
		return "combat"
	case ProcCatch:
		return "capture"
	case ProcScript:
		return "dialogue ou scène"
	case ProcMenu:
		return "menu"
	}
	return "autre"
}
