package app

import (
	"sort"
	"time"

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
