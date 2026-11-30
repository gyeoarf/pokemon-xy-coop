package romread

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// fakeDump écrit un .3ds minimal (NCSD, NCCH en 0x4000, RomFS vide) ; ivfc=false simule un contenu chiffré.
func fakeDump(t *testing.T, flags byte, ivfc bool) string {
	t.Helper()
	le := binary.LittleEndian
	b := make([]byte, 0x8000)
	copy(b[0x100:], "NCSD")
	le.PutUint32(b[0x120:], 0x4000/0x200)
	n := b[0x4000:]
	copy(n[0x100:], "NCCH")
	n[0x18F] = flags
	le.PutUint64(n[0x118:], 0x0004000000055E00)
	le.PutUint32(n[0x1B0:], 0x1000/0x200) // RomFS en NCCH + 0x1000
	if ivfc {
		copy(n[0x1000:], "IVFC")
	} else {
		copy(n[0x1000:], "\x8a\x13\xf0\x55")
	}
	p := filepath.Join(t.TempDir(), "Pokemon Y.3ds")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInspectAndFix(t *testing.T) {
	ok := fakeDump(t, 0x04, true)
	if c, err := Inspect(ok); err != nil || !c.Decrypted || !c.NoCrypto || c.Problem() != "" || c.FlagOffset != 0x418F || !c.IsPokemonXY() {
		t.Fatalf("jeu correct : %+v %v", c, err)
	}
	enc := fakeDump(t, 0x00, false)
	if c, _ := Inspect(enc); c.Decrypted || c.Problem() == "" {
		t.Fatalf("jeu chiffré non signalé : %+v", c)
	}
	if err := WriteFixedCopy(enc, enc+".x", nil); err == nil {
		t.Fatal("copie corrigée d'un jeu chiffré acceptée")
	}

	bad := fakeDump(t, 0x01, true) // déchiffré mais marqué chiffré (clé fixe)
	c, _ := Inspect(bad)
	if !c.Decrypted || c.NoCrypto || c.Problem() == "" {
		t.Fatalf("marquage manquant non signalé : %+v", c)
	}
	dst := FixedName(bad)
	if filepath.Base(dst) != "Pokemon Y (coop).3ds" {
		t.Fatalf("nom proposé : %s", dst)
	}
	if err := WriteFixedCopy(bad, dst, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	src, _ := os.ReadFile(bad)
	for i := range src {
		if i == 0x418F {
			if got[i] != 0x04 {
				t.Fatalf("octet des drapeaux : %02X", got[i])
			}
		} else if got[i] != src[i] {
			t.Fatalf("octet %#x modifié", i)
		}
	}
	if src[0x418F] != 0x01 {
		t.Fatal("original modifié")
	}
	if err := WriteFixedCopy(bad, dst, nil); err == nil {
		t.Fatal("copie existante écrasée")
	}
}
