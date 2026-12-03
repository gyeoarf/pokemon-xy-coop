package azrpc

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/trace"
	"time"
)

// Apparence réelle d'un joueur (X/Y 1.0).
//
// Le héros et l'héroïne sont assemblés à partir de pièces (coiffure, chapeau, haut, bas...). Le jeu
// garde cette description dans l'emplacement du joueur : 8 octets d'en-tête en +0x998, un pointeur,
// puis la liste des pièces (u16) en +0x9A4. À la création du joueur, la fonction de création reçoit
// en 4e argument un pointeur vers {en-tête, pointeur vers la liste}. En lui passant la description
// de l'ami, le jeu construit son vrai personnage. Vérifié : copie exacte = personnage habillé visible ;
// liste invalide = aucun personnage créé, sans gel.
//
// La liste complète fait 0x40 octets (+0x9A4 à +0x9E4), relevé sur le Mac le 30/11. Les kits 0.9.x
// n'en lisaient et n'en envoyaient que 0x30 : LookSizeOld reste accepté, et sur le réseau la tenue
// part en deux morceaux (les 0x38 premiers octets, puis la fin) pour que ces kits l'acceptent encore.
const (
	lookOff     = 0x998
	lookHead    = 8
	lookItems   = 0x40
	lookItemsV9 = 0x30
	LookSize    = lookHead + lookItems   // apparence complète
	LookSizeOld = lookHead + lookItemsV9 // apparence envoyée par les kits 0.9.x
	GhostIDLook = 0xF1                   // identifiant du fantôme créé avec l'apparence de l'ami
	modelCount  = npcMgr + 0x14BC
	modelTable  = npcMgr + 0x14C0
	modelResMgr = npcMgr + 0x14B0
	fnLoadModel = 0x0019AD8C // (gestionnaire de ressources, entrée de la table des modèles)
	// Apparence passée au jeu : 0x50 octets empruntés à +0x40 de la place de l'entrée (voir scratchOld,
	// scratchFar). writeLook garde les octets d'origine, restoreLook les remet juste après chaque appel
	// (le jeu a recopié l'apparence pendant l'appel, chargement de tenue compris). Essai du 01/12 en fin
	// de .text (0x53BFB0) : vraie apparence jamais construite et plantage d'Azahar.
	lookBlock = 0x50
)

// Entrées de la table des modèles pour le héros (2) et l'héroïne (1), relevées dans le jeu.
var heroEntries = map[uint16]string{
	2: "020001010300010101000101000000010100000002000000",
	1: "010001010300010101010101000000010100000001000000",
}

// ReadLook lit l'apparence du joueur local (en-tête + liste des pièces).
func (c *Client) ReadLook(player Slot) ([]byte, error) {
	d, err := c.Read(player.Addr+lookOff, lookHead+4+lookItems)
	if err != nil {
		return nil, err
	}
	return append(append([]byte{}, d[:lookHead]...), d[lookHead+4:]...), nil
}

// disguised déguise le fantôme qui vient d'être créé ; en cas d'échec il est retiré (une sauvegarde
// faite avec lui pourrait ne plus se charger).
func (c *Client) disguised(player, g Slot) (Slot, error) {
	if err := c.DisguiseGhost(player, g); err != nil {
		c.DestroyGhost(g)
		return Slot{}, fmt.Errorf("fantôme retiré, déguisement impossible : %w", err)
	}
	g.Model = player.Model
	return g, nil
}

// LookOK dit si une apparence a une longueur connue (complète, ou celle des kits 0.9.x).
func LookOK(look []byte) bool { return len(look) == LookSize || len(look) == LookSizeOld }

// LookFull dit si l'apparence contient la liste complète des pièces.
func LookFull(look []byte) bool { return len(look) == LookSize }

// SplitLook coupe une apparence pour le réseau : la partie que comprennent les kits 0.9.x, puis la fin
// (vide si l'apparence n'est pas complète).
func SplitLook(look []byte) (head, end []byte) {
	if len(look) <= LookSizeOld {
		return look, nil
	}
	return look[:LookSizeOld], look[LookSizeOld:]
}

// JoinLook recolle les deux morceaux reçus. Une fin absente ou de la mauvaise longueur est ignorée :
// on garde alors l'apparence courte, comme avec un kit 0.9.x.
func JoinLook(head, end []byte) []byte {
	if len(head) != LookSizeOld {
		return nil
	}
	if len(end) != LookSize-LookSizeOld {
		return append([]byte{}, head...)
	}
	return append(append([]byte{}, head...), end...)
}

