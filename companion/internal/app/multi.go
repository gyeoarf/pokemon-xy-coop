package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/bridge"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// À 3 ou 4 joueurs : dernier état connu de chaque autre joueur présent. L'ami affiché (p.friend) est
// le premier autre joueur ; s'il part, le suivant prend sa place avec ce qu'on sait déjà de lui.
type peerState struct {
	joined int64 // ordre d'arrivée (horloge)
	last   proto.State
}

// merge garde la dernière valeur de chaque champ (un état ne porte souvent qu'une partie).
func (ps *peerState) merge(s proto.State) {
	l := &ps.last
	if s.Zone != nil {
		l.Zone, l.Pos, l.Dir, l.Anim, l.Rail = s.Zone, s.Pos, s.Dir, s.Anim, s.Rail
	}
	if s.Team != nil || s.NoTeam {
		l.Team, l.NoTeam = s.Team, s.NoTeam
	}
	if s.Look != nil {
		l.Look = s.Look
	}
	if s.Speed > 0 {
		l.Speed = s.Speed
	}
	if s.Follow != nil {
		l.Follow = s.Follow
	}
}

// state : l'état complet connu, à rejouer comme s'il venait d'arriver.
func (ps *peerState) state() proto.State {
	s := ps.last
	if s.NoTeam && s.Team == nil {
		s.Team = []proto.TeamMon{}
	}
	return s
}

// addPresent : un autre joueur est là (p.mu tenu).
func (p *Player) addPresent(id string) {
	if _, ok := p.present[id]; ok {
		return
	}
	p.present[id] = &peerState{joined: time.Now().UnixNano()}
}

// nextFriend : le joueur présent arrivé le plus tôt, et son état (p.mu tenu). "" si personne.
func (p *Player) nextFriend() (string, *peerState) {
	ids := make([]string, 0, len(p.present))
	for id := range p.present {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return p.present[ids[i]].joined < p.present[ids[j]].joined })
	if len(ids) == 0 {
		return "", nil
	}
	return ids[0], p.present[ids[0]]
}

// others : les autres joueurs présents dans l'ordre d'arrivée, l'ami affiché compris (p.mu tenu).
func (p *Player) others() []string {
	ids := make([]string, 0, len(p.present))
	for id := range p.present {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return p.present[ids[i]].joined < p.present[ids[j]].joined })
	return ids
}

// maxShown : amis affichés au plus (le principal et deux autres : 4 joueurs). Même nombre que
// azrpc.MaxFriends (identifiants des personnages dans le jeu).
const maxShown = 3

// extraSlot : un ami affiché en plus du principal, par son propre pilote (lien local à lui).
type extraSlot struct {
	peer     string // joueur affiché ("" = libre)
	br       *bridge.Bridge
	ghostFol string // dernière ligne GHOSTFOL envoyée
}

// extraState : état d'un joueur qui n'est pas l'ami principal. Il prend une place d'ami en plus (s'il
// en reste et si coop sait lancer ces pilotes) ; son apparence, son suiveur et sa position vont à ce
// pilote seulement.
func (p *Player) extraState(from string, s proto.State) {
	if p.ExtraPilot == nil || p.runCtx == nil {
		return
	}
	p.mu.Lock()
	k := -1
	for i := 1; i < maxShown; i++ {
		if p.extras[i].peer == from {
			k = i
		}
	}
	fresh := false
	for i := 1; i < maxShown && k < 0; i++ {
		if p.extras[i].peer == "" {
			k, fresh = i, true
		}
	}
	if k < 0 {
		p.mu.Unlock()
		return // déjà deux amis en plus (au-delà de 4 joueurs : pas affiché)
	}
	x := &p.extras[k]
	x.peer = from
	start := ""
	if x.br == nil {
		br := &bridge.Bridge{Log: p.Log}
		br.OnHello = func(bridge.PluginHello) { p.extraReplay(k) } // pilote (re)lancé : tout ce qu'on sait
		br.OnLine = func(cmd string, args []string) {
			switch cmd {
			case "FFOLMEM":
				p.friendFolTooBig()
			case "NEAR": // devant cet ami : le menu A et l'écran d'équipe sont les siens
				if len(args) >= 1 {
					p.mu.Lock()
					p.nearExtra[k] = args[0] == "1"
					p.mu.Unlock()
					p.updateNear()
				}
			}
		}
		addr, err := br.ListenLocal(p.runCtx)
		if err != nil {
			x.peer = ""
			p.mu.Unlock()
			p.Log.Printf("ami en plus : lien local impossible (%v)", err)
			return
		}
		x.br, start = br, addr
	}
	var full proto.State
	ps := p.present[from]
	if ps != nil {
		full = ps.state()
	}
	p.mu.Unlock()
	if start != "" {
		p.Log.Printf("%s affiché aussi (ami %d)", p.nameOf(from), k+1)
		go p.ExtraPilot(p.runCtx, k, start)
	}
	if fresh && ps != nil {
		s = full // nouvelle place : tout ce qu'on sait déjà de lui
	}
	p.extraSend(k, s, fresh)
	if s.Team != nil || s.NoTeam {
		p.mu.Lock()
		shown := p.teamShown == from
		p.mu.Unlock()
		if shown && p.br != nil { // on est devant lui : son équipe à jour dans le plugin
			t := s.Team
			if t == nil {
				t = []proto.TeamMon{}
			}
			p.sendTeamToPlugin(t)
		}
	}
}

