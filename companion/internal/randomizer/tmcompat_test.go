package randomizer

import (
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

func personalGarc() ([]byte, int) { return personalGarcWith(nil) }

// personalGarcWith : fiches synthétiques ; mod retouche chaque entrée avant la recopie finale.
func personalGarcWith(mod func(i int, e []byte)) ([]byte, int) {
	n := 722 + 3 // espèces 0..721, trois formes
	entries := make([][]byte, n+1)
	var all []byte
	for i := 0; i < n; i++ {
		e := make([]byte, personalSize)
		for b := 0; b < 105; b++ {
			if (i+b)%3 == 0 || b == 102 && i%2 == 0 {
				e[tmBitsOff+b/8] |= 1 << (b % 8)
			}
		}
		entries[i] = e
	}
	copy(entries[1], []byte{45, 49, 49, 45, 65, 65, 11, 3})
	entries[1][tmBitsOff+2] = 0xFF // Bulbizarre : 8 CT de plus que Herbizarre ne l'impose pas
	le.PutUint16(entries[10][formFirstOff:], 722)
	entries[10][formCountOff] = 3
	for i := 0; i < n; i++ {
		if mod != nil {
			mod(i, entries[i])
		}
		all = append(all, entries[i]...)
	}
	entries[n] = all
	return garcOf(entries), n
}

func TestTMCompat(t *testing.T) {
	g, n := personalGarc()
	bits := func(d []byte, i int) []bool {
		subs, err := romread.GarcEntry(d, i)
		if err != nil {
			t.Fatal(err)
		}
		r := make([]bool, 105)
		for b := range r {
			r[b] = subs[0][tmBitsOff+b/8]&(1<<(b%8)) != 0
		}
		return r
	}
	cnt := func(s []bool) int {
		c := 0
		for _, v := range s[:100] {
			if v {
				c++
			}
		}
		return c
	}
	for _, fam := range []bool{false, true} {
		out, changed, err := RandomizeTMCompat(g, evoGarc(), 5, fam)
		if err != nil || changed < 500 {
			t.Fatalf("%v %d", err, changed)
		}
		for _, i := range []int{1, 2, 3, 25, 722, 723} {
			a, b := bits(g, i), bits(out, i)
			if cnt(b) < cnt(a) || !fam && cnt(b) != cnt(a) {
				t.Fatalf("famille %v, entrée %d : %d CT au lieu de %d", fam, i, cnt(b), cnt(a))
			}
			for h := 100; h < 105; h++ {
				if a[h] != b[h] {
					t.Fatal("CS changée")
				}
			}
		}
		all, _ := romread.GarcEntry(out, n)
		for _, i := range []int{1, 2, 300, 723} {
			e, _ := romread.GarcEntry(out, i)
			if string(all[0][i*personalSize:(i+1)*personalSize]) != string(e[0]) {
				t.Fatalf("recopie de l'entrée %d non mise à jour", i)
			}
		}
		if fam {
			for _, p := range [][2]int{{1, 2}, {2, 3}, {10, 722}, {10, 11}} {
				a, b := bits(out, p[0]), bits(out, p[1])
				for k := 0; k < 100; k++ {
					if a[k] && !b[k] {
						t.Fatalf("%d -> %d : CT %d perdue", p[0], p[1], k+1)
					}
				}
			}
		}
		again, _, _ := RandomizeTMCompat(g, evoGarc(), 5, fam)
		if string(again) != string(out) {
			t.Fatal("même graine, tirage différent")
		}
	}
	bad, _ := personalGarc()
	bad[len(bad)-1] ^= 0xFF
	if _, _, err := RandomizeTMCompat(bad, evoGarc(), 5, false); err == nil {
		t.Fatal("recopie incohérente acceptée")
	}
}
