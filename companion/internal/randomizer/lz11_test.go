package randomizer

import (
	"bytes"
	"math/rand"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/gfx"
)

func TestLZ11(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var cases [][]byte
	cases = append(cases, nil, []byte{7}, []byte{1, 2, 3}, make([]byte, 100000))
	// Données proches d'une zone : motifs répétés, quelques octets au hasard.
	z := make([]byte, 17020)
	for i := range z {
		switch {
		case i%94 < 40:
			z[i] = byte(i % 7)
		case i%5 == 0:
			z[i] = byte(r.Intn(256))
		}
	}
	cases = append(cases, z)
	rnd := make([]byte, 5000)
	r.Read(rnd)
	cases = append(cases, rnd)
	long := bytes.Repeat([]byte("abcdefgh"), 20000)
	cases = append(cases, long)
	for k, d := range cases {
		t0 := time.Now()
		c := CompressLZ11(d)
		if time.Since(t0) > 2*time.Second {
			t.Errorf("cas %d : compression trop lente (%v)", k, time.Since(t0))
		}
		back, err := gfx.Decompress(c)
		if err != nil || !bytes.Equal(back, d) && len(d) > 0 {
			t.Fatalf("cas %d : aller-retour faux (%v)", k, err)
		}
		if len(d) == 100000 && len(c) > 100 || k == 4 && len(c) > len(d)/2 {
			t.Fatalf("cas %d : %d octets -> %d, compression trop faible", k, len(d), len(c))
		}
		if len(d) > 0 && len(c) > len(d)+len(d)/8+12 {
			t.Fatalf("cas %d : %d octets -> %d", k, len(d), len(c))
		}
	}
}
