package azrpc

import (
	"encoding/binary"
	"testing"
)

// Un PK6 construit à la main survit au chiffrement puis au déchiffrement, et ses champs sont relus.
func TestPK6RoundTrip(t *testing.T) {
	for _, ec := range []uint32{0x12345678, 0xDEADBEEF, 0, 0x0001E000} {
		p := FakePK6(ec, 656, 12, 0x5C, "Grenousse", []uint16{1, 45, 0, 0})
		ek := EncryptPK6(p)
		got, ok := DecryptPK6(ek)
		if !ok {
			t.Fatalf("ec %08X : somme de contrôle refusée", ec)
		}
		for i := range p {
			if p[i] != got[i] && i != 6 && i != 7 {
				t.Fatalf("ec %08X : octet %#x différent", ec, i)
			}
		}
		m := monFromPK6(got, make([]byte, 28), "x")
		if m.Species != 656 || m.EC != ec || m.MetLoc != 12 || m.Ball != 4 || len(m.Moves) != 2 || m.Nature != 3 {
			t.Fatalf("ec %08X : relu %+v", ec, m)
		}
	}
	if binary.LittleEndian.Uint16(EncryptPK6(FakePK6(1, 1, 1, 1, "a", nil))[6:]) == 0 {
		t.Fatal("somme de contrôle non écrite")
	}
}
