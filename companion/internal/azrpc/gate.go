package azrpc

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/trace"
	"math"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Porte d'appel (X/Y 1.0) : un appel de la boucle principale du jeu (0x10682C) est détourné vers
// un petit code placé dans le remplissage de fin de .text. À chaque image il regarde une boîte
// aux lettres {drapeau, fonction, r0..r3} et exécute l'appel demandé sur le fil principal du jeu.
// Cela permet d'appeler les fonctions du jeu depuis l'extérieur : créer un personnage, changer
// son animation. Le plugin 3GX fera la même chose nativement.
const (
	gateSite   = 0x0010682C
	gateOrigBL = 0xEB000895 // bl 0x108A88
	gateTarget = 0x00108A88
	gateCave   = 0x0053BEE0
	gateMbox   = 0x0053BF80
	gateNewBL  = 0xEB10D5AB // bl 0x53BEE0

	fnAddNPC  = 0x003D41D8 // (gestionnaire, entrée de zone 0x30 octets, zone, 0) -> emplacement
	fnSetAnim = 0x00397524 // (acteur, animation) : 2 arrêt, 4 marche, 5 course
	npcMgr    = 0x08D01F5C
	// Place empruntée le temps des appels de création (entrée 0x30, puis apparence 0x50 à +0x40).
	// scratchOld (0x08D00650 + 0x30*24) n'est PAS libre : en zone 214 il tombe au milieu du script Pawn
	// de la zone, relu au retour d'un menu ou d'un combat (gel du 01/12). scratchFar, vers la fin du
	// tampon des données de zone, était vide dans les zones 214 et 259 (relevés du Mac, 02/12) : il est
	// pris seulement quand ses 0x90 octets sont à zéro sur la carte (vrai dans les 6 lieux mesurés le
	// 02/12) ; sinon aucune création sur cette carte (scratchOld tombait dans des données vivantes dans
	// 5 lieux sur 6). Les octets d'origine sont gardés et remis juste après chaque appel.
	scratchOld  = 0x08D00650 + 0x30*24
	scratchFar  = 0x08D01E00
	scratchSize = 0x90
	GhostID     = 0xF0
)

// gateCode (assemblé avec llvm-mc, source dans docs/porte-appel.s) : drapeau 1 = appeler ; drapeau 3 =
// appeler seulement si, à cet instant même et dans le jeu, aucun processus (scène, dialogue, menu,
// combat) ne tourne et que le joueur a la main (octets de Calm), sinon drapeau 4 (refusé). Calm, lu par
// RPC, peut dater de plusieurs images quand le jeu va vite (amis à 400 %, 02/12) : le jeu revérifie.
const gateCode = "1f502de974c09fe500009ce5010050e30800000a030050e31200001a60109fe5002091e50c30d1e5032092e10400a01300008c150b00001a0200a0e300008ce504409ce508009ce50c109ce510209ce514309ce534ff2fe120c09fe518008ce50000a0e300008ce51c009ce5010080e21c008ce51f50bde800c09fe520f09ce580bf53001c70c608"

// Porte tenue par le plugin (plan « ami dans le plugin », étape 3a) : le plugin,
// prévenu par la ligne PORTE, détourne lui-même la fonction de boucle et celle du chargement de carte.
// Il écrit dans la boîte, à chaque tour, plugMagic en +0x24 et l'adresse d'une place à lui en +0x28
// (+0x2C raison du dernier refus : 1 processus, 2 main retirée, 3 carte chargée il y a moins de 2 s ;
// rien au-delà de +0x2F). Il n'exécute les appels que si la porte du
// compagnon n'est pas posée (site d'origine) : InstallGate la retire quand le plugin est prêt.
const (
	plugMagic  = 0x47554C50
	plugOffset = 0x24
)

// PluginGateWanted : porte tenue par le plugin, par défaut depuis 0.9.36 (vue marcher sur le Mac le
// 03/12, décision de l'organisateur) ; COOP_PORTE_PLUGIN=0 revient à la porte du compagnon. Sans
// plugin prêt (pas relié, ancien plugin), la porte du compagnon est posée comme avant.
var PluginGateWanted = os.Getenv("COOP_PORTE_PLUGIN") != "0"

