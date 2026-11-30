package azrpc

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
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
	scratchLook = scratch + 0x60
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
	ok, n, err := c.modelLoaded(model)
	if err != nil || ok {
		return ok, err
	}
	h, known := heroEntries[model]
	if !known || n >= 32 {
		return false, nil
	}
	e, _ := hex.DecodeString(h)
	addr := uint32(modelTable + 0x18*n)
	if err := c.Write(addr, e); err != nil {
		return false, err
	}
	cnt := make([]byte, 4)
	binary.LittleEndian.PutUint32(cnt, uint32(n+1))
	if err := c.Write(modelCount, cnt); err != nil {
		return false, err
	}
	rm, err := c.Read(modelResMgr, 4)
	if err != nil {
		return false, err
	}
	if _, err := c.Call(fnLoadModel, u32(rm), addr); err != nil {
		return false, err
	}
	return true, nil
}

// SpawnGhostLook crée le personnage de l'ami avec sa vraie apparence (modèle 1 ou 2 + pièces).
// Si le jeu ne construit pas le personnage dans les 4 secondes (apparence invalide), renvoie une
// erreur : l'appelant se rabat alors sur SpawnGhost avec le modèle local. Jamais de gel.
func (c *Client) SpawnGhostLook(player Slot, zone uint16, model uint16, look []byte) (Slot, error) {
	var g Slot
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
	blk := make([]byte, 0x10+len(look)-lookHead)
	copy(blk, look[:lookHead])
	binary.LittleEndian.PutUint32(blk[lookHead:], scratchLook+0x10)
	copy(blk[0x10:], look[lookHead:])
	if err := c.Write(scratchLook, blk); err != nil {
		return g, err
	}
	addr, err := c.spawn(player, zone, model, GhostIDLook, scratchLook)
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
			if s.Addr == addr && s.EventID == GhostIDLook {
				return s, nil
			}
		}
	}
	c.DropForeignGhostSlots(player)
	return g, errors.New("le jeu n'a pas construit le personnage de l'ami (apparence refusée)")
}

// DropForeignGhostSlots libère les emplacements de fantôme restés sans personnage affiché et dont le
// modèle n'est pas celui du joueur local. Un tel emplacement est dangereux : s'il part dans la
// sauvegarde, le jeu cherchera son modèle au rechargement, ne le trouvera pas et se figera.
func (c *Client) DropForeignGhostSlots(player Slot) int {
	n := 0
	for k := 0; k < slotCount; k++ {
		a := uint32(pool + k*slotSize)
		h, err := c.Read(a, 0x14)
		if err != nil || u32(h) != moveVT || h[4]&1 == 0 {
			continue
		}
		id, model := u16(h[0x0C:]), u16(h[0x10:])
		if (id != GhostID && id != GhostIDLook) || model == player.Model {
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
