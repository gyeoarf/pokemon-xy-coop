// Package gameimg : images de l'écran d'équipe lues dans le jeu du joueur, sur sa machine, à chaque
// lancement de coop (icônes des Pokémon, cartes, barres, pastilles). Rien n'est copié ni distribué :
// les images vont seulement au plugin du joueur, par le lien local.
//
// Emplacements trouvés dans X 1.0 le 30/11 [V] (table des icônes : même adresse dans Y 1.0) :
//   - icônes : a/0/9/3 (GARC, LZ11, BCLIM 40x30 à palette), numéro donné par une table du code du jeu ;
//   - écran d'équipe, écran du bas : a/0/0/2 entrée 1 (paquet à noms : pokelist_0, pokelist_select…) ;
//   - barres et pastilles : a/2/3/9, un sous-fichier par langue (ja, en, fr, it, de, es, ko, vérifié [V]) ;
//   - objet tenu : a/0/9/7 ; chromatique et Poké Ball : a/0/9/8.
package gameimg

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gfx"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

// Images de l'interface envoyées au plugin, par nom de fichier du jeu (sans .bclim).
var uiWanted = map[string]bool{
	"pokelist_0": true, "pokelist_select": true, "pokelist_base": true, "pokelist_base_top": true,
	"pokelist_bg": true, "item_bg": true,
	"hp_bar": true, "hp_bar_filler": true, "dead_icon": true,
	"sick_icon_01_mahi": true, "sick_icon_02_nemuri": true, "sick_icon_03_koori": true,
	"sick_icon_04_yakedo": true, "sick_icon_05_doku": true, "sick_icon_06_dokudoku": true,
	"item_hold_icon": true, "rare_icon": true,
	// Menu d'un joueur du PSS (a/0/5/8, selectmenu_lower.bclyt) : menu A devant l'ami.
	"pss_bg": true, "pss_icon_base": true, "pss_profile_icon": true, "pss_commu_icon": true,
	"pss_promo_icon": true, "pss_koukan_icon": true, "pss_taisen_icon": true, "pss_asist_icon": true,
	"icon_efect": true, "window_lt": true, "window_ld": true, "return_pss": true, "line": true,
	// Cadre des fiches du menu (wnd1 : coins button_lt / button_ld, intérieur button_c étiré).
	"button_lt": true, "button_ld": true, "button_c": true,
	// Fenêtre de choix des dialogues (a/1/6/6, list_menu.bclyt) : cadre et curseur de l'invite.
	"cursor": true, "menu_win_lu": true,
	// Panneau du nom de lieu (a/0/6/6, place_name.bclyt) : ligne d'état de coop.
	"panel00": true, "panel01": true,
	// Résumé d'un Pokémon (a/0/0/0) : écran du haut de l'équipe de l'ami. Plaque du nom, filigrane de
	// Poké Ball, fond des caractéristiques, plaques et cadre des attaques. Pas upper_back (400 x 240,
	// 384 Ko sur les 2 Mo d'images du plugin) : le fond reprend celui de l'écran du bas.
	"text_base": true, "bg_ballmark": true, "para_bg1": true, "para_bg2": true, "waza_plate": true,
	"waza_base_lt": true, "waza_base_lb": true, "waza_base_line": true, "waza_base_c": true,
}

// Ordre des sous-fichiers par langue dans a/2/3/9 (vérifié sur hp_bar et les pastilles).
var langSub = map[string]int{"ja": 0, "en": 1, "fr": 2, "it": 3, "de": 4, "es": 5, "ko": 6}

// Polices du jeu, trouvées dans X 1.0 le 30/11 [V] (a/1/8/5, positions depuis le début du fichier) :
// FontSpec = texte courant (cbf_std_kujira : nom et sexe des cartes, cellule 24x30, A4) ;
// OutlineFontSpec = petite police des chiffres (niveau et PV : blanc cerné de noir dans les pixels,
// cellule 13x11, RGBA4 ; chiffres, « / » et quelques signes seulement ; six copies identiques suivent).
// Format « chemin[:entrée[:sous-fichier]][@position] ». Les variables d'environnement COOP_POLICE et
// COOP_POLICE_CONTOUR les remplacent pour essayer sans recompiler (COOP_POLICE_RETOURNEE=1 : feuilles
// retournées).
var FontSpec, OutlineFontSpec = "a/1/8/5@216", "a/1/8/5@3241664"