// PluginCreate : avec la porte du plugin, créations faites par le plugin dans sa propre mémoire
// (étape 3b), par défaut depuis 0.9.36 ; COOP_CREATION_PLUGIN=0 revient à la place empruntée.
var PluginCreate = os.Getenv("COOP_CREATION_PLUGIN") != "0"

// plugScratch : place des créations quand le plugin les fait (étape 3b) : virtBase, sinon 0 (place
// empruntée dans la zone). Le RPC d'Azahar n'écrit pas dans la mémoire du plugin (0x07…, relevé du Mac
// le 03/12) : la place est une copie tenue ici (virtBuf), envoyée au plugin avec l'appel (PluginCall),
// qui la recopie dans sa mémoire juste avant l'appel, dans le fil du jeu.
var plugScratch atomic.Uint32

// plugLoops : compteur des tours lu à la dernière pose de la porte du plugin (relance du jeu vue).
var plugLoops atomic.Uint32

// Place virtuelle : adresses jamais vues par le jeu, remplacées par le plugin.
const (
	virtBase = 0xB0F00000
	virtSize = 0x100
)

var (
	virtMu  sync.Mutex
	virtBuf [virtSize]byte
	virtRel = map[uint32]bool{} // décalages des mots de virtBuf qui pointent dans virtBuf
)

// PluginCall (posé par le compagnon quand le plugin est relié) : exécute fn dans le jeu par le plugin,
// avec buf recopié dans sa mémoire ; les arguments et les mots aux décalages rel compris dans la place
// virtuelle désignent ces données. Renvoie ErrNotCalm (refus du jeu) ou ErrNotRun (pas fait).
var PluginCall func(flag byte, fn uint32, args [4]uint32, buf []byte, rel []uint32) (uint32, error)

func inVirt(a uint32) bool { return a >= virtBase && a < virtBase+virtSize }

func virtRead(addr, size uint32) ([]byte, error) {
	if size > virtSize || addr-virtBase > virtSize-size {
		return nil, fmt.Errorf("lecture hors de la place du plugin (%08X +%d)", addr, size)
	}
	virtMu.Lock()
	defer virtMu.Unlock()
	o := addr - virtBase
	return append([]byte(nil), virtBuf[o:o+size]...), nil
}

func virtWrite(addr uint32, data []byte) error {
	n := uint32(len(data))
	if n > virtSize || addr-virtBase > virtSize-n {
		return fmt.Errorf("écriture hors de la place du plugin (%08X +%d)", addr, n)
	}
	virtMu.Lock()
	defer virtMu.Unlock()
	o := addr - virtBase
	copy(virtBuf[o:], data)
	for r := range virtRel {
		if r+4 > o && r < o+n {
			delete(virtRel, r)
		}
	}
	return nil
}

// virtPointer : le mot en addr (place virtuelle) est un pointeur dans la place, à remplacer par le plugin.
func virtPointer(addr uint32) {
	virtMu.Lock()
	virtRel[addr-virtBase] = true
	virtMu.Unlock()
}

// IsVersion10 dit si le code du jeu lancé est celui de X/Y 1.0 (porte d'appel posée ou code d'origine).
// Faux pour la mise à jour 1.5, dont le code n'est pas au même endroit.
func (c *Client) IsVersion10() (bool, error) {
	w, err := c.Read(gateSite, 4)
	if err != nil {
		return false, err
	}
	return u32(w) == gateOrigBL || u32(w) == gateNewBL, nil
}

// ErrGameVersion : le code du jeu n'est pas celui de X/Y 1.0 (refus définitif). Toute autre erreur
// d'InstallGate est passagère (lecture RPC ratée, jeu lent) et se réessaie.
var ErrGameVersion = errors.New("version du jeu non prise en charge")

