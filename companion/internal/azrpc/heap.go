package azrpc

import "errors"

// Tas mémoire de la carte (relevés du Mac le 02/12, X 1.0 et Y 1.0, même adresse partout et après
// relance) : les modèles chargés sur la carte (héros, Pokémon qui suivent convertis, tenue d'un ami de
// l'autre sexe : 2513 Ko) viennent de ce tas. Quand un modèle demandé dépasse son plus grand bloc libre,
// le jeu se rabat ailleurs puis se fige (gel des deux jeux à Neuvartault : 245 Ko demandés, 220 libres).
//
// En-tête (depuis la signature « HPXE ») : +0x18 début, +0x1C fin de la zone, +0x24 premier bloc libre.
// Bloc : +0 u16 « FR » (0x4652) libre ou « UD » (0x5544) utilisé, +4 u32 taille, +0xC bloc suivant.
const (
	mapHeap      = 0x144F0210
	heapMagic    = 0x45585048
	heapFreeHead = 0x24
	blockFree    = 0x4652
)

// ErrHeapUnknown : l'en-tête du tas n'est pas celui attendu (autre version, mémoire en cours de reconstruction).
var ErrHeapUnknown = errors.New("tas de la carte introuvable")

// MapHeapLargest renvoie le plus grand bloc libre du tas de la carte (octets).
func (c *Client) MapHeapLargest() (int, error) {
	h, err := c.Read(mapHeap, 0x28)
	if err != nil {
		return 0, err
	}
	if u32(h) != heapMagic {
		return 0, ErrHeapUnknown
	}
	lo, hi := u32(h[0x18:]), u32(h[0x1C:])
	if lo >= hi || lo < 0x14000000 || hi > 0x18000000 {
		return 0, ErrHeapUnknown
	}
	best := 0
	b := u32(h[heapFreeHead:])
	for i := 0; b != 0 && i < 64; i++ {
		if b < lo || b+16 > hi {
			return 0, ErrHeapUnknown
		}
		d, err := c.Read(b, 16)
		if err != nil {
			return 0, err
		}
		if u16(d) != blockFree {
			return 0, ErrHeapUnknown
		}
		if n := int(u32(d[4:])); n > best && n < int(hi-lo) {
			best = n
		}
		b = u32(d[0xC:])
	}
	return best, nil
}
