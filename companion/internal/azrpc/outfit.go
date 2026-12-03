package azrpc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Personnage de l'ami quand il est de l'autre sexe que le joueur local (X/Y 1.0).
//
// Le jeu ne construit un héros habillé que si sa tenue a été demandée à l'avance au gestionnaire de
// ressources (protocole relevé dans le code par le fil du Mac le 30/11, PAS ENCORE VALIDÉ EN JEU) :
//   - demande 0x19A704(resMgr, apparence), libération 0x19A6FC(resMgr, apparence) ;
//   - table des tenues : 20 entrées de 16 octets en resMgr+0x1DF8 : +0 demande (1 charger, 4 libérer),
//     +1 état (0 libre, 2 en cours, 3 chargée, 5 libération), +4 les 8 octets d'en-tête, +0xC copie de la liste ;
//   - l'apparence est passée telle que l'ami l'envoie, octet 3 de l'en-tête compris (1 = mode complet,
//     comme chez le joueur). Le mode léger (0) étire les cheveux longs de l'héroïne. Le mode complet n'a
//     que 2 emplacements (joueur + un ami) : une seule tenue d'ami par carte. Liste complète (0x40)
//     obligatoire : le plantage du premier essai venait d'une liste tronquée à 0x30.
//   - VÉRIFIÉ dans le jeu le 30/11 par le fil du Mac (appels directs, X et Y, dans les deux sens) :
//     état 3 en 2 s environ, personnage complet à l'écran. Non testé : grosse carte (Illumis),
//     marche et course, sauvegarde avec ce personnage, libération.
//
// La table est reconstruite par le jeu à chaque changement de carte : tout refaire sur la nouvelle carte.
const (
	fnOutfitRequest = 0x0019A704
	fnOutfitRelease = 0x0019A6FC
	outfitTable     = 0x1DF8 // depuis resMgr
	outfitEntries   = 20
	outfitEntrySize = 16
	outfitLoaded    = 3
)

// À 3 ou 4 joueurs, tous les pilotes partagent le jeu : une seule tenue d'ami (mode complet) par carte.
// outfitHead garde l'en-tête de la tenue d'ami demandée ; elle est libre dès que le jeu ne l'a plus dans
// sa table (changement de carte). Deux amis à l'apparence identique partagent la même tenue.
var (
	outfitMu   sync.Mutex
	outfitHead []byte
)

// ErrOutfitTaken : la place de tenue d'ami de cette carte est prise par un autre ami (repli sur la
// tenue du joueur local, comme avant).
var ErrOutfitTaken = errors.New("une seule tenue d'ami de l'autre sexe par carte : déjà prise par un autre ami")

// OutfitTimeout : délai maximal de chargement d'une tenue demandée.
var OutfitTimeout = 5 * time.Second

// friendOutfit vérifie que l'apparence de l'ami est complète et cohérente avec le modèle (octet 1 :
// 1 garçon, 0 fille ; modèle 2 garçon, 1 fille) et en renvoie une copie, inchangée.
func friendOutfit(model uint16, look []byte) ([]byte, error) {
	if !LookFull(look) {
		return nil, errors.New("apparence de l'ami incomplète (kit 0.9.x en face ?)")
	}
	if binary.LittleEndian.Uint32(look[4:]) != 0xFFFFFFFF || binary.LittleEndian.Uint16(look[lookHead:]) == 0 {
		return nil, errors.New("apparence de l'ami inattendue")
	}
	want := map[uint16]byte{2: 1, 1: 0}
	if g, ok := want[model]; !ok || look[1] != g {
		return nil, fmt.Errorf("apparence (sexe %d) et modèle %d de l'ami ne correspondent pas", look[1], model)
	}
	return append([]byte{}, look...), nil
}

// writeLook écrit {en-tête, pointeur vers la liste, liste} en scratchLook et renvoie son adresse. Les
// octets d'origine (données de la zone) sont gardés une fois, jusqu'à restoreLook.
func (c *Client) writeLook(look []byte) (uint32, error) {
	if len(look) < lookHead || 0x10+len(look)-lookHead > lookBlock {
		return 0, errors.New("apparence de taille inattendue")
	}
	c.lookMu.Lock()
	defer c.lookMu.Unlock()
	if c.lookOld == nil {
		c.holdScratch() // rendue par restoreLook (ou tout de suite en cas d'échec)
		base, err := c.pickScratch()
		if err != nil {
			c.dropScratch()
			return 0, err
		}
		at := base + 0x40
		old, err := c.Read(at, lookBlock)
		if err != nil {
			c.dropScratch()
			return 0, err
		}
		c.lookOld, c.lookAt = old, at
	}
	scratchLook := c.lookAt
	blk := make([]byte, 0x10+len(look)-lookHead)
	copy(blk, look[:lookHead])
	binary.LittleEndian.PutUint32(blk[lookHead:], scratchLook+0x10)
	copy(blk[0x10:], look[lookHead:])
	err := c.Write(scratchLook, blk)
	if err == nil && inVirt(scratchLook) {
		virtPointer(scratchLook + lookHead) // pointeur vers la liste : remplacé par le plugin
	}
	if err != nil {
		if c.putBack(scratchLook, c.lookOld) == nil {
			c.lookOld = nil
			c.dropScratch()
		}
		return 0, err
	}
	return scratchLook, nil
}