// InstallGate installe la porte si elle n'y est pas. Refuse si le code du jeu n'est pas celui attendu.
func (c *Client) InstallGate() error {
	callMu.Lock() // jamais pendant l'appel d'un autre pilote (la boîte aux lettres est remise à zéro)
	defer callMu.Unlock()
	w, err := c.Read(gateSite, 4)
	if err != nil {
		return err
	}
	if PluginGateWanted {
		if ok, err := c.usePluginGate(u32(w)); ok || err != nil {
			return err
		}
	}
	if plugScratch.Swap(0) != 0 {
		trace.Printf("%s : porte du plugin absente, retour à la porte du compagnon", c.tag())
	}
	code, _ := hex.DecodeString(gateCode)
	switch u32(w) {
	case gateNewBL:
		// Porte d'une version précédente (kit mis à jour sans relancer le jeu) : remplacée, après
		// avoir remis l'appel d'origine le temps de réécrire le code.
		cur, err := c.Read(gateCave, uint32(len(code)))
		if err != nil {
			return err
		}
		if string(cur) == string(code) {
			return nil
		}
		trace.Printf("%s : ancienne porte d'appel remplacée", c.tag())
		p := make([]byte, 4)
		binary.LittleEndian.PutUint32(p, gateOrigBL)
		if err := c.Write(gateSite, p); err != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	case gateOrigBL:
	default:
		return fmt.Errorf("code du jeu inattendu en %08X (%08X) : %w", gateSite, u32(w), ErrGameVersion)
	}
	trace.Printf("%s : porte d'appel posée", c.tag())
	mb := make([]byte, 44)
	binary.LittleEndian.PutUint32(mb[32:], gateTarget)
	if err := c.Write(gateMbox, mb); err != nil {
		return err
	}
	if err := c.Write(gateCave, code); err != nil {
		return err
	}
	p := make([]byte, 4)
	binary.LittleEndian.PutUint32(p, gateNewBL)
	return c.Write(gateSite, p)
}

// usePluginGate (callMu tenu) : si le plugin a annoncé sa porte, retire celle du compagnon et prend sa
// place de création (vérifiée par une écriture relue). ok faux : plugin pas prêt, porte du compagnon.
func (c *Client) usePluginGate(site uint32) (ok bool, err error) {
	if site != gateOrigBL && site != gateNewBL {
		return false, nil
	}
	m, err := c.Read(gateMbox+0x1C, 12) // compteur des tours, cible d'origine, annonce du plugin
	if err != nil {
		return false, err
	}
	if u32(m[8:]) != plugMagic {
		return false, nil
	}
	// Compteur revenu en arrière : jeu relancé depuis la dernière pose (trace seulement).
	if n := u32(m); n < plugLoops.Swap(n) && site == gateOrigBL {
		trace.Printf("%s : porte du plugin retrouvée après une relance du jeu", c.tag())
	}
	if site == gateNewBL {
		p := make([]byte, 4)
		binary.LittleEndian.PutUint32(p, gateOrigBL)
		if err := c.Write(gateSite, p); err != nil {
			return false, err
		}
		trace.Printf("%s : porte du plugin prête, porte du compagnon retirée", c.tag())
	}
	want := uint32(0)
	if PluginCall != nil && PluginCreate {
		want = virtBase
	}
	if plugScratch.Swap(want) != want {
		if want != 0 {
			trace.Printf("%s : créations faites par le plugin, dans sa mémoire", c.tag())
		} else {
			trace.Printf("%s : créations par la place empruntée dans la zone", c.tag())
		}
	}
	return true, nil
}

// À 3 ou 4 joueurs, un pilote par ami tourne dans le même coop, chacun avec ses clients RPC. La boîte
// aux lettres de la porte d'appel et la place empruntée dans les données de la zone n'existent qu'une
// fois dans le jeu : callMu garde la boîte le temps d'un appel, scratchMu la place de l'écriture de
// l'entrée (ou de l'apparence) jusqu'à sa remise à l'identique.
var callMu, scratchMu sync.Mutex

