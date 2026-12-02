// Package proto définit le protocole réseau entre compagnons (version 1).
//
// Transport : WebSocket, une trame texte = un message JSON (enveloppe ci-dessous).
// Règles de compatibilité :
//   - Version = Major (champ "v" de l'enveloppe et "proto" du hello). Un Major différent
//     est refusé avec un message clair ("mettez à jour").
//   - Un type inconnu est ignoré (on peut ajouter des types sans casser les anciens).
//   - Un champ inconnu est ignoré (on peut enrichir un type sans casser les anciens).
//
// Deux familles de messages :
//   - « état » (state) : non fiable, seule la dernière valeur compte (position...).
//   - « événement » (event) : fiable, numéroté par émetteur, journalisé chez chaque joueur
//     et resynchronisé à la connexion (base du futur registre Soul Link sans serveur central).
package proto

import (
	"encoding/json"
	"fmt"
	"time"
)

const Version = 1

// Types de messages
const (
	THello     = "hello"      // client -> hôte : présentation
	TWelcome   = "welcome"    // hôte -> client : accepté, liste des joueurs
	TReject    = "reject"     // hôte -> client : refusé (version...)
	TPeerJoin  = "peer_join"  // hôte -> tous
	TPeerLeave = "peer_leave" // hôte -> tous
	TState     = "state"      // joueur -> autres (relayé), non fiable
	TEvent     = "event"      // joueur -> autres (relayé), fiable, journalisé
	TSyncReq   = "sync_req"   // demande des événements manquants
	TPing      = "ping"       // client -> hôte
	TPong      = "pong"       // hôte -> client
)

// Envelope : enveloppe commune à tous les messages.
type Envelope struct {
	V    int             `json:"v"`
	Type string          `json:"type"`
	From string          `json:"from,omitempty"` // identifiant du joueur émetteur (rempli par l'hôte au relais)
	TS   int64           `json:"ts"`             // horodatage émetteur, ms Unix
	Body json.RawMessage `json:"body,omitempty"`
}

type Hello struct {
	Proto   int    `json:"proto"`
	App     string `json:"app"`     // ex. "coop/0.1.0"
	PeerID  string `json:"peer_id"` // identifiant stable du joueur (gardé sur disque)
	Name    string `json:"name"`
	Game    string `json:"game"`     // "X", "Y" ou "" si inconnu
	GameVer int    `json:"game_ver"` // version du jeu (0 = 1.0)
	// Instance : tirée au hasard à chaque lancement du compagnon. Même peer_id et même instance =
	// le même compagnon qui se reconnecte ; même peer_id, autre instance = relance ou dossier copié.
	Instance string `json:"instance,omitempty"`
	// Pour la resynchronisation : dernier numéro d'événement connu, par émetteur.
	Known map[string]uint64 `json:"known,omitempty"`
}

type PeerInfo struct {
	PeerID string `json:"peer_id"`
	Name   string `json:"name"`
	Game   string `json:"game"`
}

type Welcome struct {
	Proto int        `json:"proto"`
	Peers []PeerInfo `json:"peers"`
	Host  string     `json:"host"` // peer_id de l'hôte
}

type Reject struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// State : état continu d'un joueur. Champs optionnels : seuls ceux présents sont à jour.
type State struct {
	Seq uint32 `json:"seq"` // compteur pour jeter les états périmés
	// Étape 1 (overworld) — rempli quand les adresses mémoire seront connues (spike 2).
	Zone *uint16     `json:"zone,omitempty"`
	Pos  *[3]float32 `json:"pos,omitempty"`
	Dir  *float32    `json:"dir,omitempty"`
	Anim *uint16     `json:"anim,omitempty"`
	// Rues d'Illumis : fiches de rail du héros en hexadécimal (voir azrpc.RailOf), vide ailleurs.
	Rail string `json:"rail,omitempty"`
	// Démo du spike 1 : stylet sur l'écran du bas.
	Touch   *[2]int `json:"touch,omitempty"`
	TouchUp bool    `json:"touch_up,omitempty"`
	// Étape 2 : équipe du joueur (dernière valeur connue, renvoyée régulièrement).
	Team []TeamMon `json:"team,omitempty"`
	// NoTeam : équipe vide (début de partie) ; « team » vide est omis par JSON.
	NoTeam bool `json:"no_team,omitempty"`
	// Étape 2 : apparence choisie par le joueur (renvoyée régulièrement et à chaque connexion).
	Look *Look `json:"look,omitempty"`
	// 0.9.9 : vitesse du jeu du joueur (1 = 100 %), pour régler l'animation de son fantôme chez l'ami.
	Speed float64 `json:"speed,omitempty"`
	// 01/12 : Pokémon qui suit montré (vrai) ou caché par le joueur ; absent = inconnu (montré).
	Follow *bool `json:"follow,omitempty"`
	// Pour mesurer la latence de bout en bout (bench).
	SentNs int64 `json:"sent_ns,omitempty"`
}

