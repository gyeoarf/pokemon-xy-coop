package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// Pokémon qui suit caché par le joueur (l'organisateur, 01/12 : « il faut juste une option pour cacher son
// Pokémon »). Réglage gardé d'une partie à l'autre dans le dossier de données, basculé depuis le menu
// Coop du jeu (Select), la fenêtre Coop XY ou « /suiveur cacher|montrer ». Il n'est vu que chez le joueur :
// le jeu de l'ami ne montre pas ce suiveur.

const followFile = "suiveur.json"

type followPref struct {
	Hidden bool `json:"cache"`
	// None : aucun Pokémon qui suit dans le jeu de ce joueur, ni le sien ni ceux des amis (option de
	// fluidité demandée le 02/12). Le sien est alors aussi caché chez les amis.
	None bool `json:"aucun,omitempty"`
}

func readFollowPref(dir string) followPref {
	if dir == "" {
		dir = DataDir()
	}
	var f followPref
	if b, err := os.ReadFile(filepath.Join(dir, followFile)); err == nil {
		json.Unmarshal(b, &f)
	}
	return f
}

// NoFollowers : le joueur ne veut aucun Pokémon qui suit dans son jeu.
func NoFollowers(dir string) bool { return readFollowPref(dir).None }

// FollowerMode : « tous », « cache » (le sien caché) ou « aucun ».
func FollowerMode(dir string) string {
	switch f := readFollowPref(dir); {
	case f.None:
		return "aucun"
	case f.Hidden:
		return "cache"
	}
	return "tous"
}

// SetFollowerMode enregistre « tous », « cache » ou « aucun ».
func SetFollowerMode(dir, mode string) error {
	if dir == "" {
		dir = DataDir()
	}
	b, _ := json.Marshal(followPref{Hidden: mode != "tous", None: mode == "aucun"})
	return os.WriteFile(filepath.Join(dir, followFile), b, 0o644)
}

// FollowerHidden : le joueur a caché son Pokémon qui suit (dossier de données dir, DataDir() si vide).
func FollowerHidden(dir string) bool {
	f := readFollowPref(dir)
	return f.Hidden || f.None
}

// SetFollowerHidden enregistre le réglage.
func SetFollowerHidden(dir string, hidden bool) error {
	mode := "tous"
	if hidden {
		mode = "cache"
	}
	return SetFollowerMode(dir, mode)
}

// noFollowers : NoFollowers du joueur, gardé en mémoire (appelé à chaque état d'un ami).
func (p *Player) noFollowers() bool {
	switch p.folNone.Load() {
	case 1:
		return false
	case 2:
		return true
	}
	v := NoFollowers(p.Dir)
	if v {
		p.folNone.Store(2)
	} else {
		p.folNone.Store(1)
	}
	return v
}

func followLine(hidden bool) string {
	if hidden {
		return "FOLLOW 0"
	}
	return "FOLLOW 1"
}

// setFollower cache ou montre le Pokémon qui suit : enregistré, envoyé au pilote, annoncé en jeu.
func (p *Player) setFollower(hidden bool) string {
	mode := "tous"
	if hidden {
		mode = "cache"
	}
	return p.setFollowerMode(mode)
}

// setFollowerMode : « tous », « cache » (le sien caché) ou « aucun » (aucun Pokémon qui suit dans ce
// jeu : ni le sien, ni ceux des amis ; plus fluide sur un petit ordinateur).
func (p *Player) setFollowerMode(mode string) string {
	if err := SetFollowerMode(p.Dir, mode); err != nil {
		p.Log.Printf("Pokémon qui suit : réglage non enregistré : %v", err)
	}
	hidden := mode != "tous"
	p.folNone.Store(0) // relu au prochain usage
	p.sendGhostFol(true)
	p.extraFolRefresh()
	if p.br != nil {
		p.br.Send(followLine(hidden))
	}
	if p.client != nil { // l'ami le cache ou le montre aussi derrière notre personnage
		shown := !hidden
		p.client.SendState(proto.State{Follow: &shown})
	}
	if p.Window {
		v := "0"
		if hidden {
			v = "1"
		}
		p.Log.Printf("@suiveur %s", v)
	}
	msg := "Pokémon qui suit : de retour"
	switch mode {
	case "cache":
		msg = "Pokémon qui suit : caché"
	case "aucun":
		msg = "Aucun Pokémon qui suit dans votre jeu"
	}
	p.notifyInfo(msg)
	return msg + "."
}