// holdScratch : prend la place empruntée pour ce client (lookMu tenu ; sans effet s'il la tient déjà).
func (c *Client) holdScratch() {
	if !c.held {
		scratchMu.Lock()
		c.held = true
	}
}

// dropScratch : rend la place (lookMu tenu ; sans effet s'il ne la tient pas).
func (c *Client) dropScratch() {
	if c.held {
		c.held = false
		scratchMu.Unlock()
	}
}

// IDs : identifiants d'événement de nos personnages pour un ami (fantôme simple, fantôme à son
// apparence, Pokémon qui suit). Ami 0 : 0xF0, 0xF1, 0xF2 (seuls utilisés à deux) ; ami 1 : 0xF4…,
// ami 2 : 0xF8… (0xFF est le joueur).
type IDs struct{ Ghost, GhostLook, Follower uint16 }

// MaxFriends : amis affichés au plus (4 joueurs).
const MaxFriends = 3

// FriendIDs : identifiants de l'ami k (0 à MaxFriends-1).
func FriendIDs(k int) IDs {
	if k < 0 || k >= MaxFriends {
		k = 0
	}
	b := uint16(0xF0 + 4*k)
	return IDs{b, b + 1, b + 2}
}

// SetFriend : ce client crée et reconnaît les personnages de l'ami k.
func (c *Client) SetFriend(k int) {
	if c.friend > 0 {
		activeFriends[c.friend].Add(-1)
	}
	c.ids = FriendIDs(k)
	c.friend = 0
	if k > 0 && k < MaxFriends {
		c.friend = k
		activeFriends[k].Add(1)
	}
}

// activeFriends : clients ouverts par ami en plus (pilote en marche) ; leurs personnages ne sont
// nettoyés que par eux.
var activeFriends [MaxFriends]atomic.Int32

// friendOf : numéro de l'ami d'un identifiant de coop.
func friendOf(id uint16) int { return int(id-0xF0) / 4 }

// gameMu : une seule opération à la fois sur les tables du jeu (chargement de modèle, tenue, création,
// retrait), de la première écriture à la fin de l'attente, tous pilotes confondus. Gel vu sur le Mac le
// 02/12 à quatre joueurs : au retour du menu, trois pilotes rechargeaient et créaient en même temps
// (table des modèles écrite par deux à la fois, personnage créé avec un modèle pas chargé).
var gameMu sync.Mutex

// lockGame prend gameMu (sans effet si ce client le tient déjà) ; appeler la fonction rendue pour le
// rendre. Un client n'est utilisé que par une goroutine.
func (c *Client) lockGame() func() {
	if c.depth == 0 {
		gameMu.Lock()
	}
	c.depth++
	return func() {
		c.depth--
		if c.depth == 0 {
			gameMu.Unlock()
		}
	}
}

// lockCalm : lockGame puis Calm. L'attente du verrou peut durer quelques secondes à plusieurs amis :
// le joueur a pu ouvrir un menu entre-temps, on revérifie avant de toucher au jeu.
func (c *Client) lockCalm(player Slot) (func(), error) {
	unlock := c.lockGame()
	if err := c.Calm(player); err != nil {
		unlock()
		return nil, err
	}
	return unlock, nil
}

// IDs : identifiants de l'ami suivi par ce client.
func (c *Client) IDs() IDs {
	if c.ids.Ghost == 0 {
		return FriendIDs(0)
	}
	return c.ids
}

// Ours dit si un identifiant d'événement est celui d'un personnage créé par coop (n'importe quel ami).
func Ours(id uint16) bool {
	return id >= 0xF0 && id < 0xF0+4*MaxFriends && (id-0xF0)%4 != 3
}

// Call exécute fn(r0, r1, r2, r3) dans le jeu et renvoie r0.
func (c *Client) Call(fn uint32, args ...uint32) (uint32, error) {
	return c.call(1, fn, args)
}

// CallCalm : comme Call, mais le jeu refuse l'appel (ErrNotCalm) si, au moment de l'exécuter, une
// scène, un dialogue, un menu ou un combat a commencé. Pour tout ce qui crée ou charge.
func (c *Client) CallCalm(fn uint32, args ...uint32) (uint32, error) {
	return c.call(3, fn, args)
}

