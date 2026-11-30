package pilot

import "math"

// Pokémon qui suit (en préparation, 30/11) : le premier Pokémon de l'équipe marche une case derrière
// le joueur, sur le chemin qu'il vient de prendre (comme dans les anciens jeux), et derrière le fantôme
// de l'ami chez l'autre joueur. Ce fichier ne fait que le calcul de la place ; la création du Pokémon
// sur la carte attend les relevés du jeu (modèle, chargement, animations).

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
