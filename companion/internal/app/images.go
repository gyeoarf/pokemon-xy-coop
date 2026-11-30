package app

import (
	"encoding/base64"
	"fmt"
	"image"
	"sort"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// Images du jeu pour le plugin (icônes de l'écran d'équipe de l'ami). Elles sont lues dans le jeu du
// joueur, sur sa machine (Player.Icon, réglé au démarrage), et envoyées au plugin par le lien local :
//   IMG <clé> <l> <h>, puis IMGD <clé> <base64> (RGBA8, lignes de haut en bas), puis IMGE <clé>.

const imageChunk = 600 // caractères base64 par ligne (le plugin accepte 1023)

func imageLines(key string, img *image.NRGBA) []string {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	raw := make([]byte, 0, 4*w*h)
	for y := 0; y < h; y++ {
		o := y * img.Stride
		raw = append(raw, img.Pix[o:o+4*w]...)
	}
	b := base64.StdEncoding.EncodeToString(raw)
	out := []string{fmt.Sprintf("IMG %s %d %d", key, w, h)}
	for i := 0; i < len(b); i += imageChunk {
		out = append(out, "IMGD "+key+" "+b[i:min(i+imageChunk, len(b))])
	}
	return append(out, "IMGE "+key)
}

// sendIcons envoie au plugin les icônes de l'équipe qu'il n'a pas encore reçues dans cette session et
// renvoie les lignes FMONI (icône de chaque emplacement), à envoyer après FTEAM/FMON.
func (p *Player) sendIcons(team []proto.TeamMon) []string {
	if p.Icon == nil {
		return nil
	}
	var slots []string
	for i, m := range team {
		key, img := p.Icon(m)
		if img == nil {
			continue
		}
		slots = append(slots, fmt.Sprintf("FMONI %d %s", i, key))
		p.mu.Lock()
		if p.iconsSent == nil {
			p.iconsSent = map[string]bool{}
		}
		done := p.iconsSent[key]
		p.iconsSent[key] = true
		p.mu.Unlock()
		if done {
			continue
		}
		for _, l := range imageLines(key, img) {
			p.br.SendRaw(l)
		}
	}
	return slots
}

// sendUI envoie les images d'interface du jeu (cartes, barres, pastilles) : clés « ui:<nom du jeu> ».
func (p *Player) sendUI() {
	names := make([]string, 0, len(p.UI))
	for n := range p.UI {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, l := range imageLines("ui:"+n, p.UI[n]) {
			p.br.SendRaw(l)
		}
	}
}
