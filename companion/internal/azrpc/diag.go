package azrpc

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// GateState : boîte aux lettres de la porte d'appel. Le code de la porte, à chaque tour de la boucle
// principale du jeu, ajoute 1 à Frames (+0x1C) ; pendant un appel, Flag vaut 2 (1 = demandé, 0 = rien).
type GateState struct {
	Installed bool
	Plugin    bool // porte tenue par le plugin (par défaut, COOP_PORTE_PLUGIN=0 pour la couper)
	Flag, Fn  uint32
	Args      [4]uint32
	Result    uint32
	Frames    uint32
}

// Gate lit la porte d'appel (Installed faux si elle n'est pas posée : jeu relancé, écran titre).
func (c *Client) Gate() (GateState, error) {
	var g GateState
	w, err := c.Read(gateSite, 4)
	if err != nil {
		return g, err
	}
	switch u32(w) {
	case gateNewBL:
	case gateOrigBL:
		// Porte du plugin : site d'origine, annonce du plugin dans la boîte.
		m, err := c.Read(gateMbox+plugOffset, 4)
		if err != nil {
			return g, err
		}
		if u32(m) != plugMagic {
			return g, nil
		}
		g.Plugin = true
	default:
		return g, nil
	}
	r, err := c.Read(gateMbox, 32)
	if err != nil {
		return g, err
	}
	g.Installed = true
	g.Flag, g.Fn, g.Result, g.Frames = u32(r), u32(r[4:]), u32(r[24:]), u32(r[28:])
	for i := range g.Args {
		g.Args[i] = u32(r[8+4*i:])
	}
	return g, nil
}

// PerfStats : statistiques d'Azahar (images du système et du jeu par seconde, vitesse d'émulation).
func (c *Client) PerfStats() (sysFPS, gameFPS, speed float64, err error) {
	out, err := c.request(tPerfStats, make([]byte, 8))
	if err != nil {
		return 0, 0, 0, err
	}
	f := func(i int) float64 {
		if len(out) < 8*(i+1) {
			return math.NaN()
		}
		return math.Float64frombits(binary.LittleEndian.Uint64(out[8*i:]))
	}
	return f(0), f(1), f(perfSpeedIndex), nil
}

// Snapshot : état du jeu en texte, pour un rapport de gel (chaque lecture ratée est notée, sans arrêter).
func (c *Client) Snapshot() string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	if s, g, sp, err := c.PerfStats(); err == nil {
		p("Azahar : %.1f images/s système, %.1f images/s du jeu, vitesse %.0f %%", s, g, 100*sp)
	} else {
		p("Azahar : statistiques illisibles (%v)", err)
	}
	if g, err := c.Gate(); err != nil {
		p("porte d'appel : illisible (%v)", err)
	} else if !g.Installed {
		p("porte d'appel : pas posée")
	} else {
		if g.Plugin {
			p("porte d'appel tenue par le plugin")
		}
		p("porte d'appel : drapeau %d (2 = jeu DANS un appel du mod), fonction %s (%08X, %08X, %08X, %08X), résultat %08X, compteur d'images %d",
			g.Flag, FnName(g.Fn), g.Args[0], g.Args[1], g.Args[2], g.Args[3], g.Result, g.Frames)
	}
	if z, err := c.Zone(); err == nil {
		p("zone %d", z)
	}
	if d, err := c.Read(busyFlag, 1); err == nil {
		p("main retirée au joueur (Busy) : %d", d[0])
	}
	if k, ptr, err := c.Proc(); err == nil {
		p("processus du jeu : %v (%08X)", k, ptr)
	}
	if m, err := c.BattleMode(); err == nil {
		p("mode combat : %04X", m)
	}
	at := uint32(scratchFar)
	if pl := plugScratch.Load(); pl != 0 {
		at = pl
	}
	if d, err := c.Read(at, scratchSize); err == nil {
		p("place empruntée %08X : %x", at, d)
	}
	if d, err := c.Read(gateMbox, 0x70); err == nil {
		p("boîte de la porte : %x", d)
	}
	if sl, err := c.Slots(); err == nil {
		p("personnages sur la carte : %d", len(sl))
		for _, s := range sl {
			mark := ""
			if s.EventID == 0xFF {
				mark = " (joueur)"
			} else if Ours(s.EventID) {
				mark = " (créé par coop)"
			}
			p("  emplacement %d : id %02X, modèle %d, déplacement %02X, acteur %08X%s", s.Index, s.EventID, s.Model, s.MoveCode, s.Actor, mark)
		}
	} else {
		p("personnages : illisibles (%v)", err)
	}
	return b.String()
}