// ModelLoaded dit si un modèle figure dans la table des modèles de la carte (sinon le créer fige le jeu).
func (c *Client) modelLoaded(model uint16) (bool, int, error) {
	nb, err := c.Read(modelCount, 4)
	if err != nil {
		return false, 0, err
	}
	n := int(u32(nb))
	if n > 32 {
		return false, n, errors.New("table des modèles illisible")
	}
	t, err := c.Read(modelTable, uint32(0x18*n))
	if err != nil {
		return false, n, err
	}
	for i := 0; i < n; i++ {
		if u16(t[0x18*i:]) == model {
			return true, n, nil
		}
	}
	return false, n, nil
}

// EnsureHeroModel ajoute au besoin le modèle du héros ou de l'héroïne à la table de la carte et
// demande son chargement. Renvoie faux s'il ne sait pas le faire (modèle inconnu, table pleine).
func (c *Client) EnsureHeroModel(model uint16) (bool, error) {
	defer c.lockGame()()
	ok, n, err := c.modelLoaded(model)
	if err != nil || ok {
		return ok, err
	}
	h, known := heroEntries[model]
	if !known || n >= 32 {
		return false, nil
	}
	e, _ := hex.DecodeString(h)
	return c.addModelEntry(n, e)
}

// SpawnGhostLook crée le personnage de l'ami avec sa vraie apparence (modèle 1 ou 2 + pièces).
// Si le jeu ne construit pas le personnage dans les 4 secondes (apparence invalide), renvoie une
// erreur : l'appelant se rabat alors sur SpawnGhost avec le modèle local. Jamais de gel.
func (c *Client) SpawnGhostLook(player Slot, zone uint16, model uint16, look []byte) (Slot, error) {
	var g Slot
	unlock, err := c.lockCalm(player)
	if err != nil {
		return g, err
	}
	defer unlock()
	if !LookOK(look) || binary.LittleEndian.Uint32(look[4:]) != 0xFFFFFFFF || binary.LittleEndian.Uint16(look[lookHead:]) == 0 {
		return g, errors.New("apparence de l'ami incomplète ou inattendue") // on ne passe au jeu que ce qui ressemble à une vraie description
	}
	if _, known := heroEntries[model]; !known {
		return g, errors.New("modèle de l'ami inconnu")
	}
	// Garçon chez l'un, fille chez l'autre : le jeu ne construit pas le personnage de l'autre sexe
	// (ses pièces ne sont pas chargées), et un emplacement portant un modèle étranger figerait le
	// jeu au rechargement d'une sauvegarde. On ne crée donc que le modèle du joueur local.
	if model != player.Model {
		return g, errors.New("ami de l'autre sexe : son vrai personnage n'est pas encore possible")
	}
	ok, err := c.EnsureHeroModel(model)
	if err != nil || !ok {
		return g, errors.New("modèle de l'ami impossible à charger ici")
	}
	// {en-tête, pointeur vers la liste} puis la liste, dans une zone libre le temps de l'appel
	// (le jeu en garde sa propre copie dans l'emplacement créé).
	// Apparence courte (kit 0.9.x de l'autre côté) : même écriture qu'en 0.9.x, vérifiée dans le jeu.
	p, err := c.writeLook(look)
	if err != nil {
		return g, err
	}
	id := c.IDs().GhostLook
	addr, err := c.spawn(player, zone, model, id, p)
	if err != nil {
		return g, err
	}
	deadline := time.Now().Add(4 * time.Second) // l'assemblage du personnage est asynchrone
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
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
	return g, errors.New("le jeu n'a pas construit le personnage de l'ami (apparence refusée)")
}

// Champs de l'emplacement relus par le jeu au chargement d'une sauvegarde (relevé par le fil du Mac le
// 30/11) : modèle (u16 en +0x10), copie de l'entrée de la table des modèles (0x18 octets en +0x87C),
// en-tête d'apparence (8 octets en +0x998) et liste des pièces (0x40 octets en +0x9A4). Le pointeur
// en +0x9A0 n'est pas recopié.
var savedFields = [][2]uint32{{0x10, 2}, {0x87C, 0x18}, {lookOff, lookHead}, {lookOff + lookHead + 4, lookItems}}

