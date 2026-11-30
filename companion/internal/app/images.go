package app

import (
	"encoding/base64"
	"fmt"
	"image"
	"sort"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gametext"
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
	var slots []string
	for i, m := range team {
		name := m.Name
		if m.Egg {
			if name = gametext.Species(0); name == "" || strings.HasPrefix(name, "n° ") {
				name = "Oeuf"
			}
		}
		slots = append(slots, p.textFields(i, m, name)...)
		if p.Icon == nil {
			continue
		}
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

// Champs de texte d'une carte rendus avec la police du jeu (FMONT <i> <champ> <clé>) : nom (blanc, teint
// en noir par le plugin), sexe (blanc, teint en bleu ou rose), niveau et PV (blancs cernés de noir).
// Tailles de la mise en page du jeu : nom et sexe 19 px, niveau et PV 16 px.
func (p *Player) textFields(i int, m proto.TeamMon, name string) []string {
	if p.Text == nil {
		return nil
	}
	type field struct {
		id, text      string
		size, outline int
	}
	fs := []field{{"nom", name, 19, 0}}
	if !m.Egg {
		if m.Gender < 2 {
			fs = append(fs, field{"sexe", map[uint8]string{0: "♂", 1: "♀"}[m.Gender], 19, 0})
		}
		fs = append(fs, field{"n", "N.", 16, 1}, field{"niv", fmt.Sprint(m.Level), 16, 1},
			field{"pv", fmt.Sprint(m.HP), 16, 1}, field{"slash", "/", 16, 1}, field{"pvmax", fmt.Sprint(m.HPMax), 16, 1})
	}
	var out []string
	for _, f := range fs {
		if f.text == "" {
			continue
		}
		key := fmt.Sprintf("txt:%d:%d:%x", f.size, f.outline, []byte(f.text))
		if len(key) > 60 {
			continue
		}
		p.mu.Lock()
		if p.iconsSent == nil {
			p.iconsSent = map[string]bool{}
		}
		done := p.iconsSent[key]
		p.iconsSent[key] = true
		p.mu.Unlock()
		if !done {
			img := p.Text(f.text, f.size, f.outline)
			if img == nil { // pas de rendu possible : le plugin écrit lui-même ce champ
				p.mu.Lock()
				delete(p.iconsSent, key)
				p.mu.Unlock()
				continue
			}
			for _, l := range imageLines(key, img) {
				p.br.SendRaw(l)
			}
		}
		out = append(out, fmt.Sprintf("FMONT %d %s %s", i, f.id, key))
	}
	return out
}
