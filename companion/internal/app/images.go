package app

import (
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"image"
	"os"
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
// Tailles de la mise en page du jeu : nom et sexe 19 px, niveau et PV 16 px ; détail de l'écran du haut
// (espèce si surnommé, nature, talent, objet, attaques att1 à att4) 15 px.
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
		// Écran du haut (détail du Pokémon choisi), 15 px : espèce si surnommé, nature, talent,
		// objet et attaques, chacun à sa place dans la mise en page du plugin.
		if sp := gametext.Species(m.Species); sp != name && !strings.HasPrefix(sp, "n° ") {
			fs = append(fs, field{"espece", sp, 15, 0})
		}
		if m.EC != 0 || len(m.Moves) > 0 {
			nat := ""
			if int(m.Nature) < len(natures) {
				nat = natures[m.Nature]
			}
			fs = append(fs, field{"nature", "Nature : " + gametext.Nature(m.Nature, nat), 15, 0},
				field{"talent", "Talent : " + gametext.Ability(m.Ability), 15, 0},
				field{"objet", "Objet : " + gametext.Item(m.Item), 15, 0})
			for k, mv := range m.Moves {
				if k < 4 {
					fs = append(fs, field{fmt.Sprintf("att%d", k+1), gametext.Move(mv), 15, 0})
				}
			}
		}
	}
	var out []string
	for _, f := range fs {
		if key := p.textImage(f.text, f.size, f.outline); key != "" {
			out = append(out, fmt.Sprintf("FMONT %d %s %s", i, f.id, key))
		}
	}
	return out
}

// textKey : clé d'un texte rendu avec la police du jeu (le texte en hexadécimal, ou une empreinte
// quand il est long : le plugin limite les clés à 63 caractères).
func textKey(text string, size, outline int) string {
	key := fmt.Sprintf("txt:%d:%d:%x", size, outline, []byte(text))
	if len(key) > 60 {
		h := fnv.New64a()
		h.Write([]byte(text))
		key = fmt.Sprintf("txt:%d:%d:h%016x", size, outline, h.Sum64())
	}
	return key
}

// textImage rend un texte avec la police du jeu et l'envoie au plugin s'il ne l'a pas déjà dans cette
// session. Renvoie sa clé, ou "" si le rendu est impossible (le plugin écrit alors lui-même).
func (p *Player) textImage(text string, size, outline int) string {
	if p.Text == nil || text == "" {
		return ""
	}
	key := textKey(text, size, outline)
	p.mu.Lock()
	if p.iconsSent == nil {
		p.iconsSent = map[string]bool{}
	}
	done := p.iconsSent[key]
	p.iconsSent[key] = true
	p.mu.Unlock()
	if done {
		return key
	}
	img := p.Text(text, size, outline)
	if img == nil {
		p.mu.Lock()
		delete(p.iconsSent, key)
		p.mu.Unlock()
		return ""
	}
	for _, l := range imageLines(key, img) {
		p.br.SendRaw(l)
	}
	return key
}

// Libellés du menu A (modèle : menu d'un joueur du PSS) et de l'invite, rendus avec la police du jeu :
// UITXT <id> <clé>. Tailles de selectmenu_lower.bclyt : titre et nom 19 px, libellés des boutons 15 px.
var menuLabels = []struct {
	id, text string
	size     int
}{
	{"titre", "Que voulez-vous faire ?", 19},
	{"equipe", "Équipe", 15}, {"messages", "Messages", 15}, {"emotes", "Emotes", 15},
	{"echange", "Échanges", 15}, {"soullink", "Soul Link", 15},
	{"touche", "A", 15}, // lettre de la touche A de l'invite (la police du jeu n'a pas le symbole)
}

func (p *Player) sendMenuLabels() {
	for _, l := range menuLabels {
		if k := p.textImage(l.text, l.size, 0); k != "" {
			p.br.Send("UITXT " + l.id + " " + k)
		}
	}
}

// sendBanner envoie le texte du panneau de lieu (modèle : place_name.bclyt, deux lignes 19 et 15 px)
// et le nom de l'ami (fiche du menu A, invite) : TOPI <clé ligne 1> [<clé ligne 2>], UITXT ami <clé>.
func (p *Player) sendBanner(line1, line2, friendName string) bool {
	k1 := p.textImage(line1, 19, 0)
	if k1 == "" {
		return false
	}
	if k2 := p.textImage(line2, 15, 0); k2 != "" {
		p.br.Send("TOPI " + k1 + " " + k2)
	} else {
		p.br.Send("TOPI " + k1)
	}
	if k := p.textImage(friendName, 19, 0); k != "" {
		p.br.Send("UITXT ami " + k)
	}
	return true
}

