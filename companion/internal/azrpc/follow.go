package azrpc

import (
	"encoding/binary"
	"errors"
	"time"
)

// Pokémon qui suit le joueur (relevés du fil du Mac le 30/11, X 1.0) : les Pokémon « de carte » du jeu
// (modèles 0x1000 à 0x101A de la table a/0/2/2, une vingtaine d'espèces) se chargent sur n'importe quelle
// carte comme le personnage de l'ami : entrée de 0x18 octets ajoutée à la table des modèles de la carte,
// chargement, puis création d'un personnage (identifiant 0xF2) placé à chaque image. Animations 2 arrêt,
// 4 marche, 5 course. Le jeu supprime ce personnage en changeant de carte. Sauvegarde : déguisé comme le
// fantôme juste après sa création, sinon la partie ne se recharge plus.
const FollowerID = 0xF2

// EnsureModel ajoute au besoin un modèle à la table de la carte (entrée de 0x18 octets lue dans la table
// a/0/2/2 du jeu du joueur) et demande son chargement. added : il vient d'être demandé (le jeu le charge
// en un peu plus d'une seconde). Refuse quand la table est pleine (32 entrées).
func (c *Client) EnsureModel(model uint16, entry []byte) (added bool, err error) {
	if len(entry) != 0x18 || binary.LittleEndian.Uint16(entry) != model {
		return false, errors.New("entrée de modèle inattendue")
	}
	ok, n, err := c.modelLoaded(model)
	if err != nil || ok {
		return false, err
	}
	if n >= 32 {
		return false, errors.New("table des modèles de la carte pleine")
	}
	addr := uint32(modelTable + 0x18*n)
	if err := c.Write(addr, entry); err != nil {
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

// SpawnFollower crée le Pokémon qui suit (modèle de carte) près du joueur, déguisé pour la sauvegarde.
func (c *Client) SpawnFollower(player Slot, zone, model uint16, entry []byte) (Slot, error) {
	var g Slot
	added, err := c.EnsureModel(model, entry)
	if err != nil {
		return g, err
	}
	if added {
		time.Sleep(1500 * time.Millisecond) // chargement du modèle (vu sur le Mac : ~1,5 s)
	}
	addr, err := c.spawn(player, zone, model, FollowerID, 0)
	if err != nil {
		return g, err
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		sl, err := c.Slots()
		if err != nil {
			return g, err
		}
		for _, s := range sl {
			if s.Addr == addr && s.EventID == FollowerID {
				return c.disguised(player, s)
			}
		}
	}
	return g, errors.New("le jeu n'a pas créé le Pokémon qui suit")
}

// LoadedModels : modèles présents dans la table de la carte (dans l'ordre de la table).
func (c *Client) LoadedModels() ([]uint16, error) {
	nb, err := c.Read(modelCount, 4)
	if err != nil {
		return nil, err
	}
	n := int(binary.LittleEndian.Uint32(nb))
	if n > 32 {
		return nil, errors.New("table des modèles illisible")
	}
	if n == 0 {
		return nil, nil
	}
	t, err := c.Read(modelTable, uint32(0x18*n))
	if err != nil {
		return nil, err
	}
	out := make([]uint16, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint16(t[0x18*i:])
	}
	return out, nil
}

// Déchargement d'un modèle ajouté par coop (relevé et validé par le fil du Mac le 01/12, X 1.0) :
// le gestionnaire de ressources ([MGR+0x14B0]) a 33 emplacements de 0x90 octets à +0x40, chacun pointant
// (u32 +0) vers une fiche de 0x28 octets : +0 numéro de modèle, +0x10 données, +0x14 état (3 chargé),
// +0x1C demande, +0x20 entrée de la table de zone. La demande 4 fait libérer les données par le jeu à
// l'image suivante. L'entrée de la table de zone reste en place (les fiches pointent dessus) : on la
// réutilise pour le modèle suivant avec LoadModelAt.
const (
	resSlots    = 33
	resSlotBase = 0x40
	resSlotSize = 0x90
)

// UnloadModel libère un modèle chargé (seulement ceux ajoutés par coop, jamais ceux de la carte) et
// renvoie l'index de son entrée dans la table de zone (-1 s'il n'était pas chargé). L'acteur qui
// l'utilise doit avoir été détruit avant.
func (c *Client) UnloadModel(model uint16) (int, error) {
	rb, err := c.Read(modelResMgr, 4)
	if err != nil {
		return -1, err
	}
	rm := u32(rb)
	if rm == 0 {
		return -1, errors.New("gestionnaire des modèles absent")
	}
	slots, err := c.Read(rm+resSlotBase, resSlots*resSlotSize)
	if err != nil {
		return -1, err
	}
	for i := 0; i < resSlots; i++ {
		p := u32(slots[i*resSlotSize:])
		if p == 0 {
			continue
		}
		f, err := c.Read(p, 0x28)
		if err != nil {
			return -1, err
		}
		if u32(f) != uint32(model) || f[0x14] == 0 {
			continue
		}
		idx := -1
		if e := u32(f[0x20:]); e >= modelTable && (e-modelTable)%0x18 == 0 && (e-modelTable)/0x18 < 32 {
			idx = int((e - modelTable) / 0x18)
		}
		if err := c.Write(p+0x1C, []byte{4}); err != nil {
			return -1, err
		}
		freed := false
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
			time.Sleep(50 * time.Millisecond)
			d, err := c.Read(p+0x10, 4)
			if err != nil {
				return -1, err
			}
			if u32(d) == 0 {
				freed = true
				break
			}
		}
		if !freed {
			return -1, errors.New("le jeu n'a pas libéré le modèle")
		}
		if err := c.Write(rm+resSlotBase+uint32(i*resSlotSize), make([]byte, resSlotSize)); err != nil {
			return -1, err
		}
		return idx, nil
	}
	return -1, nil
}

// LoadModelAt réécrit l'entrée idx de la table de zone (celle d'un modèle déchargé) et charge ce modèle
// à sa place, sans toucher aux autres entrées ni au compteur.
func (c *Client) LoadModelAt(idx int, entry []byte) error {
	if len(entry) != 0x18 {
		return errors.New("entrée de modèle inattendue")
	}
	nb, err := c.Read(modelCount, 4)
	if err != nil {
		return err
	}
	if idx < 0 || idx >= int(u32(nb)) || idx >= 32 {
		return errors.New("place de la table des modèles invalide")
	}
	addr := uint32(modelTable + 0x18*idx)
	if err := c.Write(addr, entry); err != nil {
		return err
	}
	rm, err := c.Read(modelResMgr, 4)
	if err != nil {
		return err
	}
	_, err = c.Call(fnLoadModel, u32(rm), addr)
	return err
}

// ModelAt : numéro de modèle de l'entrée idx de la table de zone (0 si hors de la table).
func (c *Client) ModelAt(idx int) (uint16, error) {
	nb, err := c.Read(modelCount, 4)
	if err != nil {
		return 0, err
	}
	if idx < 0 || idx >= int(u32(nb)) || idx >= 32 {
		return 0, nil
	}
	d, err := c.Read(modelTable+uint32(0x18*idx), 2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(d), nil
}

// SpawnFollowerAt : comme SpawnFollower, mais charge le modèle à la place idx de la table (entrée d'un
// modèle déchargé) au lieu d'en ajouter une.
func (c *Client) SpawnFollowerAt(player Slot, zone, model uint16, entry []byte, idx int) (Slot, error) {
	if err := c.LoadModelAt(idx, entry); err != nil {
		return Slot{}, err
	}
	time.Sleep(1500 * time.Millisecond)
	return c.SpawnFollower(player, zone, model, entry)
}
