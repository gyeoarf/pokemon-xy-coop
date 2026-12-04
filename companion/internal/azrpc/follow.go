package azrpc

import (
	"encoding/binary"
	"errors"
	"fmt"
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
	defer c.lockGame()()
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
	return c.addModelEntry(n, entry)
}

// addModelEntry (lockGame tenu) ajoute entry en place n de la table des modèles de la carte et la fait
// charger. Si le jeu refuse l'appel (scène ou menu commencé entre-temps), la table est remise comme
// avant : une entrée sans modèle chargé ne doit pas rester.
func (c *Client) addModelEntry(n int, entry []byte) (bool, error) {
	addr := uint32(modelTable + 0x18*n)
	old, err := c.Read(addr, 0x18)
	if err != nil {
		return false, err
	}
	oldCnt, err := c.Read(modelCount, 4)
	if err != nil {
		return false, err
	}
	if err := c.Write(addr, entry); err != nil {
		return false, err
	}
	cnt := make([]byte, 4)
	binary.LittleEndian.PutUint32(cnt, uint32(n+1))
	if err := c.Write(modelCount, cnt); err != nil {
		c.Write(addr, old)
		return false, err
	}
	rm, err := c.Read(modelResMgr, 4)
	if err == nil {
		_, err = c.CallCalm(fnLoadModel, u32(rm), addr)
	}
	if err != nil {
		if errors.Is(err, ErrNotCalm) || !errors.Is(err, ErrNotRun) {
			c.Write(modelCount, oldCnt)
			c.Write(addr, old)
		}
		return false, err
	}
	return true, nil
}

// SpawnFollower crée le Pokémon qui suit (modèle de carte) près du joueur, déguisé pour la sauvegarde.
func (c *Client) SpawnFollower(player Slot, zone, model uint16, entry []byte) (Slot, error) {
	var g Slot
	unlock, err := c.lockCalm(player)
	if err != nil {
		return g, err
	}
	defer unlock()
	if err := c.checkRoom(); err != nil { // avant de charger un modèle pour rien
		return g, err
	}
	added, err := c.EnsureModel(model, entry)
	if err != nil {
		return g, err
	}
	if added {
		if err := c.waitResident(model); err != nil {
			return g, err
		}
	}
	id := c.IDs().Follower
	addr, err := c.spawn(player, zone, model, id, 0)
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
			if s.Addr == addr && s.EventID == id {
				return c.disguised(player, s)
			}
		}
	}
	c.dropFailed(addr, id)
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

// slotTemplate : valeur constante à +8 d'un emplacement libre jamais utilisé (relevé du Mac, X 1.0).
const slotTemplate = 0x00597B60

type resSlot struct {
	addr  uint32 // adresse de l'emplacement
	fiche uint32 // fiche pointée (0 : libre)
	model uint32
	state byte
}

// resSlotsRead lit les 33 emplacements du gestionnaire de ressources et leurs fiches ; vierge : copie
// d'un emplacement libre jamais utilisé (le dernier trouvé), nil s'il n'y en a pas.
func (c *Client) resSlotsRead() ([]resSlot, []byte, error) {
	rb, err := c.Read(modelResMgr, 4)
	if err != nil {
		return nil, nil, err
	}
	rm := u32(rb)
	if rm == 0 {
		return nil, nil, errors.New("gestionnaire des modèles absent")
	}
	raw, err := c.Read(rm+resSlotBase, resSlots*resSlotSize)
	if err != nil {
		return nil, nil, err
	}
	var out []resSlot
	var blank []byte
	for i := 0; i < resSlots; i++ {
		e := raw[i*resSlotSize : (i+1)*resSlotSize]
		sl := resSlot{addr: rm + resSlotBase + uint32(i*resSlotSize), fiche: u32(e)}
		if sl.fiche == 0 {
			if u32(e[8:]) == slotTemplate {
				blank = append([]byte{}, e...)
			}
		} else {
			f, err := c.Read(sl.fiche, 0x28)
			if err != nil {
				return nil, nil, err
			}
			sl.model, sl.state = u32(f), f[0x14]
		}
		out = append(out, sl)
	}
	return out, blank, nil
}

// ResidentModels : modèles réellement chargés (une fiche à l'état 3), qu'ils soient ou non dans la
// table de la carte (une entrée dont le modèle a été déchargé y reste écrite).
func (c *Client) ResidentModels() (map[uint16]bool, error) {
	sl, _, err := c.resSlotsRead()
	if err != nil {
		return nil, err
	}
	out := map[uint16]bool{}
	for _, s := range sl {
		if s.fiche != 0 && s.state == 3 && s.model <= 0xFFFF {
			out[uint16(s.model)] = true
		}
	}
	return out, nil
}

