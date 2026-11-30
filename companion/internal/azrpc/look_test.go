package azrpc

import (
	"bytes"
	"testing"
)

// Apparence complète (0x48 octets) : coupée pour le réseau, la partie des kits 0.9.x d'abord.
func TestSplitJoinLook(t *testing.T) {
	full := make([]byte, LookSize)
	for i := range full {
		full[i] = byte(i + 1)
	}
	h, e := SplitLook(full)
	if len(h) != LookSizeOld || len(e) != LookSize-LookSizeOld {
		t.Fatalf("morceaux %d + %d", len(h), len(e))
	}
	if j := JoinLook(h, e); !bytes.Equal(j, full) || !LookFull(j) {
		t.Fatal("apparence recollée différente")
	}
	// Kit 0.9.x en face : pas de fin, l'apparence courte reste utilisable.
	if j := JoinLook(h, nil); len(j) != LookSizeOld || !LookOK(j) || LookFull(j) {
		t.Fatalf("apparence courte : %d octets", len(j))
	}
	// Fin de mauvaise longueur : ignorée.
	if j := JoinLook(h, e[:4]); len(j) != LookSizeOld {
		t.Fatalf("fin tronquée acceptée : %d octets", len(j))
	}
	// Début de mauvaise longueur : refusé.
	if JoinLook(h[:10], e) != nil || LookOK(full[:20]) {
		t.Fatal("apparence incomplète acceptée")
	}
	// Une apparence courte n'est pas coupée.
	if h, e := SplitLook(full[:LookSizeOld]); len(h) != LookSizeOld || e != nil {
		t.Fatal("apparence courte coupée")
	}
}

func TestAnimSpeedFor(t *testing.T) {
	for _, c := range []struct {
		friend, local float64
		want          float32
	}{{1, 1, 1}, {2, 1, 2}, {1, 2, 0.5}, {0, 2, 0.5}, {3, 0, 3}, {10, 1, 4}, {0.1, 1, 0.25}, {1.02, 1, 1}, {1.5, 1, 1.5}} {
		if got := AnimSpeedFor(c.friend, c.local); got != c.want {
			t.Errorf("AnimSpeedFor(%v, %v) = %v, attendu %v", c.friend, c.local, got, c.want)
		}
	}
}
