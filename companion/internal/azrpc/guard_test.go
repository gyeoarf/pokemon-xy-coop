package azrpc

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"
)

func guardFake(t *testing.T) (*Fake, *Client) {
	f := &Fake{Zone: 67, PlayerModel: 1, NPCModel: 2}
	addr, err := StartFake("127.0.0.1:0", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	return f, c
}

// Une scène commence entre la vérification de Calm (par RPC) et l'appel : le jeu refuse lui-même.
func TestCallCalmRefusedByGame(t *testing.T) {
	f, c := guardFake(t)
	f.SetBusy(true)
	if _, err := c.CallCalm(fnSetAnim, 0, 2); !errors.Is(err, ErrNotCalm) {
		t.Fatalf("appel pendant une scène : %v", err)
	}
	f.mu.Lock()
	refused := f.Refused
	f.mu.Unlock()
	if refused != 1 {
		t.Fatalf("%d refus", refused)
	}
	if g, _ := c.Gate(); g.Flag != 0 {
		t.Fatalf("boîte pas remise à zéro : drapeau %d", g.Flag)
	}
	// Model refusé : la table des modèles est remise comme avant.
	before, _ := c.Read(modelCount, 4)
	entry := make([]byte, 0x18)
	binary.LittleEndian.PutUint16(entry, 0x1234)
	if _, err := c.EnsureModel(0x1234, entry); !errors.Is(err, ErrNotCalm) {
		t.Fatalf("modèle pendant une scène : %v", err)
	}
	after, _ := c.Read(modelCount, 4)
	if string(before) != string(after) {
		t.Fatalf("compteur de modèles changé : %x -> %x", before, after)
	}
	// Jeu libre : l'appel passe.
	f.SetBusy(false)
	if _, err := c.CallCalm(fnSetAnim, 0, 2); err != nil {
		t.Fatal(err)
	}
}

// Kit mis à jour sans relancer le jeu : l'ancienne porte est remplacée par la nouvelle.
func TestOldGateReplaced(t *testing.T) {
	_, c := guardFake(t)
	if err := c.Write(gateCave, make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	if err := c.InstallGate(); err != nil {
		t.Fatal(err)
	}
	code, _ := hex.DecodeString(gateCode)
	cur, _ := c.Read(gateCave, uint32(len(code)))
	site, _ := c.Read(gateSite, 4)
	if string(cur) != string(code) || u32(site) != gateNewBL {
		t.Fatal("porte pas remplacée")
	}
	if len(code) > gateMbox-gateCave {
		t.Fatalf("code de la porte trop long (%d octets) : il déborde sur la boîte", len(code))
	}
}