// sendSide envoie le texte court de la petite fenêtre du menu A (« Même carte », « En ligne » ou le
// nom du lieu de l'ami) : UITXT lieu <clé>, 15 px comme dans selectmenu_lower.
func (p *Player) sendSide(text string) {
	if k := p.textImage(text, 15, 0); k != "" {
		p.br.Send("UITXT lieu " + k)
	}
}

// notify affiche un message en jeu. Avec la police du jeu, il est d'abord rendu en image et annoncé
// par NOTE <clé> juste avant la ligne NOTIFY <texte> : le plugin l'affiche alors dans une fenêtre du
// jeu, sinon en notification simple. Les deux lignes partent ensemble (verrou noteMu).
func (p *Player) notify(text string) {
	if p.br == nil {
		return
	}
	if messageLevel() == "aucun" { // rien en jeu : dans la fenêtre Coop XY (bulle et journal)
		p.Log.Printf("@note %s", text)
		return
	}
	p.noteMu.Lock()
	defer p.noteMu.Unlock()
	lines := []string{text}
	if p.Text != nil {
		lines = wrapNote(text, func(s string) int {
			if img := p.Text(s, 15, 0); img != nil {
				return img.Bounds().Dx()
			}
			return 0
		})
	}
	var keys []string
	for _, l := range lines {
		k := p.textImage(l, 15, 0)
		if k == "" {
			keys = nil
			break
		}
		keys = append(keys, k)
	}
	if keys != nil {
		p.br.Send("NOTE " + strings.Join(keys, " "))
	}
	p.br.Send("NOTIFY " + text)
}

// notifyInfo : message de connexion ou de réglage (ami arrivé ou parti, Coop prêt, tirage posé…). En
// jeu seulement au niveau « tous » ; sinon dans le journal (fenêtre Coop XY) : chaque message dessiné
// fait tomber le jeu à 20 images/s pendant qu'il est affiché (mesuré sur le Mac le 02/12).
func (p *Player) notifyInfo(text string) {
	if messageLevel() == "tous" {
		p.notify(text)
		return
	}
	p.Log.Printf("@note %s", text)
}

// messageLevel : messages en jeu (COOP_MESSAGES) : « aucun » par défaut (décision de l'organisateur du
// 02/12 : tous les messages du mod dans la fenêtre Coop XY, le jeu reste fluide), « jeu » (Soul Link
// et discussion en jeu) ou « tous ».
func messageLevel() string {
	switch v := os.Getenv("COOP_MESSAGES"); v {
	case "tous", "jeu":
		return v
	}
	return "aucun"
}

// noteWidth : largeur (px) d'une ligne de notification ; noteLines : lignes au plus (le plugin en
// dessine trois, sinon il montre une notification simple).
const (
	noteWidth = 320
	noteLines = 3
)

// wrapNote coupe un texte en lignes d'au plus noteWidth px (mesurées avec la police du jeu), en
// équilibrant les lignes : le moins de lignes possible, puis la plus longue la plus courte possible.
func wrapNote(text string, width func(string) int) []string {
	words := strings.Fields(text)
	if len(words) == 0 || width(text) <= noteWidth {
		return []string{text}
	}
	best := []string{text}
	bestW := -1
	// Toutes les coupures en 2 puis 3 lignes (messages courts : peu de mots).
	for n := 2; n <= noteLines && bestW < 0; n++ {
		var try func(start, left int, acc []string)
		try = func(start, left int, acc []string) {
			if left == 1 {
				l := strings.Join(words[start:], " ")
				w := width(l)
				if w > noteWidth {
					return
				}
				for _, a := range acc {
					w = max(w, width(a))
				}
				if bestW < 0 || w < bestW {
					bestW, best = w, append(append([]string{}, acc...), l)
				}
				return
			}
			for end := start + 1; end <= len(words)-left+1; end++ {
				l := strings.Join(words[start:end], " ")
				if width(l) > noteWidth {
					break
				}
				try(end, left-1, append(acc, l))
			}
		}
		try(0, n, nil)
	}
	return best
}