// guardHooks : détours du jeu pour le Soul Link (plugin, SLGUARD) : soin refusé et « ne peut pas
// combattre » pour les Pokémon tenus à l'écart. Essai (relevés F1 et F3 du Mac, 01/12) : actifs avec
// COOP_SOULLINK_CROCHETS=1 ; le 0 PV reste en secours dans tous les cas.
var guardHooks = os.Getenv("COOP_SOULLINK_CROCHETS") == "1"

// soulRefused : le plugin a refusé un soin pour ce Pokémon (SLREFUSED <ec>) : prévenir en jeu, une fois
// toutes les 5 s par Pokémon.
func (p *Player) soulRefused(ecHex string) {
	ec64, err := strconv.ParseUint(ecHex, 16, 32)
	if err != nil {
		return
	}
	ec := uint32(ec64)
	p.mu.Lock()
	if p.sl.refusedAt == nil {
		p.sl.refusedAt = map[uint32]time.Time{}
	}
	last := p.sl.refusedAt[ec]
	p.sl.refusedAt[ec] = time.Now()
	name := ""
	for _, m := range p.myTeam {
		if m.EC == ec {
			name = m.Name
		}
	}
	p.mu.Unlock()
	if time.Since(last) < 5*time.Second {
		return
	}
	if name == "" {
		name = "Ce Pokemon"
	}
	p.Log.Printf("Soul Link : soin refusé pour %s (%08X)", name, ec)
	p.notify(name + " ne peut pas etre soigne (Soul Link)")
}

// sendGhostFol : Pokémon qui suit l'ami (sa tête d'équipe valide), pour le pilote ; « GHOSTFOL 0 0 »
// s'il n'en a pas ou l'a caché. force : renvoyé même sans changement (pilote relancé).
func (p *Player) sendGhostFol(force bool) {
	if p.br == nil {
		return
	}
	p.mu.Lock()
	line := "GHOSTFOL 0 0"
	if !p.friendFolHidden && !p.noFollowers() {
		for _, m := range p.friendMons {
			if !m.Egg && m.HP > 0 && m.Species != 0 {
				line = "GHOSTFOL " + strconv.Itoa(int(m.Species)) + " " + strconv.Itoa(int(m.Form))
				break
			}
		}
	}
	changed := line != p.ghostFol
	p.ghostFol = line
	p.mu.Unlock()
	if changed || force {
		p.br.Send(line)
	}
}

// friendFolTooBig : le jeu n'a pas assez de mémoire sur cette carte pour le Pokémon qui suit l'ami en
// plus du nôtre (deux gros modèles convertis : gel au-delà de 2 Mo, mesuré par le Mac le 01/12). Dit
// en jeu au plus une fois toutes les 10 minutes.
func (p *Player) friendFolTooBig() {
	p.mu.Lock()
	say := time.Since(p.ffolMemSaid) > 10*time.Minute
	if say {
		p.ffolMemSaid = time.Now()
	}
	p.mu.Unlock()
	if say {
		p.notifyInfo("Pokemon de l'ami pas affiche ici : trop lourd avec le votre")
	}
}

// windowState : état du réseau pour la fenêtre Coop XY (« @etat {json} »), seulement quand il change :
// connecté ou non au serveur de la partie, et nom de l'ami présent ("" = personne).
func (p *Player) windowState() {
	if !p.Window {
		return
	}
	p.mu.Lock()
	friend := p.friend
	others := p.others()
	p.mu.Unlock()
	var names []string
	if friend != "" {
		names = append(names, p.nameOf(friend))
	}
	for _, id := range others { // à 3 ou 4 : « Léa et Zoé »
		if id != friend {
			names = append(names, p.nameOf(id))
		}
	}
	name := joinNames(names)
	b, _ := json.Marshal(struct {
		Connecte bool   `json:"connecte"`
		Ami      string `json:"ami"`
	}{p.client.Connected(), name})
	p.mu.Lock()
	same := string(b) == p.lastWindowState
	p.lastWindowState = string(b)
	p.mu.Unlock()
	if !same {
		p.Log.Printf("@etat %s", b)
	}
}
