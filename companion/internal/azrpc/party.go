package azrpc

import (
	"encoding/binary"
	"unicode/utf16"
)

// Équipe du joueur (X/Y 1.0) : emplacement i à 0x08CE1CE8 + 484*i, données PK6 chiffrées (232 octets)
// puis statistiques chiffrées (28 octets) à +0x158. Format PK6 d'après la documentation publique de PKHeX.
const (
	partyBase   = 0x08CE1CE8
	partyStride = 484
)

// Mon : ce qu'on montre d'un Pokémon de l'équipe.
type Mon struct {
	Species uint16 `json:"sp"`
	Level   uint8  `json:"lv"`
	HP      uint16 `json:"hp"`
	HPMax   uint16 `json:"hpmax"`
	Status  uint32 `json:"st,omitempty"`
	Item    uint16 `json:"item,omitempty"`
	Name    string `json:"name"` // surnom ; par défaut le nom de l'espèce dans la langue du joueur
}

var pk6Order = [24][4]int{{0, 1, 2, 3}, {0, 1, 3, 2}, {0, 2, 1, 3}, {0, 3, 1, 2}, {0, 2, 3, 1}, {0, 3, 2, 1}, {1, 0, 2, 3}, {1, 0, 3, 2},
	{2, 0, 1, 3}, {3, 0, 1, 2}, {2, 0, 3, 1}, {3, 0, 2, 1}, {1, 2, 0, 3}, {1, 3, 0, 2}, {2, 1, 0, 3}, {3, 1, 0, 2},
	{2, 3, 0, 1}, {3, 2, 0, 1}, {1, 2, 3, 0}, {1, 3, 2, 0}, {2, 1, 3, 0}, {3, 1, 2, 0}, {2, 3, 1, 0}, {3, 2, 1, 0}}

func pk6Crypt(data []byte, seed uint32) []byte {
	out := make([]byte, len(data))
	for i := 0; i+1 < len(data); i += 2 {
		seed = seed*0x41C64E6D + 0x6073
		binary.LittleEndian.PutUint16(out[i:], binary.LittleEndian.Uint16(data[i:])^uint16(seed>>16))
	}
	return out
}

// DecryptPK6 déchiffre 232 octets ; ok est faux si la somme de contrôle ne correspond pas.
func DecryptPK6(ek []byte) (plain []byte, ok bool) {
	if len(ek) < 232 {
		return nil, false
	}
	ec := binary.LittleEndian.Uint32(ek)
	body := pk6Crypt(ek[8:232], ec)
	sv := ((ec >> 13) & 31) % 24
	plain = append([]byte{}, ek[:8]...)
	for b := 0; b < 4; b++ {
		k := pk6Order[sv][b]
		plain = append(plain, body[k*56:(k+1)*56]...)
	}
	var sum uint16
	for i := 8; i < 232; i += 2 {
		sum += binary.LittleEndian.Uint16(plain[i:])
	}
	return plain, sum == binary.LittleEndian.Uint16(ek[6:])
}

// ReadParty lit l'équipe (emplacements vides ou illisibles ignorés).
func (c *Client) ReadParty() ([]Mon, error) {
	var out []Mon
	for i := 0; i < 6; i++ {
		base := uint32(partyBase + partyStride*i)
		ek, err := c.Read(base, 232)
		if err != nil {
			return nil, err
		}
		p, ok := DecryptPK6(ek)
		if !ok {
			continue
		}
		sp := binary.LittleEndian.Uint16(p[8:])
		if sp == 0 || sp > 721 {
			continue
		}
		es, err := c.Read(base+0x158, 28)
		if err != nil {
			return nil, err
		}
		st := pk6Crypt(es, binary.LittleEndian.Uint32(ek))
		var u []uint16
		for j := 0x40; j < 0x58; j += 2 {
			v := binary.LittleEndian.Uint16(p[j:])
			if v == 0 {
				break
			}
			u = append(u, v)
		}
		out = append(out, Mon{Species: sp, Item: binary.LittleEndian.Uint16(p[0x0A:]), Name: string(utf16.Decode(u)),
			Status: binary.LittleEndian.Uint32(st), Level: st[4], HP: binary.LittleEndian.Uint16(st[8:]), HPMax: binary.LittleEndian.Uint16(st[10:])})
	}
	return out, nil
}
