package azrpc

import (
	"encoding/binary"
	"unicode/utf16"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// Équipe du joueur (X/Y 1.0) : emplacement i à 0x08CE1CE8 + 484*i, données PK6 chiffrées (232 octets)
// puis statistiques chiffrées (28 octets) à +0x158. Format PK6 d'après la documentation publique de PKHeX.
const (
	partyBase   = 0x08CE1CE8
	partyStride = 484
)

// Mon : ce qu'on montre d'un Pokémon de l'équipe (même forme que dans le protocole réseau).
type Mon = proto.TeamMon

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
		out = append(out, monFromPK6(p, st, string(utf16.Decode(u))))
	}
	return out, nil
}

// monFromPK6 : champs utiles d'un PK6 déchiffré (p, 232 octets) et de ses statistiques (st, 28 octets).
// Décalages d'après la documentation publique de PKHeX (PK6).
func monFromPK6(p, st []byte, name string) Mon {
	le := binary.LittleEndian
	m := Mon{
		Species: le.Uint16(p[0x08:]), Item: le.Uint16(p[0x0A:]), Name: name,
		Status: le.Uint32(st), Level: st[4], HP: le.Uint16(st[8:]), HPMax: le.Uint16(st[10:]),
		EC: le.Uint32(p[0x00:]), Ability: uint16(p[0x14]), Nature: p[0x1C],
		Gender: (p[0x1D] >> 1) & 3, Form: p[0x1D] >> 3, Ball: p[0xDC], MetLoc: le.Uint16(p[0xDA:]), EggLoc: le.Uint16(p[0xD8:]),
		HT: p[0x93] != 0, // dresseur actuel (0 = dresseur d'origine)
	}
	for i := 0; i < 4; i++ {
		if mv := le.Uint16(p[0x5A+2*i:]); mv != 0 {
			m.Moves = append(m.Moves, mv)
		}
	}
	iv := le.Uint32(p[0x74:])
	m.Egg = iv&(1<<30) != 0
	pid := le.Uint32(p[0x18:])
	tsv := uint32(le.Uint16(p[0x0C:]) ^ le.Uint16(p[0x0E:]))
	m.Shiny = (tsv ^ (pid >> 16) ^ (pid & 0xFFFF)) < 16
	return m
}

// EncryptPK6 chiffre un PK6 en clair (232 octets) : inverse de DecryptPK6, somme de contrôle recalculée.
// Sert au faux Azahar et aux tests.
func EncryptPK6(plain []byte) []byte {
	p := append([]byte{}, plain[:232]...)
	var sum uint16
	for i := 8; i < 232; i += 2 {
		sum += binary.LittleEndian.Uint16(p[i:])
	}
	binary.LittleEndian.PutUint16(p[6:], sum)
	ec := binary.LittleEndian.Uint32(p)
	sv := ((ec >> 13) & 31) % 24
	body := make([]byte, 224)
	for b := 0; b < 4; b++ {
		k := pk6Order[sv][b] // le bloc en position b du clair vient du bloc k du chiffré
		copy(body[k*56:], p[8+b*56:8+(b+1)*56])
	}
	return append(p[:8], pk6Crypt(body, ec)...)
}

// CryptStats chiffre ou déchiffre les 28 octets de statistiques (même opération dans les deux sens).
func CryptStats(st []byte, ec uint32) []byte { return pk6Crypt(st, ec) }

// FakePK6 construit un PK6 en clair minimal (faux Azahar, tests) : espèce, lieu de rencontre, PID,
// surnom, attaques ; nature 3, balle 4 (Poké Ball).
func FakePK6(ec uint32, species, met uint16, pid uint32, name string, moves []uint16) []byte {
	le := binary.LittleEndian
	p := make([]byte, 232)
	le.PutUint32(p[0x00:], ec)
	le.PutUint16(p[0x08:], species)
	le.PutUint32(p[0x18:], pid)
	p[0x1C] = 3
	p[0xDC] = 4
	le.PutUint16(p[0xDA:], met)
	for i, r := range utf16.Encode([]rune(name)) {
		if i < 12 {
			le.PutUint16(p[0x40+2*i:], r)
		}
	}
	for i, mv := range moves {
		if i < 4 {
			le.PutUint16(p[0x5A+2*i:], mv)
		}
	}
	return p
}

// ZeroHP met à 0 les PV du Pokémon de l'équipe dont la constante de chiffrement est ec (Soul Link :
// Pokémon d'un lien rompu, rendu inutilisable). N'écrit que les 2 octets chiffrés des PV courants
// (statistiques +0x158, octets 8-9) : le reste de l'emplacement n'est pas touché. Renvoie vrai si
// une écriture a eu lieu (faux : absent de l'équipe ou déjà à 0).
// EXPÉRIMENTAL : jamais essayé dans le vrai jeu.
// old : PV d'avant (rendus par RestoreHP quand la règle stricte des paires le libère).
func (c *Client) ZeroHP(ec uint32) (old uint16, ok bool, err error) {
	return c.editHP(ec, func(hp, max uint16) (uint16, bool) { return 0, hp != 0 })
}

// RestoreHP rend des PV à un Pokémon tenu à 0 PV (paires strictes : son partenaire est revenu) :
// seulement s'il est encore à 0, jamais plus que son maximum. Renvoie les PV écrits.
func (c *Client) RestoreHP(ec uint32, want uint16) (uint16, bool, error) {
	return c.editHP(ec, func(hp, max uint16) (uint16, bool) {
		if hp != 0 || want == 0 {
			return 0, false
		}
		return min(want, max), true
	})
}

// editHP réécrit les PV courants (2 octets chiffrés, statistiques +0x158 octets 8-9) du Pokémon ec de
// l'équipe ; f reçoit les PV et le maximum, et dit quoi écrire. Rien d'autre n'est touché. Renvoie
// aussi les PV d'avant.
func (c *Client) editHP(ec uint32, f func(hp, max uint16) (uint16, bool)) (uint16, bool, error) {
	for i := 0; i < 6; i++ {
		base := uint32(partyBase + partyStride*i)
		ek, err := c.Read(base, 232)
		if err != nil {
			return 0, false, err
		}
		if binary.LittleEndian.Uint32(ek) != ec {
			continue
		}
		if _, ok := DecryptPK6(ek); !ok {
			return 0, false, nil
		}
		es, err := c.Read(base+0x158, 28)
		if err != nil {
			return 0, false, err
		}
		st := pk6Crypt(es, ec)
		hp, max := binary.LittleEndian.Uint16(st[8:]), binary.LittleEndian.Uint16(st[10:])
		v, ok := f(hp, max)
		if !ok {
			return hp, false, nil
		}
		binary.LittleEndian.PutUint16(st[8:], v)
		enc := pk6Crypt(st, ec)
		return hp, true, c.Write(base+0x158+8, enc[8:10])
	}
	return 0, false, nil
}
