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