func (c *Client) call(flag byte, fn uint32, args []uint32) (uint32, error) {
	callMu.Lock()
	defer callMu.Unlock()
	var a4 [4]uint32
	virt := false
	for i, a := range args {
		if i < 4 {
			a4[i] = a
			virt = virt || inVirt(a)
		}
	}
	if virt {
		return c.callPlugin(flag, fn, a4)
	}
	d := make([]byte, 20)
	binary.LittleEndian.PutUint32(d, fn)
	for i, a := range args {
		if i < 4 {
			binary.LittleEndian.PutUint32(d[4+4*i:], a)
		}
	}
	if err := c.Write(gateMbox+4, d); err != nil {
		return 0, err
	}
	one := []byte{flag, 0, 0, 0}
	if err := c.Write(gateMbox, one); err != nil {
		return 0, err
	}
	start := time.Now()
	trace.Printf("%s : appel %s(%s)", c.tag(), FnName(fn), hexArgs(args))
	deadline := start.Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r, err := c.Read(gateMbox, 28)
		if err != nil {
			trace.Printf("%s : appel %s : boîte illisible : %v", c.tag(), FnName(fn), err)
			return 0, err
		}
		if u32(r) == 0 {
			trace.Printf("%s : appel %s fait en %d ms -> %08X", c.tag(), FnName(fn), time.Since(start).Milliseconds(), u32(r[24:]))
			return u32(r[24:]), nil
		}
		if u32(r) == 4 {
			c.Write(gateMbox, []byte{0, 0, 0, 0})
			why := "scène, menu ou combat commencé"
			if plugScratch.Load() != 0 || PluginGateWanted {
				if w, err := c.Read(gateMbox+0x2C, 4); err == nil {
					switch u32(w) {
					case 1:
						why = "processus en cours"
					case 2:
						why = "main retirée au joueur"
					case 3:
						why = "carte chargée il y a moins de 2 s"
					}
				}
			}
			trace.Printf("%s : appel %s REFUSÉ par le jeu (%s)", c.tag(), FnName(fn), why)
			return 0, ErrNotCalm
		}
		time.Sleep(2 * time.Millisecond)
	}
	r, _ := c.Read(gateMbox, 32)
	if len(r) < 4 || u32(r) != 2 {
		// Pas encore pris : annulé. Drapeau 2 : le jeu est dans la fonction, il le remettra lui-même.
		c.Write(gateMbox, []byte{0, 0, 0, 0})
	}
	if len(r) >= 32 {
		// Drapeau 2 : le jeu est entré dans la fonction et n'en est pas ressorti (gel dans l'appel).
		trace.Printf("%s : appel %s PAS FAIT en 2 s (drapeau %d, compteur d'images %d)", c.tag(), FnName(fn), u32(r), u32(r[28:]))
	} else {
		trace.Printf("%s : appel %s PAS FAIT en 2 s", c.tag(), FnName(fn))
	}
	return 0, ErrNotRun
}

// callPlugin (callMu tenu) : appel dont les données sont dans la place virtuelle, fait par le plugin.
// Jamais par la boîte : le jeu recevrait une adresse qui n'existe pas.
func (c *Client) callPlugin(flag byte, fn uint32, a4 [4]uint32) (uint32, error) {
	pc := PluginCall
	if pc == nil {
		return 0, errors.New("plugin pas relié : création impossible avec sa place")
	}
	virtMu.Lock()
	buf := append([]byte(nil), virtBuf[:]...)
	rel := make([]uint32, 0, len(virtRel))
	for r := range virtRel {
		rel = append(rel, r)
	}
	virtMu.Unlock()
	sort.Slice(rel, func(i, j int) bool { return rel[i] < rel[j] })
	// Octets à zéro en fin de place : pas envoyés (le plugin met des zéros).
	n := len(buf)
	for n > 0 && buf[n-1] == 0 {
		n--
	}
	n = (n + 3) &^ 3
	buf = buf[:n]
	start := time.Now()
	trace.Printf("%s : appel %s(%s) par le plugin, %d octets", c.tag(), FnName(fn), hexArgs(a4[:]), n)
	r, err := pc(flag, fn, a4, buf, rel)
	if err != nil {
		trace.Printf("%s : appel %s par le plugin : %v", c.tag(), FnName(fn), err)
		return 0, err
	}
	trace.Printf("%s : appel %s fait par le plugin en %d ms -> %08X", c.tag(), FnName(fn), time.Since(start).Milliseconds(), r)
	return r, nil
}