// LevelMarkHeight : hauteur de cellule (px) du « N. » écrit avec la police courante cernée de noir,
// pour des capitales de la hauteur des chiffres (≈ 9 px) [H, à régler avec romgfx -ecran-equipe].
var LevelMarkHeight = 14

type Source struct {
	lang        string
	Font        *gfx.Font // nil : le plugin écrit avec sa propre police
	OutlineFont *gfx.Font // police à contour (niveau, PV) ; nil : contour ajouté à Font
	table       *romread.IconTable
	icons       [][]byte // entrées de a/0/9/3 (compressées)
	mu          sync.Mutex
	cache       map[int]*image.NRGBA
	UI          map[string]*image.NRGBA
}

// Load lit le jeu du joueur. Une partie absente n'empêche pas le reste (icônes sans textures, etc.) ;
// l'erreur renvoyée résume ce qui manque.
func Load(romPath, lang string) (*Source, error) {
	r, err := romread.Open(romPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	s := &Source{lang: lang, cache: map[int]*image.NRGBA{}, UI: map[string]*image.NRGBA{}}
	var miss []string
	if code, err := r.Code(); err != nil {
		miss = append(miss, "code : "+err.Error())
	} else if s.table, err = romread.FindIconTable(code); err != nil {
		miss = append(miss, err.Error())
	}
	if d, err := r.ReadFile("a/0/9/3"); err != nil {
		miss = append(miss, err.Error())
	} else if s.icons, err = romread.Garc(d); err != nil {
		miss = append(miss, "icônes : "+err.Error())
	}
	sub := langSub[lang]
	for _, src := range []struct {
		path  string
		entry int
		sub   int
	}{{"a/0/0/2", 1, 0}, {"a/2/3/9", 0, sub}, {"a/0/9/7", -1, 0}, {"a/0/9/8", -1, 0},
		{"a/0/5/8", 0, 0}, {"a/1/6/6", 0, 0}, {"a/0/6/6", 0, 0}, {"a/0/0/0", -1, 0}} {
		if err := s.loadUI(r, src.path, src.entry, src.sub); err != nil {
			miss = append(miss, src.path+" : "+err.Error())
		}
	}
	flip := os.Getenv("COOP_POLICE_RETOURNEE") == "1"
	for _, ff := range []struct {
		spec, env string
		dst       **gfx.Font
	}{{FontSpec, "COOP_POLICE", &s.Font}, {OutlineFontSpec, "COOP_POLICE_CONTOUR", &s.OutlineFont}} {
		spec := ff.spec
		if v := os.Getenv(ff.env); v != "" {
			spec = v
		}
		if spec == "" {
			continue
		}
		if f, err := loadFont(r, spec, flip); err != nil {
			miss = append(miss, "police "+spec+" : "+err.Error())
		} else {
			*ff.dst = f
		}
	}
	if s.table == nil || s.icons == nil {
		s.table, s.icons = nil, nil
	}
	if len(miss) > 0 {
		return s, errors.New(strings.Join(miss, " ; "))
	}
	return s, nil
}

// LoadIcons lit seulement les icônes des Pokémon (fenêtre Coop X/Y : registre du Soul Link).
func LoadIcons(romPath string) (*Source, error) {
	r, err := romread.Open(romPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	s := &Source{cache: map[int]*image.NRGBA{}, UI: map[string]*image.NRGBA{}}
	code, err := r.Code()
	if err != nil {
		return nil, err
	}
	if s.table, err = romread.FindIconTable(code); err != nil {
		return nil, err
	}
	d, err := r.ReadFile("a/0/9/3")
	if err != nil {
		return nil, err
	}
	if s.icons, err = romread.Garc(d); err != nil {
		return nil, err
	}
	return s, nil
}

// loadUI lit les images voulues d'un fichier : une entrée précise (entry >= 0, sous-fichier sub) ou
// toutes les entrées (entry < 0).
func (s *Source) loadUI(r *romread.Rom, p string, entry, sub int) error {
	d, err := r.ReadFile(p)
	if err != nil {
		return err
	}
	var blobs [][]byte
	if entry >= 0 {
		subs, err := romread.GarcEntry(d, entry)
		if err != nil {
			return err
		}
		if sub >= len(subs) {
			sub = 0
		}
		blobs = subs[sub : sub+1]
	} else if blobs, err = romread.Garc(d); err != nil {
		return err
	}
	var packs [][]byte
	for _, b := range blobs {
		b = gfx.MaybeDecompress(b)
		if items, err := gfx.TM(b); err == nil { // conteneur « TM » de paquets (a/0/6/6)
			packs = append(packs, items...)
		} else {
			packs = append(packs, b)
		}
	}
	for _, b := range packs {
		files, err := gfx.Pack(b)
		if err != nil {
			continue
		}
		for _, f := range files {
			name := strings.TrimSuffix(path.Base(f.Name), ".bclim")
			if !uiWanted[name] || s.UI[name] != nil {
				continue
			}
			t, err := gfx.ParseLIM(f.Data)
			if err != nil {
				continue
			}
			if img, err := t.Decode(false); err == nil {
				s.UI[name] = img
			}
		}
	}
	return nil
}

// HasIcons : la table et les icônes ont été trouvées.
func (s *Source) HasIcons() bool { return s != nil && s.table != nil }

// Icon renvoie le numéro et l'image de l'icône d'un Pokémon (gender : 0 mâle, 1 femelle, 2 asexué).
func (s *Source) Icon(species, form, gender int, egg bool) (int, *image.NRGBA) {
	if !s.HasIcons() {
		return 0, nil
	}
	n := s.table.Icon(species, form, gender, egg)
	s.mu.Lock()
	defer s.mu.Unlock()
	if img, ok := s.cache[n]; ok {
		return n, img
	}
	var img *image.NRGBA
	if n > 0 && n < len(s.icons) && s.icons[n] != nil {
		if t, err := gfx.ParseLIM(gfx.MaybeDecompress(s.icons[n])); err == nil {
			img, _ = t.Decode(false)
		}
	}
	s.cache[n] = img
	return n, img
}

func (s *Source) String() string {
	if s == nil {
		return "aucune image du jeu"
	}
	return fmt.Sprintf("icônes : %v, images d'interface : %d, police du jeu : %v, police à contour : %v", s.HasIcons(), len(s.UI), s.Font != nil, s.OutlineFont != nil)
}

// loadFont lit la police à l'emplacement spec (voir FontSpec).
func loadFont(r *romread.Rom, spec string, flip bool) (*gfx.Font, error) {
	off := 0
	if at := strings.LastIndex(spec, "@"); at >= 0 {
		if _, err := fmt.Sscan(spec[at+1:], &off); err != nil {
			return nil, err
		}
		spec = spec[:at]
	}
	parts := strings.Split(spec, ":")
	d, err := r.ReadFile(parts[0])
	if err != nil {
		return nil, err
	}
	if len(parts) > 1 {
		var e, sub int
		fmt.Sscan(parts[1], &e)
		if len(parts) > 2 {
			fmt.Sscan(parts[2], &sub)
		}
		subs, err := romread.GarcEntry(d, e)
		if err != nil {
			return nil, err
		}
		if sub >= len(subs) {
			return nil, errors.New("sous-fichier absent")
		}
		d = subs[sub]
	}
	d = gfx.MaybeDecompress(d)
	if off < 0 || off >= len(d) {
		return nil, errors.New("position hors du fichier")
	}
	return gfx.ParseFont(d[off:], flip)
}

// Text écrit un texte des cartes avec les polices du jeu : outline > 0 = niveau et PV (police à contour,
// taille d'origine ; à défaut, police courante cernée de noir), sinon police courante à la hauteur voulue.
func (s *Source) Text(text string, height, outline int) *image.NRGBA {
	if outline > 0 && s.OutlineFont != nil {
		// « N. » du niveau : glyphe propre à la langue dans la police des chiffres (N = « N. » en français
		// et en espagnol, L = « Lv. » ailleurs [H, vu dans la police : F I L M N]). Vu le 30/11 : le N de
		// X 1.0 sort vide ; on se rabat alors sur la police courante cernée de noir.
		t := text
		if t == "N." {
			t = "L"
			if s.lang == "fr" || s.lang == "es" {
				t = "N"
			}
		}
		if s.OutlineFont.Has(t) {
			if img := s.OutlineFont.Render(t, 0, 0); !gfx.Empty(img) {
				return img
			}
		}
		if text != "N." || s.Font == nil {
			return nil // le plugin écrit lui-même ce champ
		}
		return s.Font.Render(text, LevelMarkHeight, 1)
	}
	if s.Font == nil {
		return nil
	}
	return s.Font.Render(text, height, outline)
}
