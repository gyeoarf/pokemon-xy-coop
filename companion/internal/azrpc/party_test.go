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

func TestReadBattle(t *testing.T) {
	f := &Fake{Zone: 7}
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if k, _, err := c.Proc(); err != nil || k != ProcFree {
		t.Fatalf("libre : %v %v", k, err)
	}
	if _, err := c.ReadBattle(); err == nil {
		t.Fatal("combat lu hors combat")
	}
	f.SetBattle([]BattleMon{{653, 21, 17, 7}, {661, 16, 8, 4}}, []BattleMon{{13, 14, 14, 3}})
	b, err := c.ReadBattle()
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Mine) != 2 || b.Mine[0] != (BattleMon{653, 21, 17, 7}) || len(b.Foes) != 1 || b.Foes[0].Species != 13 {
		t.Fatalf("combat : %+v", b)
	}
	f.SetCatchScreen()
	if k, _, _ := c.Proc(); k != ProcCatch {
		t.Fatalf("capture : %v", k)
	}
	f.SetBattle(nil, nil)
	if k, _, _ := c.Proc(); k != ProcFree {
		t.Fatalf("fin : %v", k)
	}
}

func TestReadBoxes(t *testing.T) {
	f := &Fake{}
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	f.SetBoxMon(0, FakeMon{EC: 0x77, Species: 16, Met: 12, Name: "Roucool"})
	f.SetBoxMon(929, FakeMon{EC: 0x78, Species: 19, Met: 12, Name: "Rattata"})
	got, err := c.ReadBoxes()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Slot != 0 || got[0].Mon.EC != 0x77 || got[0].Mon.MetLoc != 12 || got[1].Slot != 929 || got[1].Mon.Name != "Rattata" {
		t.Fatalf("boîtes : %+v", got)
	}
}