// UnloadModel libère un modèle chargé (seulement ceux ajoutés par coop, jamais ceux de la carte) ; rien
// s'il n'est pas chargé. L'acteur qui l'utilise doit avoir été détruit avant. L'emplacement libéré
// reçoit la copie d'un emplacement vierge (pas des zéros : il garde un pointeur constant à +8).
func (c *Client) UnloadModel(model uint16) error {
	defer c.lockGame()()
	sl, blank, err := c.resSlotsRead()
	if err != nil {
		return err
	}
	for _, s := range sl {
		if s.fiche == 0 || s.model != uint32(model) || s.state == 0 {
			continue
		}
		if blank == nil {
			return errors.New("aucun emplacement vierge à recopier : modèle gardé")
		}
		if err := c.Write(s.fiche+0x1C, []byte{4}); err != nil {
			return err
		}
		freed := false
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
			time.Sleep(50 * time.Millisecond)
			d, err := c.Read(s.fiche+0x10, 4)
			if err != nil {
				return err
			}
			if u32(d) == 0 {
				freed = true
				break
			}
		}
		if !freed {
			return errors.New("le jeu n'a pas libéré le modèle")
		}
		return c.Write(s.addr, blank)
	}
	return nil
}

// LoadModelAt réécrit l'entrée idx de la table de zone (celle d'un modèle déchargé) et charge ce modèle
// à sa place, sans toucher aux autres entrées ni au compteur.
func (c *Client) LoadModelAt(idx int, entry []byte) error {
	defer c.lockGame()()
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
	old, err := c.Read(addr, 0x18)
	if err != nil {
		return err
	}
	if err := c.Write(addr, entry); err != nil {
		return err
	}
	rm, err := c.Read(modelResMgr, 4)
	if err == nil {
		_, err = c.CallCalm(fnLoadModel, u32(rm), addr)
	}
	if err != nil && (errors.Is(err, ErrNotCalm) || !errors.Is(err, ErrNotRun)) {
		c.Write(addr, old) // pas chargé : l'entrée d'avant est remise
	}
	return err
}

// SpawnFollowerAt : comme SpawnFollower, mais charge le modèle à la place idx de la table (entrée d'un
// modèle déchargé) au lieu d'en ajouter une.
func (c *Client) SpawnFollowerAt(player Slot, zone, model uint16, entry []byte, idx int) (Slot, error) {
	unlock, err := c.lockCalm(player)
	if err != nil {
		return Slot{}, err
	}
	defer unlock()
	if err := c.checkRoom(); err != nil {
		return Slot{}, err
	}
	if err := c.LoadModelAt(idx, entry); err != nil {
		return Slot{}, err
	}
	if err := c.waitResident(model); err != nil {
		return Slot{}, err
	}
	return c.SpawnFollower(player, zone, model, entry)
}

// ModelLoadTimeout : temps laissé au jeu pour charger un modèle demandé (vu sur le Mac : ~1,5 s).
var ModelLoadTimeout = 4 * time.Second

// waitResident attend que le jeu ait fini de charger le modèle (fiche du gestionnaire de ressources à
// l'état 3), au lieu d'une attente fixe de 1,5 s : le suiveur apparaît dès que c'est possible. Jamais
// de création avant : un modèle absent fige le jeu. Le gestionnaire est relu toutes les 100 ms.
func (c *Client) waitResident(model uint16) error {
	deadline := time.Now().Add(ModelLoadTimeout)
	for {
		time.Sleep(100 * time.Millisecond)
		res, err := c.ResidentModels()
		if err != nil {
			return err
		}
		if res[model] {
			time.Sleep(100 * time.Millisecond) // une image de marge après le chargement
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("modèle %04X pas chargé par le jeu en %v", model, ModelLoadTimeout)
		}
	}
}

// ActorGone : le personnage de cet emplacement n'a plus d'acteur (pointeur à +0x97C nul), signe que le
// jeu a fini de le détruire ; vrai aussi si l'emplacement sert déjà à un autre personnage (carte changée).
func (c *Client) ActorGone(s Slot) (bool, error) {
	h, err := c.Read(s.Addr, 0x10)
	if err != nil {
		return false, err
	}
	if u16(h[0x0C:]) != s.EventID {
		return true, nil
	}
	p, err := c.Read(s.Addr+0x97C, 4)
	if err != nil {
		return false, err
	}
	return u32(p) == 0, nil
}

// DropStrayFollowers détruit les Pokémon qui suivent (identifiant FollowerID) restés sur la carte hors
// de ceux à garder (adresses données ; 0 = aucun). Appelé juste avant d'en créer un : un suiveur
// « montré de nouveau » pendant un chargement pouvait exister en double (relevé du Mac à Illumis le 02/12).
func (c *Client) DropStrayFollowers(keep ...uint32) int {
	defer c.lockGame()()
	sl, err := c.Slots()
	if err != nil {
		return 0
	}
	n := 0
next:
	for _, s := range sl {
		if s.EventID != c.IDs().Follower {
			continue
		}
		for _, k := range keep {
			if k != 0 && s.Addr == k {
				continue next
			}
		}
		if c.DestroyGhost(s) == nil {
			n++
		}
	}
	return n
}
