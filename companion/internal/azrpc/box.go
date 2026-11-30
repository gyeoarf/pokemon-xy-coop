package azrpc

import (
	"encoding/binary"
	"unicode/utf16"
)

// Boîtes du PC (relevé du 30/11 sur X 1.0, capture avec l'équipe pleine : le Pokémon arrive dans la
// première case libre de la boîte courante). 31 boîtes de 30 cases, à la suite à partir de 0x08C861B8 ;
// chaque case est un PK6 chiffré de 232 octets, sans les statistiques d'équipe. Une case vide n'est pas
// remplie de zéros : son espèce déchiffrée vaut 0. Y 1.0 : même adresse supposée [H].
const (
	boxBase   = 0x08C861B8
	boxSlots  = 31 * 30
	boxStride = 232
	boxChunk  = 120 // cases par lecture (27 840 octets, sous la limite de 32 Kio d'un paquet RPC)
)

// BoxMon : Pokémon d'une case du PC (niveau et PV inconnus : pas de statistiques dans les boîtes).
type BoxMon struct {
	Slot int // 0 à 929 (boîte = Slot/30)
	Mon  Mon
}

// ReadBoxes lit toutes les cases occupées du PC (8 lectures).
func (c *Client) ReadBoxes() ([]BoxMon, error) {
	var out []BoxMon
	for first := 0; first < boxSlots; first += boxChunk {
		n := min(boxChunk, boxSlots-first)
		d, err := c.Read(uint32(boxBase+boxStride*first), uint32(boxStride*n))
		if err != nil {
			return nil, err
		}
		for i := 0; i < n; i++ {
			p, ok := DecryptPK6(d[boxStride*i : boxStride*(i+1)])
			if !ok {
				continue
			}
			sp := binary.LittleEndian.Uint16(p[8:])
			if sp == 0 || sp > 721 {
				continue
			}
			var u []uint16
			for j := 0x40; j < 0x58; j += 2 {
				v := binary.LittleEndian.Uint16(p[j:])
				if v == 0 {
					break
				}
				u = append(u, v)
			}
			out = append(out, BoxMon{Slot: first + i, Mon: monFromPK6(p, make([]byte, 28), string(utf16.Decode(u)))})
		}
	}
	return out, nil
}