// extraSend : lignes du pilote de l'ami k pour cet état (comme pour l'ami principal).
func (p *Player) extraSend(k int, s proto.State, force bool) {
	p.mu.Lock()
	x := &p.extras[k]
	br, peer := x.br, x.peer
	fol := ""
	if ps := p.present[peer]; ps != nil {
		fol = ghostFolLine(ps.last)
		if fol != "" && p.noFollowers() {
			fol = "GHOSTFOL 0 0"
		}
	}
	folChanged := fol != "" && (fol != x.ghostFol || force)
	if folChanged {
		x.ghostFol = fol
	}
	p.mu.Unlock()
	if br == nil || peer == "" {
		return
	}
	if s.Look != nil {
		br.Send(s.Look.GhostLookLine())
	}
	if s.Speed > 0 {
		br.Send(fmt.Sprintf("GHOSTSPEED %.2f", s.Speed))
	}
	if folChanged {
		br.Send(fol)
	}
	if l := ghostLine(s); l != "" {
		br.Send(l)
	}
}

// extraReplay : le pilote de l'ami k vient de se relier.
func (p *Player) extraReplay(k int) {
	p.mu.Lock()
	peer := p.extras[k].peer
	ps := p.present[peer]
	var full proto.State
	if ps != nil {
		full = ps.state()
	}
	p.mu.Unlock()
	if peer != "" && ps != nil {
		p.extraSend(k, full, true)
	}
}

// extraLeave : ce joueur n'est plus affiché par un pilote en plus (parti, ou devenu l'ami principal).
func (p *Player) extraLeave(peer string) {
	if peer == "" {
		return
	}
	p.mu.Lock()
	var gone []*bridge.Bridge
	for i := 1; i < maxShown; i++ {
		if x := &p.extras[i]; x.peer == peer {
			x.peer, x.ghostFol = "", ""
			p.nearExtra[i] = false
			if p.teamShown == peer {
				p.teamShown = ""
			}
			if x.br != nil {
				gone = append(gone, x.br)
			}
		}
	}
	p.mu.Unlock()
	for _, br := range gone {
		br.Send("GHOST -")
		br.Send("GHOSTFOL 0 0")
	}
	p.updateNear()
}

// extraAllGone : coupure du réseau, les amis en plus disparaissent comme l'ami principal.
func (p *Player) extraAllGone() {
	p.mu.Lock()
	var brs []*bridge.Bridge
	for i := 1; i < maxShown; i++ {
		if p.extras[i].br != nil {
			brs = append(brs, p.extras[i].br)
		}
	}
	p.mu.Unlock()
	for _, br := range brs {
		br.Send("GHOST -")
	}
}

// extraFolRefresh : réglage des Pokémon qui suivent changé, les pilotes des amis en plus le reçoivent.
func (p *Player) extraFolRefresh() {
	none := p.noFollowers()
	type job struct {
		br  *bridge.Bridge
		fol string
	}
	var jobs []job
	p.mu.Lock()
	for k := 1; k < maxShown; k++ {
		x := &p.extras[k]
		ps := p.present[x.peer]
		if x.peer == "" || ps == nil || x.br == nil {
			continue
		}
		fol := ghostFolLine(ps.last)
		if fol != "" && none {
			fol = "GHOSTFOL 0 0"
		}
		if fol != "" {
			x.ghostFol = fol
			jobs = append(jobs, job{x.br, fol})
		}
	}
	p.mu.Unlock()
	for _, j := range jobs {
		j.br.Send(j.fol)
	}
}