// Event : événement fiable. ID = (Origin, N), N croissant sans trou par émetteur.
type Event struct {
	Origin string          `json:"origin"`
	N      uint64          `json:"n"`
	Kind   string          `json:"kind"` // "chat", plus tard "encounter", "catch", "faint", "link"...
	At     int64           `json:"at"`   // ms Unix chez l'émetteur
	Data   json.RawMessage `json:"data,omitempty"`
}

type SyncReq struct {
	Known map[string]uint64 `json:"known"`
}

type Ping struct {
	T0 int64 `json:"t0"` // ns, horloge de l'émetteur
}

type Pong struct {
	T0 int64 `json:"t0"`
}

type Chat struct {
	Text string `json:"text"`
}

// Emote : événement « emote » (fiable). ID dans la liste Emotes ; inconnu = ignoré.
type Emote struct {
	ID string `json:"id"`
}

// Emotes : identifiant -> texte montré en jeu (police du plugin sans accents).
var Emotes = []struct{ ID, Text string }{
	{"salut", "fait coucou"},
	{"bravo", "applaudit"},
	{"merci", "dit merci"},
	{"oui", "dit oui"},
	{"non", "dit non"},
	{"attends", "demande d'attendre"},
	{"suis", "dit : suis-moi !"},
	{"rire", "rit"},
	{"gg", "dit : bien joue !"},
	{"aide", "appelle a l'aide"},
}

// EmoteText renvoie le texte d'une emote, ou "" si elle est inconnue.
func EmoteText(id string) string {
	for _, e := range Emotes {
		if e.ID == id {
			return e.Text
		}
	}
	return ""
}

// Look : apparence du héros choisie par le joueur.
//   - Model : modèle du personnage dans le jeu (celui de l'emplacement du joueur), toujours présent.
//   - Gender : 0 garçon, 1 fille, absent si inconnu.
//   - Outfit : tenue, octets bruts en hexadécimal (format défini par la lecture dans le jeu), absent si inconnue.
//   - OutfitEnd : suite de la tenue (compagnons 0.9.7 et plus), absente chez les plus anciens. Séparée
//     d'Outfit pour que les pilotes 0.9.x, qui veulent exactement la longueur d'Outfit, l'acceptent encore.
type Look struct {
	Model     uint16 `json:"model"`
	Gender    *uint8 `json:"gender,omitempty"`
	Outfit    string `json:"outfit,omitempty"`
	OutfitEnd string `json:"outfit_end,omitempty"`
}

// GhostLookLine : ligne GHOSTLOOK donnée au pilote local pour cette apparence.
func (l *Look) GhostLookLine() string {
	s := fmt.Sprintf("GHOSTLOOK %d", l.Model)
	if l.Outfit != "" {
		s += " " + l.Outfit
		if l.OutfitEnd != "" {
			s += " " + l.OutfitEnd
		}
	}
	return s
}

// Encode construit une enveloppe prête à envoyer.
func Encode(typ, from string, body any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Envelope{V: Version, Type: typ, From: from, TS: time.Now().UnixMilli(), Body: raw})
}

// MustEncode : comme Encode mais panique (pour des corps toujours sérialisables).
func MustEncode(typ, from string, body any) []byte {
	b, err := Encode(typ, from, body)
	if err != nil {
		panic(err)
	}
	return b
}

func Decode(b []byte) (Envelope, error) {
	var e Envelope
	err := json.Unmarshal(b, &e)
	return e, err
}

// TeamMon : un Pokémon de l'équipe, tel que montré à l'ami.
type TeamMon struct {
	Species uint16 `json:"sp"`
	Level   uint8  `json:"lv"`
	HP      uint16 `json:"hp"`
	HPMax   uint16 `json:"hpmax"`
	Status  uint32 `json:"st,omitempty"`
	Item    uint16 `json:"item,omitempty"`
	Name    string `json:"name"`
	// Champs complets (kit 0.6) : absents chez les anciens compagnons.
	EC      uint32   `json:"ec,omitempty"`      // constante de chiffrement : identifiant stable du Pokémon (Soul Link)
	Moves   []uint16 `json:"moves,omitempty"`   // attaques (numéros nationaux)
	Ability uint16   `json:"ability,omitempty"` // talent
	Nature  uint8    `json:"nature,omitempty"`
	Gender  uint8    `json:"gender,omitempty"` // 0 mâle, 1 femelle, 2 asexué
	Form    uint8    `json:"form,omitempty"`
	Shiny   bool     `json:"shiny,omitempty"`
	Ball    uint8    `json:"ball,omitempty"`
	MetLoc  uint16   `json:"met,omitempty"`    // lieu de rencontre (Soul Link : appariement par lieu)
	EggLoc  uint16   `json:"eggloc,omitempty"` // lieu où l'œuf a été reçu (0 sinon)
	Egg     bool     `json:"egg,omitempty"`
	HT      bool     `json:"ht,omitempty"` // échangé : son dresseur actuel n'est pas le dresseur d'origine (Soul Link : ne compte pas)
}