// FnName : nom lisible d'une fonction du jeu appelée par la porte.
func FnName(fn uint32) string {
	switch fn {
	case fnAddNPC:
		return "créer-perso"
	case fnSetAnim:
		return "animation"
	case fnLoadModel:
		return "charger-modèle"
	case fnDestroyNPC:
		return "retirer-perso"
	case fnOutfitRequest:
		return "tenue"
	case fnOutfitRelease:
		return "rendre-tenue"
	}
	return fmt.Sprintf("%08X", fn)
}

func hexArgs(a []uint32) string {
	s := ""
	for i, x := range a {
		if i > 0 {
			s += ", "
		}
		s += fmt.Sprintf("%08X", x)
	}
	return s
}

// ErrNotRun : la porte d'appel n'a pas tourné à temps (jeu en pause, figé ou en train de charger).
var ErrNotRun = errors.New("appel non exécuté par le jeu (jeu en pause ou en chargement ?)")

// ErrNotCreated : l'appel de création a été fait mais notre personnage n'est pas sur la carte.
var ErrNotCreated = errors.New("le jeu n'a pas créé le personnage (plus d'emplacement libre ?)")

// ErrNoRoom : création refusée par coop parce que la carte n'a plus assez de places de personnages libres.
var ErrNoRoom = errors.New("carte trop pleine : les dernières places de personnages sont laissées au jeu")

// KeepFree : places de personnages (sur 19) toujours laissées libres au jeu. Route 22 le 03/12 (Y,
// Windows, 400 %) : toutes nos créations échouaient faute de place et le jeu de l'ami a planté ; le jeu
// crée lui-même des personnages en cours de route (scènes, dons, dresseurs) et ne doit jamais en manquer.
var KeepFree = 3

// FreeSlots compte les places libres de la réserve des personnages de la carte (place prise : table
// de déplacement en +0 et bit 0 de l'octet +4, comme pour DropForeignGhostSlots).
func (c *Client) FreeSlots() (int, error) {
	free := 0
	for k := 0; k < slotCount; k++ {
		h, err := c.Read(uint32(pool+k*slotSize), 8)
		if err != nil {
			return 0, err
		}
		if u32(h) != moveVT || h[4]&1 == 0 {
			free++
		}
	}
	return free, nil
}

// checkRoom : nil s'il restera au moins KeepFree places libres après une création.
func (c *Client) checkRoom() error {
	n, err := c.FreeSlots()
	if err != nil {
		return err
	}
	if n <= KeepFree {
		return fmt.Errorf("%w (%d libres sur %d)", ErrNoRoom, n, slotCount)
	}
	return nil
}

// ErrNotCalm : appel refusé parce que le joueur n'a pas la main sur une carte chargée.
var ErrNotCalm = errors.New("le jeu n'est pas prêt (changement de carte, menu, combat ou scène)")

// Calm dit si l'on peut appeler sans risque une fonction de création ou de chargement du jeu : le
// personnage du joueur est toujours celui de la carte chargée, le jeu ne lui a pas retiré la main
// (Busy) et aucun processus (combat, scène, menu) ne tourne. Gel vu le 01/12 à Illumis en sortant du
// Centre Pokémon en courant : un chargement de modèle lancé pendant que la carte se chargeait encore.
func (c *Client) Calm(player Slot) error {
	if !c.Alive(player) {
		return ErrNotCalm
	}
	if busy, err := c.Busy(); err != nil || busy {
		return ErrNotCalm
	}
	if k, _, err := c.Proc(); err != nil || k != ProcFree {
		return ErrNotCalm
	}
	return nil
}