// restoreLook remet les données de la zone empruntées par writeLook (rien si elles le sont déjà).
func (c *Client) restoreLook() error {
	c.lookMu.Lock()
	defer c.lookMu.Unlock()
	if c.lookOld == nil {
		c.dropScratch() // création sans apparence (spawn) : la place est rendue ici
		return nil
	}
	err := c.putBack(c.lookAt, c.lookOld)
	if err == nil {
		c.lookOld = nil
		c.dropScratch()
	}
	// Remise ratée : la place reste tenue (ses octets sont encore à nous), nouvel essai au prochain appel.
	return err
}

func (c *Client) resMgr() (uint32, error) {
	rm, err := c.Read(modelResMgr, 4)
	if err != nil {
		return 0, err
	}
	if u32(rm) == 0 {
		return 0, errors.New("gestionnaire de ressources introuvable")
	}
	return u32(rm), nil
}

// outfitState renvoie l'état (0 si absente) de l'entrée de la table des tenues portant cet en-tête.
func (c *Client) outfitState(rm uint32, head []byte) (byte, error) {
	t, err := c.Read(rm+outfitTable, outfitEntries*outfitEntrySize)
	if err != nil {
		return 0, err
	}
	var st byte
	for i := 0; i < outfitEntries; i++ {
		e := t[i*outfitEntrySize:]
		if bytes.Equal(e[4:4+lookHead], head[:lookHead]) && e[1] > st {
			st = e[1]
		}
	}
	return st, nil
}

// SpawnGhostOutfit crée le personnage de l'ami de l'autre sexe : modèle chargé, tenue demandée puis
// attendue, et création avec exactement la même apparence. En cas d'échec, rien n'est
// créé (ou l'emplacement est libéré) et l'appelant se rabat sur le double du joueur local.
func (c *Client) SpawnGhostOutfit(player Slot, zone uint16, model uint16, look []byte) (Slot, error) {
	var g Slot
	unlock, err := c.lockCalm(player)
	if err != nil {
		return g, err
	}
	defer unlock()
	l, err := friendOutfit(model, look)
	if err != nil {
		return g, err
	}
	if model == player.Model {
		return g, errors.New("ami du même sexe : SpawnGhostLook suffit")
	}
	rm, err := c.resMgr()
	if err != nil {
		return g, err
	}
	ok, err := c.EnsureHeroModel(model)
	if err != nil || !ok {
		return g, errors.New("modèle de l'ami impossible à charger ici")
	}
	outfitMu.Lock()
	if outfitHead != nil && !bytes.Equal(outfitHead, l[:lookHead]) {
		other, err := c.outfitState(rm, outfitHead)
		if err != nil {
			outfitMu.Unlock()
			return g, err
		}
		if other != 0 { // tenue d'un autre ami encore dans la table de cette carte
			outfitMu.Unlock()
			return g, ErrOutfitTaken
		}
	}
	outfitHead = append([]byte{}, l[:lookHead]...)
	st, err := c.outfitState(rm, l)
	if err == nil && st != outfitLoaded {
		err = c.requestOutfit(rm, l, &st)
	}
	outfitMu.Unlock()
	if err != nil {
		return g, err
	}
	if st != outfitLoaded {
		return g, fmt.Errorf("tenue de l'ami non chargée en %v (état %d)", OutfitTimeout, st)
	}
	p, err := c.writeLook(l)
	if err != nil {
		return g, err
	}
	id := c.IDs().GhostLook
	addr, err := c.spawn(player, zone, model, id, p)
	if err != nil {
		return g, err
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		sl, err := c.Slots()
		if err != nil {
			return g, err
		}
		for _, s := range sl {
			if s.Addr == addr && s.EventID == id {
				return c.disguised(player, s)
			}
		}
	}
	c.dropFailed(addr, id)
	c.DropForeignGhostSlots(player)
	c.ReleaseOutfit(model, look)
	return g, errors.New("le jeu n'a pas construit le personnage de l'ami malgré sa tenue chargée")
}

// requestOutfit demande la tenue au jeu et attend qu'elle soit chargée (état final dans *st).
func (c *Client) requestOutfit(rm uint32, l []byte, st *byte) error {
	p, err := c.writeLook(l)
	if err != nil {
		return err
	}
	_, err = c.CallCalm(fnOutfitRequest, rm, p)
	if rerr := c.restoreLook(); err == nil {
		err = rerr
	}
	if err != nil {
		return err
	}
	deadline := time.Now().Add(OutfitTimeout)
	for *st != outfitLoaded && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		if *st, err = c.outfitState(rm, l); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseOutfit rend au jeu une tenue demandée par SpawnGhostOutfit (après avoir libéré l'emplacement).
func (c *Client) ReleaseOutfit(model uint16, look []byte) error {
	defer c.lockGame()()
	l, err := friendOutfit(model, look)
	if err != nil {
		return err
	}
	rm, err := c.resMgr()
	if err != nil {
		return err
	}
	if st, err := c.outfitState(rm, l); err != nil || st != outfitLoaded {
		return err // rien à rendre (ou déjà en cours de libération)
	}
	p, err := c.writeLook(l)
	if err != nil {
		return err
	}
	_, err = c.Call(fnOutfitRelease, rm, p)
	if rerr := c.restoreLook(); err == nil {
		err = rerr
	}
	return err
}
