package pilot

import (
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

// Pokémon qui suit (30/11) : le premier Pokémon valide de l'équipe marche une case derrière le joueur,
// sur le chemin qu'il vient de prendre (comme dans les anciens jeux). Seulement pour les espèces qui ont
// un modèle « de carte » dans le jeu (une vingtaine, relevées à l'écran par le fil du Mac) ; les autres
// n'ont pour l'instant que leur modèle de combat.

// fieldModel : espèce (numéro national) -> modèle de carte. Numéros de modèle seulement (rien du jeu).
// Départagés sur captures rapprochées par le fil du Mac le 01/12. Laissé de côté : 0x1011 (Chevroum ?).
// 0x1005, 0x1012, 0x1018 à 0x101A : personnage de remplacement.
var fieldModel = map[uint16]uint16{
	198: 0x1000, // Cornèbre
	660: 0x1001, // Excavarenne
	718: 0x1002, // Zygarde
	667: 0x1003, // Hélionceau
	672: 0x1004, // Chevroum
	673: 0x1008, // Cabriolaine
	183: 0x1013, // Marill
	717: 0x1016, // Yveltal (très grand)
	111: 0x1006, // Rhinocorne
	473: 0x1007, // Mammochon
	448: 0x1009, // Lucario
	676: 0x100A, // Couafarel
	661: 0x100B, // Passerouge
	143: 0x100C, // Ronflex
	677: 0x100D, // Psystigri
	131: 0x100E, // Lokhlass
	460: 0x1010, // Blizzaroi
	716: 0x1015, // Xerneas
	150: 0x1017, // Mewtwo
}

// FormKey : clé des modèles convertis (espèce<<8 | forme).
func FormKey(species uint16, form uint8) uint32 { return uint32(species)<<8 | uint32(form) }

// followerModel : modèle du Pokémon qui suit (premier Pokémon de l'équipe ni œuf ni K.O.), 0 si aucun
// ou s'il n'a pas de modèle. Le modèle de carte du jeu passe d'abord ; sinon son modèle de combat
// converti (conv, voir battlemodel), de sa forme ou à défaut de la forme normale.
func followerModel(team []azrpc.Mon, conv map[uint32]uint16) uint16 {
	for _, m := range team {
		if m.Egg || m.HP == 0 || m.Species == 0 {
			continue
		}
		if f := fieldModel[m.Species]; f != 0 {
			return f
		}
		if c := conv[FormKey(m.Species, m.Form)]; c != 0 {
			return c
		}
		return conv[FormKey(m.Species, 0)]
	}
	return 0
}

// followerWhy : qui doit suivre le joueur, ou pourquoi personne (pour le journal).
func followerWhy(team []azrpc.Mon, want uint16, models map[uint16][]byte) string {
	lead := -1
	for i, m := range team {
		if !m.Egg && m.HP > 0 && m.Species != 0 {
			lead = i
			break
		}
	}
	switch {
	case len(team) == 0:
		return "aucun (équipe vide ou pas encore lue)"
	case lead < 0:
		return "aucun (pas de Pokémon en état de se battre)"
	case want == 0:
		return fmt.Sprintf("aucun (premier Pokémon valide, espèce %d, sans modèle de carte ; préparez les modèles dans la fenêtre Coop)", team[lead].Species)
	case models[want] == nil:
		return fmt.Sprintf("aucun (modèle %04X absent de votre jeu)", want)
	}
	why := fmt.Sprintf("espèce %d (modèle %04X)", team[lead].Species, want)
	if lead > 0 {
		why += fmt.Sprintf(", le Pokémon de tête est K.O. ou bloqué (espèce %d)", team[0].Species)
	}
	return why
}

// FollowerBudget : mémoire du jeu permise aux modèles convertis chargés sur une carte. Mesure du Mac
// le 01/12 (Route 2, X) : 3,43 Mo chargés sans souci, gel du jeu à 4,27 Mo. Les entrées restent dans
// la table de la carte (et en mémoire) jusqu'à sa remise à zéro ; aucun déchargement connu. Marge large,
// les grandes villes laissant sans doute moins de place.
const FollowerBudget = 2 << 20

// unknownCost : taille supposée d'un modèle converti de taille inconnue.
const unknownCost = 2 << 20

// convertedFits : le modèle want peut-il être chargé sans dépasser budget ? cost donne la taille des
// modèles convertis (absents : modèles du jeu, gratuits) ; loaded : modèles de la table de la carte.
func convertedFits(loaded []uint16, cost map[uint16]int, want uint16, budget int) (ok bool, used int) {
	size := func(m uint16) int {
		c, conv := cost[m]
		if conv && c <= 0 {
			c = unknownCost
		}
		return c
	}
	for _, m := range loaded {
		if m == want {
			return true, 0
		}
		used += size(m)
	}
	return used+size(want) <= budget, used
}

// Modèles convertis : coop peut libérer ceux qu'il a chargés quand le Pokémon de tête change (déchargement
// relevé par le fil du Mac le 01/12). COUPÉ PAR DÉFAUT : même 2 s après la destruction de l'acteur, le
// jeu garde parfois une référence au modèle libéré (lectures à l'adresse 0 depuis 0x3CF278, 0x16861C) et
// gèle au combat suivant. Sans libération, seul le garde-fou mémoire s'applique. Une entrée de la table de la carte dont le modèle a été déchargé
// y reste écrite (les fiches du jeu pointent sur la table : rien n'est déplacé) ; elle sert au modèle
// suivant. « Chargé » se lit dans le gestionnaire de ressources, pas dans la table.

// releaseDelay : attente minimale entre la destruction du suiveur et la libération de son modèle
// (le fil du Mac attendait 1,3 s dans ses cycles sans gel ; une trentaine d'images au moins).
const releaseDelay = 2 * time.Second

// settleDelay : après un changement de carte, le joueur doit avoir la main depuis ce délai avant tout
// appel au jeu (création, chargement de modèle). 1 s au départ (gel d'Illumis, 01/12), 0,5 s depuis
// que la tournée du Mac n'a montré aucun appel refusé ni gel : la vraie garde est Calm.
const settleDelay = 500 * time.Millisecond

// modelRAM : ce dont la gestion des modèles convertis a besoin du jeu (azrpc.Client).
type modelRAM interface {
	LoadedModels() ([]uint16, error)
	ResidentModels() (map[uint16]bool, error)
	UnloadModel(model uint16) error
}

// releaseConverted décharge les modèles convertis chargés, sauf keep.
func releaseConverted(g modelRAM, cost map[uint16]int, keep uint16, logf func(string, ...any)) error {
	res, err := g.ResidentModels()
	if err != nil {
		return err
	}
	for m := range res {
		if _, conv := cost[m]; !conv || m == keep {
			continue
		}
		if err := g.UnloadModel(m); err != nil {
			return fmt.Errorf("modèle %04X non libéré : %w", m, err)
		}
		logf("Pokémon qui suit : modèle %04X libéré", m)
	}
	return nil
}

// prepareConverted, avant de charger le modèle converti want : décharge les autres modèles convertis,
// vérifie la mémoire, et choisit la place : -1 si want est déjà chargé ou s'il faut ajouter une entrée,
// sinon l'index d'une entrée de modèle converti déchargé (la sienne d'abord).
// Sans release, rien n'est déchargé : seule la mémoire est vérifiée.
func prepareConverted(g modelRAM, cost map[uint16]int, want uint16, budget int, release bool, logf func(string, ...any)) (int, bool, int, error) {
	if release {
		if err := releaseConverted(g, cost, want, logf); err != nil {
			return -1, false, 0, err
		}
	}
	table, err := g.LoadedModels()
	if err != nil {
		return -1, false, 0, err
	}
	res, err := g.ResidentModels()
	if err != nil {
		return -1, false, 0, err
	}
	var live []uint16
	for m := range res {
		live = append(live, m)
	}
	ok, used := convertedFits(live, cost, want, budget)
	if !ok || res[want] {
		return -1, ok, used, nil
	}
	at := -1
	for i, m := range table {
		if _, conv := cost[m]; !conv || res[m] {
			continue
		}
		if m == want {
			return i, true, used, nil
		}
		if at < 0 {
			at = i
		}
	}
	return at, true, used, nil
}

// Modes où le héros ne marche pas (octet d'animation du héros, acteur+0x4E, PlayerState.Anim), relevés
// par le Mac le 01/12 (X 1.0, Flusselles et Route 7) :
//   - hideAnims : le suiveur disparaît et revient derrière le joueur dès qu'il marche de nouveau. Vélo :
//     8 arrêt sur le vélo, 9 en roulant, 11 freinage, 6 descente (aussi en quittant l'eau). Surf : 140
//     tout du long (plage de Yantreizh). Montures (Rhinocorne, Mammochon, Chevroum, Cabriolaine,
//     Lokhlass de Fluviatile) pas encore relevées ;
//   - runAnims : il suit en courant. Rollers : 17 patinage, 12 glisse, 24 patinage lent.
//
// COOP_SUIVEUR_CACHE et COOP_SUIVEUR_COURSE (nombres séparés par des virgules) en ajoutent sans
// recompiler.
var (
	hideAnims = withAnims(map[uint16]bool{6: true, 8: true, 9: true, 11: true, 140: true}, os.Getenv("COOP_SUIVEUR_CACHE"))
	runAnims  = withAnims(map[uint16]bool{12: true, 17: true, 24: true}, os.Getenv("COOP_SUIVEUR_COURSE"))
)

// walkAnims : animations du héros à pied, connues : 2 arrêt, 4 marche, 5 course ; 7 (butée, passage de
// porte), 102 et 103 (brefs, à l'arrêt, dehors comme dedans) ne sont pas des modes de déplacement.
var walkAnims = map[uint16]bool{2: true, 4: true, 5: true, 7: true, 102: true, 103: true}

func withAnims(m map[uint16]bool, extra string) map[uint16]bool {
	for v := range parseAnims(extra) {
		m[v] = true
	}
	return m
}

func parseAnims(s string) map[uint16]bool {
	m := map[uint16]bool{}
	for _, f := range strings.Split(s, ",") {
		if v, err := strconv.ParseUint(strings.TrimSpace(f), 10, 8); err == nil {
			m[uint16(v)] = true
		}
	}
	return m
}

// landDelay : le joueur doit marcher depuis ce délai pour que le suiveur caché revienne (pas de retour
// éclair entre deux mouvements de Surf).
const landDelay = 500 * time.Millisecond

// hiddenPos : sous le sol, hors de vue (comme le fantôme rangé).
func hiddenPos(p [3]float32) [3]float32 { return [3]float32{p[0], p[1] - 3000, p[2]} }

// followDist : une case (les cases font 18 unités : voir NEAR) ; teleport : saut qui n'est pas une
// marche (porte, carte, vol).
const (
	followDist = 18
	teleport   = 60
)

// trail : chemin récent d'un personnage.
type trail struct {
	pts [][3]float32 // du plus ancien au plus récent
}

func hdist(a, b [3]float32) float64 {
	return math.Hypot(float64(a[0]-b[0]), float64(a[2]-b[2]))
}

// reset : le personnage vient d'apparaître (ou de sauter) : le suiveur se place une case derrière lui,
// à l'opposé de là où il regarde (lacet : 0 = bas (+z), pi/2 = droite (+x)).
func (t *trail) reset(pos [3]float32, yaw float32) {
	back := [3]float32{pos[0] - followDist*float32(math.Sin(float64(yaw))), pos[1], pos[2] - followDist*float32(math.Cos(float64(yaw)))}
	t.pts = [][3]float32{back, pos}
}

// push ajoute la position courante (ignorée si elle n'a presque pas bougé).
func (t *trail) push(pos [3]float32, yaw float32) {
	if len(t.pts) == 0 {
		t.reset(pos, yaw)
		return
	}
	last := t.pts[len(t.pts)-1]
	switch d := hdist(last, pos); {
	case d > teleport:
		t.reset(pos, yaw)
		return
	case d < 0.5:
		return
	}
	t.pts = append(t.pts, pos)
	// Garder un peu plus que la longueur utile.
	total := 0.0
	for i := len(t.pts) - 1; i > 0; i-- {
		total += hdist(t.pts[i], t.pts[i-1])
		if total > 3*followDist {
			t.pts = append([][3]float32{}, t.pts[i-1:]...)
			break
		}
	}
}

// behind : place du suiveur, une case derrière sur le chemin, et son lacet (tourné vers le personnage).
func (t *trail) behind() (pos [3]float32, yaw float32, ok bool) {
	if len(t.pts) < 2 {
		return pos, 0, false
	}
	head := t.pts[len(t.pts)-1]
	left := float64(followDist)
	pos = t.pts[0]
	for i := len(t.pts) - 1; i > 0; i-- {
		a, b := t.pts[i], t.pts[i-1]
		d := hdist(a, b)
		if d >= left {
			f := float32(left / d)
			pos = [3]float32{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f, a[2] + (b[2]-a[2])*f}
			break
		}
		left -= d
	}
	dx, dz := float64(head[0]-pos[0]), float64(head[2]-pos[2])
	if dx == 0 && dz == 0 {
		return pos, 0, true
	}
	return pos, float32(math.Atan2(dx, dz)), true
}

// place : place du suiveur selon le mode des rues d'Illumis (railMode), en coordonnées du monde :
// derrière (par défaut), à côté (une case en travers de la marche, à droite pour "cote", à gauche pour
// "cote-autre") ou devant (une case devant). Même lacet que derrière (sens de la marche).
func (t *trail) place(mode string) (pos [3]float32, yaw float32, ok bool) {
	pos, yaw, ok = t.behind()
	if !ok || mode == "" || mode == "derriere" {
		return
	}
	head := t.pts[len(t.pts)-1]
	dx, dz := head[0]-pos[0], head[2]-pos[2]
	n := float32(math.Hypot(float64(dx), float64(dz)))
	if n < 1 {
		return // pas encore de sens de marche : derrière
	}
	dx, dz = dx/n*followDist, dz/n*followDist
	switch mode {
	case "cote":
		return [3]float32{head[0] - dz, head[1], head[2] + dx}, yaw, true
	case "cote-autre":
		return [3]float32{head[0] + dz, head[1], head[2] - dx}, yaw, true
	case "devant":
		return [3]float32{head[0] + dx, head[1], head[2] + dz}, yaw, true
	}
	return
}

// quietDelay : calme demandé après un menu, un dialogue ou une scène avant de toucher à nos personnages.
const quietDelay = time.Second

// loadQuiet : en plus de quietDelay, temps sans aucune création après un combat ou un (re)chargement de
// carte (le jeu y relit le script de la zone ; proposition du Mac après le gel du 02/12).
const loadQuiet = 2 * time.Second

// friendFollowerOn : Pokémon qui suit l'ami derrière son fantôme (01/12) ; COOP_SUIVEUR_AMI=0 le coupe.
var friendFollowerOn = os.Getenv("COOP_SUIVEUR_AMI") != "0"

// useRailFiches : personnages placés en recopiant des fiches de rail (essai S1 du Mac) plutôt que par
// position du monde. Coupé par défaut depuis le relevé du Mac du 01/12 au soir : en zone 67, le suiveur
// et l'ami placés par position du monde (+0x114) sont justes, et seuls les héros sont sur des rails.
// COOP_RAIL_FICHES=1 pour comparer (place de la Tour, zone 69).
var useRailFiches = os.Getenv("COOP_RAIL_FICHES") == "1"

// railTrail : chemin récent du héros sur les rails d'Illumis : à chaque point, sa position dans le monde
// et une copie de ses fiches de rail. Le suiveur reçoit les fiches d'un point passé, une case derrière
// sur le chemin réellement pris (sens de marche, carrefours et écart latéral compris).
type railTrail struct {
	pts []railPt
}

type railPt struct {
	pos  [3]float32
	data []byte
}

func (t *railTrail) push(pos [3]float32, data []byte) {
	if n := len(t.pts); n > 0 {
		switch d := hdist(t.pts[n-1].pos, pos); {
		case d > teleport:
			t.pts = nil
		case d < 0.5:
			return
		}
	}
	t.pts = append(t.pts, railPt{pos, data})
	total := 0.0
	for i := len(t.pts) - 1; i > 0; i-- {
		total += hdist(t.pts[i].pos, t.pts[i-1].pos)
		if total > 3*followDist {
			t.pts = append([]railPt{}, t.pts[i-1:]...)
			break
		}
	}
}

// railMode : place du suiveur dans les rues à rails d'Illumis, où la caméra est derrière le héros et le
// suiveur une case derrière se trouve entre elle et le héros (relevé du Mac, 01/12). À comparer en jeu
// avant de choisir (COOP_SUIVEUR_RAIL) : "" ou "derriere" une case derrière (par défaut), "cote" une
// case à côté, "cote-autre" à côté de l'autre côté du rail, "devant" une case devant.
var railMode = os.Getenv("COOP_SUIVEUR_RAIL")

// place : fiches où poser le suiveur selon le mode (nil si rien de lisible).
func (t *railTrail) place(now []byte, mode string) []byte {
	switch mode {
	case "cote":
		return azrpc.RailSide(now, 1)
	case "cote-autre":
		return azrpc.RailSide(now, -1)
	case "devant":
		if r := azrpc.RailAhead(now, t.behind(now)); r != nil {
			return r
		}
	}
	return t.behind(now)
}

// behind : fiches du premier point au moins une case derrière le héros ; sinon (le héros n'a pas
// encore assez marché) ses fiches actuelles reculées d'une case ; nil si on n'a rien de lisible.
func (t *railTrail) behind(now []byte) []byte {
	total := 0.0
	for i := len(t.pts) - 1; i > 0; i-- {
		total += hdist(t.pts[i].pos, t.pts[i-1].pos)
		if total >= followDist {
			return t.pts[i-1].data
		}
	}
	return azrpc.RailShift(now, -1)
}

func railModeName() string {
	if railMode == "" {
		return "derriere"
	}
	return railMode
}

// buildRev : commit du dépôt dont ce programme a été construit (« ? » si inconnu), pour savoir dans un
// journal quel code tournait.
func buildRev() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "?"
	}
	rev, mod := "?", ""
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
			if len(rev) > 7 {
				rev = rev[:7]
			}
		case "vcs.modified":
			if s.Value == "true" {
				mod = " modifié"
			}
		}
	}
	return rev + mod
}