// SpawnGhost crée un personnage neuf (modèle donné, immobile) sur la carte courante.
//
// ATTENTION : le modèle doit être déjà chargé sur la carte. Demander un modèle absent (essai avec le
// modèle 1 à Quenelles, joueur garçon) fige le jeu dans la fonction de création. On passe donc toujours
// le modèle du joueur local (player.Model) : il est chargé partout, quel que soit le sexe du héros.
// Conséquence : l'ami apparaît avec le modèle du joueur local, pas avec le sien.
func (c *Client) SpawnGhost(player Slot, zone uint16, model uint16) (Slot, error) {
	unlock, err := c.lockCalm(player)
	if err != nil {
		return Slot{}, err
	}
	defer unlock()
	var g Slot
	id := c.IDs().Ghost
	addr, err := c.spawn(player, zone, model, id, 0)
	if err != nil {
		return g, err
	}
	time.Sleep(100 * time.Millisecond)
	sl, err := c.Slots()
	if err != nil {
		return g, err
	}
	for _, s := range sl {
		if s.Addr == addr && s.EventID == id {
			return s, nil
		}
	}
	c.dropFailed(addr, id)
	return g, ErrNotCreated
}

// spawn appelle la fonction de création du jeu ; look = 0 ou pointeur vers l'apparence (4e argument).
func (c *Client) spawn(player Slot, zone, model, id uint16, look uint32) (uint32, error) {
	// Place empruntée tenue jusqu'à la fin (déjà tenue si writeLook a posé l'apparence), rendue par
	// restoreLook, qui remet aussi l'apparence quoi qu'il arrive (sans effet si déjà fait).
	c.lookMu.Lock()
	c.holdScratch()
	c.lookMu.Unlock()
	defer c.restoreLook()
	if err := c.Calm(player); err != nil {
		return 0, err
	}
	if err := c.checkRoom(); err != nil {
		return 0, err
	}
	t, err := c.Read(player.Addr+0x94, 12)
	if err != nil {
		return 0, err
	}
	p, err := c.Read(player.Addr+0xEC, 12)
	if err != nil {
		return 0, err
	}
	e := make([]byte, 0x30)
	le := binary.LittleEndian
	le.PutUint16(e[0:], id)
	le.PutUint16(e[2:], model)
	le.PutUint16(e[0x0C:], 1)
	le.PutUint16(e[0x18:], 1)
	le.PutUint16(e[0x1A:], 1)
	for i := 0x1C; i < 0x22; i++ {
		e[i] = 0xFF
	}
	// Cases en signé : elles peuvent être négatives (rues d'Illumis, relevé du Mac le 01/12) et la
	// conversion directe d'un flottant négatif en entier non signé n'est pas définie.
	le.PutUint16(e[0x28:], uint16(int16(f32(t))))
	le.PutUint16(e[0x2A:], uint16(int16(f32(t[8:]))))
	copy(e[0x2C:], p[4:8])
	scratch, err := c.scratchBase()
	if err != nil {
		return 0, err
	}
	saved, err := c.Read(scratch, 0x30)
	if err != nil {
		return 0, err
	}
	if err := c.Write(scratch, e); err != nil {
		c.putBack(scratch, saved)
		c.restoreLook()
		return 0, err
	}
	addr, err := c.CallCalm(fnAddNPC, npcMgr, scratch, uint32(zone), look)
	if err == nil {
		// Trace de diagnostic : place rendue par le jeu et ce qu'elle contient (identifiant, modèle).
		if h, rerr := c.Read(addr, 0x12); addr != 0 && rerr == nil {
			trace.Printf("%s : création %02X modèle %04X -> place %08X (table %08X, drapeaux %02X, id %04X, modèle %04X)",
				c.tag(), id, model, addr, u32(h), h[4], u16(h[0x0C:]), u16(h[0x10:]))
		} else {
			trace.Printf("%s : création %02X modèle %04X -> %08X", c.tag(), id, model, addr)
		}
	}
	if now, rerr := c.Read(scratch, 0x30); rerr == nil && string(now) != string(e) {
		// Le jeu a écrit dans la place empruntée pendant l'appel : elle n'était pas libre.
		trace.Printf("%s : place empruntée %08X MODIFIÉE pendant la création : %x", c.tag(), scratch, now)
	}
	if rerr := c.putBack(scratch, saved); rerr != nil && err == nil {
		err = rerr
	}
	if rerr := c.restoreLook(); rerr != nil && err == nil { // apparence (si writeLook l'a posée)
		err = rerr
	}
	return addr, err
}