// ghostFolLine : Pokémon qui suit ce joueur (comme sendGhostFol pour l'ami principal) ; « » tant que
// son équipe n'est pas connue.
func ghostFolLine(s proto.State) string {
	if s.Follow != nil && !*s.Follow {
		return "GHOSTFOL 0 0"
	}
	for _, m := range s.Team {
		if !m.Egg && m.HP > 0 && m.Species != 0 {
			return "GHOSTFOL " + strconv.Itoa(int(m.Species)) + " " + strconv.Itoa(int(m.Form))
		}
	}
	if s.Team != nil || s.NoTeam {
		return "GHOSTFOL 0 0"
	}
	return ""
}

// ghostLine : position d'un joueur pour son personnage (« » si l'état n'en porte pas).
func ghostLine(s proto.State) string {
	if s.Zone == nil || s.Pos == nil {
		return ""
	}
	var dir float32
	var anim uint16
	if s.Dir != nil {
		dir = *s.Dir
	}
	if s.Anim != nil {
		anim = *s.Anim
	}
	line := fmt.Sprintf("GHOST %d %.2f %.2f %.2f %.4f %d", *s.Zone, s.Pos[0], s.Pos[1], s.Pos[2], dir, anim)
	if s.Rail != "" && !strings.ContainsAny(s.Rail, " \n") {
		line += " " + s.Rail
	}
	return line
}

// teamsLocked : équipe connue de chaque autre joueur (p.mu tenu) ; nil = pas encore reçue. L'ami
// principal d'abord par friendMons (tenu à jour même s'il n'est plus dans present), puis les autres.
func (p *Player) teamsLocked() map[string][]proto.TeamMon {
	t := map[string][]proto.TeamMon{}
	for id, ps := range p.present {
		switch {
		case ps.last.Team != nil:
			t[id] = ps.last.Team
		case ps.last.NoTeam:
			t[id] = []proto.TeamMon{}
		}
	}
	if p.friend != "" && p.friendMons != nil {
		t[p.friend] = p.friendMons
	}
	return t
}

// joinNames : « Léa », « Léa et Zoé », « Léa, Zoé et Max ».
func joinNames(n []string) string {
	switch len(n) {
	case 0:
		return ""
	case 1:
		return n[0]
	}
	return strings.Join(n[:len(n)-1], ", ") + " et " + n[len(n)-1]
}

// updateNear : devant quel ami est-on ? L'ami principal d'abord, sinon un ami en plus. Le plugin reçoit
// NEAR 1 <nom> (ou NEAR 0) et, si l'ami change, son nom et son équipe pour le menu A ; sans personne
// devant soi, l'équipe de l'ami principal revient.
func (p *Player) updateNear() {
	p.mu.Lock()
	target := ""
	if p.nearMain && p.friend != "" {
		target = p.friend
	}
	for i := 1; i < maxShown && target == ""; i++ {
		if p.nearExtra[i] && p.extras[i].peer != "" {
			target = p.extras[i].peer
		}
	}
	changed := target != p.nearPeer
	p.nearPeer = target
	p.near = target != ""
	want := target
	if want == "" {
		want = p.friend
	}
	var team []proto.TeamMon
	known := false
	if want != "" && want != p.teamShown {
		if want == p.friend && p.friendMons != nil {
			team, known = p.friendMons, true
		} else if ps := p.present[want]; ps != nil && (ps.last.Team != nil || ps.last.NoTeam) {
			team, known = ps.state().Team, true
		}
		if known {
			p.teamShown = want
		}
	}
	p.mu.Unlock()
	if p.br == nil {
		return
	}
	if known {
		if k := p.textImage(p.nameOf(want), 19, 0); k != "" {
			p.br.Send("UITXT ami " + k)
		}
		p.sendTeamToPlugin(team)
	}
	if changed {
		if target != "" {
			p.br.Send("NEAR 1 " + p.nameOf(target))
		} else {
			p.br.Send("NEAR 0")
		}
	}
}

// sendTeamToPlugin : équipe d'un ami pour le menu A et l'écran d'équipe (icônes, cartes, détails).
func (p *Player) sendTeamToPlugin(mons []proto.TeamMon) {
	if p.br == nil {
		return
	}
	slots := p.sendIcons(mons)
	for _, l := range teamLines(mons) {
		p.br.Send(l)
	}
	for _, l := range slots {
		p.br.Send(l)
	}
}