// DisguiseGhost recopie dans l'emplacement du fantôme les champs enregistrés du joueur. Le personnage
// affiché ne change pas (ces champs ne servent qu'à sa construction), mais une sauvegarde faite avec ce
// fantôme contient un simple double du héros local : elle se recharge. Sans cela, un fantôme de l'autre
// sexe rend la sauvegarde inchargeable (écran noir définitif, vu sur le Mac le 30/11).
func (c *Client) DisguiseGhost(player, ghost Slot) error {
	for _, f := range savedFields {
		d, err := c.Read(player.Addr+f[0], f[1])
		if err != nil {
			return err
		}
		if err := c.Write(ghost.Addr+f[0], d); err != nil {
			return err
		}
	}
	return nil
}

// fnDestroyNPC détruit le corps d'un personnage de la carte (relevé et essayé à la main sur le Mac le 30/11).
const fnDestroyNPC = 0x003D9A9C

// DestroyGhost retire un fantôme créé : corps détruit par le jeu, puis emplacement libéré (bit 0 de +4).
func (c *Client) DestroyGhost(g Slot) error {
	defer c.lockGame()()
	if !Ours(g.EventID) {
		return errors.New("ce personnage n'est pas un fantôme de coop")
	}
	if _, err := c.Call(fnDestroyNPC, g.Addr); err != nil {
		return err
	}
	h, err := c.Read(g.Addr+4, 1)
	if err != nil {
		return err
	}
	return c.Write(g.Addr+4, []byte{h[0] &^ 1})
}

// dropFailed retire un personnage dont la création n'a pas abouti (rendu sous un autre identifiant,
// pas encore construit ou déguisement impossible) : jamais de personnage à moitié construit laissé sur
// la carte, le jeu le dessinerait et Azahar planterait (relevé du Mac le 01/12, PC 0x0046E814).
func (c *Client) dropFailed(addr uint32, id uint16) {
	if addr == 0 {
		return
	}
	h, err := c.Read(addr, 0x10)
	if err != nil || u32(h) != moveVT || h[4]&1 == 0 {
		return
	}
	// Rendu sous un identifiant faussé (essai de la porte du plugin le 03/12 : F002 au lieu de F0, puis
	// 19 personnages entassés) : c'est quand même le nôtre, il est retiré.
	got := u16(h[0x0C:])
	if got != id && got>>8 != id {
		return
	}
	if got != id {
		trace.Printf("%s : personnage créé avec l'identifiant %04X au lieu de %02X, retiré", c.tag(), got, id)
	}
	defer c.lockGame()()
	if _, err := c.Call(fnDestroyNPC, addr); err != nil {
		return
	}
	if h, err := c.Read(addr+4, 1); err == nil {
		c.Write(addr+4, []byte{h[0] &^ 1})
	}
}

// DropForeignGhostSlots libère les emplacements de fantôme restés sans personnage affiché et dont le
// modèle n'est pas celui du joueur local. Un tel emplacement est dangereux : s'il part dans la
// sauvegarde, le jeu cherchera son modèle au rechargement, ne le trouvera pas et se figera.
func (c *Client) DropForeignGhostSlots(player Slot) int {
	defer c.lockGame()()
	own := c.IDs()
	n := 0
	for k := 0; k < slotCount; k++ {
		a := uint32(pool + k*slotSize)
		h, err := c.Read(a, 0x14)
		if err != nil || u32(h) != moveVT || h[4]&1 == 0 {
			continue
		}
		id, model := u16(h[0x0C:]), u16(h[0x10:])
		if !Ours(id) || model == player.Model {
			continue
		}
		// Seulement les siens ; le pilote principal prend aussi ceux d'un ami en plus dont le pilote ne
		// tourne plus (sauvegarde d'une partie à 3 ou 4). Jamais ceux d'un autre pilote en marche : un
		// personnage qu'il vient de créer n'est pas encore affiché (vu sur le Mac à quatre le 02/12).
		if id != own.Ghost && id != own.GhostLook && id != own.Follower &&
			(c.friend != 0 || activeFriends[friendOf(id)].Load() > 0) {
			continue
		}
		if p, err := c.Read(a+0x97C, 4); err != nil || u32(p) != 0 {
			continue // un personnage affiché existe : on n'y touche pas
		}
		f := []byte{h[4] &^ 1, h[5], h[6], h[7]}
		if c.Write(a+4, f) == nil {
			n++
		}
	}
	return n
}