// putBack remet des octets empruntés dans les données de la zone et vérifie en relisant (plusieurs
// essais : une écriture perdue laisserait le script de la zone abîmé).
func (c *Client) putBack(addr uint32, saved []byte) error {
	var err error
	for i := 0; i < 5; i++ {
		if err = c.Write(addr, saved); err == nil {
			var back []byte
			if back, err = c.Read(addr, uint32(len(saved))); err == nil && string(back) == string(saved) {
				return nil
			}
			if err == nil {
				err = errors.New("données de la zone mal remises")
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("données de la zone non remises en %08X : %w", addr, err)
}

// SetAnim change l'animation d'un personnage (2 arrêt, 4 marche, 5 course).
func (c *Client) SetAnim(s Slot, anim uint16) error {
	_, err := c.Call(fnSetAnim, s.Actor, uint32(anim))
	return err
}

// PlaceGhost n'écrit que la position affichée et la direction. La case logique est tenue hors
// carte : le fantôme ne bloque pas le passage et on ne peut pas lui parler (lui parler fige le jeu).
func (c *Client) PlaceGhost(s Slot, pos [3]float32, yaw float32) error {
	one := make([]byte, 4)
	putF(one, 1)
	for _, off := range []uint32{0x68, 0x94, 0xC0} {
		c.Write(s.Addr+off, one)
		c.Write(s.Addr+off+8, one)
	}
	pb := make([]byte, 12)
	for i := 0; i < 3; i++ {
		putF(pb[4*i:], pos[i])
	}
	c.Write(s.Addr+0x114, pb)
	if err := c.Write(s.Addr+0xEC, pb); err != nil {
		return err
	}
	dv := make([]byte, 48)
	sn, cs := float32(math.Sin(float64(yaw))), float32(math.Cos(float64(yaw)))
	for i := 0; i < 4; i++ {
		putF(dv[12*i:], sn)
		putF(dv[12*i+8:], cs)
	}
	return c.Write(s.Addr+0x1C, dv)
}

// scratchBase : place empruntée pour la prochaine création. Celle de l'apparence déjà posée si elle
// l'est (l'entrée et l'apparence vont ensemble), sinon scratchFar s'il est vide sur cette carte.
func (c *Client) scratchBase() (uint32, error) {
	c.lookMu.Lock()
	defer c.lookMu.Unlock()
	if c.lookOld != nil {
		return c.lookAt - 0x40, nil
	}
	return c.pickScratch()
}

// ErrNoScratch : la place empruntée pour créer un personnage est occupée sur cette carte.
var ErrNoScratch = errors.New("pas de place sûre pour créer un personnage sur cette carte")

// pickScratch (lookMu tenu) : la place du plugin s'il en prête une, sinon scratchFar ; seulement si ses
// scratchSize octets sont tous à zéro, sinon ErrNoScratch.
func (c *Client) pickScratch() (uint32, error) {
	at := uint32(scratchFar)
	if p := plugScratch.Load(); p != 0 {
		at = p // mémoire du plugin : rien de la zone n'est touché
	}
	b, err := c.Read(at, scratchSize)
	if err != nil {
		return 0, err
	}
	for _, x := range b {
		if x != 0 {
			return 0, ErrNoScratch
		}
	}
	return at, nil
}
