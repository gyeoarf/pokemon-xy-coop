package randomizer

import (
	"encoding/binary"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/romread"
)

func abilityGarc() ([]byte, int) {
	return personalGarcWith(func(i int, e []byte) {
		a := byte(1 + i%150)
		if i%4 == 0 {
			e[abilityOff], e[abilityOff+1], e[abilityOff+2] = a, a, a+1 // un seul talent
		} else {
			e[abilityOff], e[abilityOff+1], e[abilityOff+2] = a, a+1, a+2
		}
		if i == 1 {
			e[abilityOff], e[abilityOff+1], e[abilityOff+2] = 65, 65, 34
		}
	})
}

func TestAbilities(t *testing.T) {
	g, n := abilityGarc()
	ab := func(d []byte, i int) [3]byte {
		subs, err := romread.GarcEntry(d, i)
		if err != nil {
			t.Fatal(err)
		}
		e := subs[0]
		return [3]byte{e[abilityOff], e[abilityOff+1], e[abilityOff+2]}
	}
	for _, fam := range []bool{false, true} {
		out, changed, err := RandomizeAbilities(g, evoGarc(), 9, fam)
		if err != nil || changed < 600 {
			t.Fatalf("%v %d", err, changed)
		}
		for _, i := range []int{1, 2, 3, 4, 8, 25, 300, 722, 723} {
			a, b := ab(g, i), ab(out, i)
			if (a[0] == a[1]) != (b[0] == b[1]) {
				t.Fatalf("entrée %d : nombre de talents changé %v -> %v", i, a, b)
			}
			for _, x := range b {
				if x == 0 || x > maxAbility || bannedAbility[x] {
					t.Fatalf("entrée %d : talent %d", i, x)
				}
			}
			if b[0] == b[2] || b[1] == b[2] {
				t.Fatalf("entrée %d : talent caché en double %v", i, b)
			}
		}
		// Le reste de la fiche ne bouge pas, la recopie suit.
		orig, _ := romread.GarcEntry(g, 25)
		now, _ := romread.GarcEntry(out, 25)
		if string(orig[0][:abilityOff]) != string(now[0][:abilityOff]) || string(orig[0][abilityOff+3:]) != string(now[0][abilityOff+3:]) {
			t.Fatal("autres octets de la fiche changés")
		}
		all, _ := romread.GarcEntry(out, n)
		if string(all[0][25*personalSize:26*personalSize]) != string(now[0]) {
			t.Fatal("recopie non mise à jour")
		}
		if fam {
			// Bulbizarre (1 talent) et Herbizarre (2 talents d'origine) : mêmes talents tirés, sauf le
			// second qui suit le nombre de talents de chacun.
			if a, b := ab(out, 2), ab(out, 3); a != b {
				t.Fatalf("famille : %v / %v", a, b)
			}
			if a, b := ab(out, 10), ab(out, 722); a[0] != b[0] || a[2] != b[2] {
				t.Fatalf("forme : %v / %v", a, b)
			}
		} else if ab(out, 2) == ab(out, 3) {
			t.Fatal("sans famille, mêmes talents pour deux espèces")
		}
		again, _, _ := RandomizeAbilities(g, evoGarc(), 9, fam)
		if string(again) != string(out) {
			t.Fatal("même graine, tirage différent")
		}
	}
	bad, _ := personalGarc() // talents de Bulbizarre absents
	if _, _, err := RandomizeAbilities(bad, evoGarc(), 9, false); err == nil {
		t.Fatal("fiche sans talents acceptée")
	}
}

func levelUpGarc() []byte {
	files := make([][]byte, 723)
	files[0] = []byte{0, 0, 0, 0}
	for i := 1; i < len(files); i++ {
		var e []byte
		pairs := [][2]uint16{{uint16(1 + i%600), 1}, {uint16(2 + i%600), 1}, {45, 5}, {73, 9}, {uint16(100 + i%400), 20}}
		if i == 1 {
			pairs[0] = [2]uint16{33, 1}
		}
		for _, p := range pairs[:2+i%4] {
			e = binary.LittleEndian.AppendUint16(e, p[0])
			e = binary.LittleEndian.AppendUint16(e, p[1])
		}
		e = append(e, 0xFF, 0xFF, 0xFF, 0xFF)
		files[i] = e
	}
	return garcOf(files)
}

func TestLevelUp(t *testing.T) {
	g := levelUpGarc()
	out, n, err := RandomizeLevelUp(g, 3)
	if err != nil || n != 722 {
		t.Fatalf("%v %d", err, n)
	}
	isDamaging := map[uint16]bool{}
	for _, m := range damaging {
		isDamaging[m] = true
	}
	before, _ := romread.Garc(g)
	after, _ := romread.Garc(out)
	for i := 1; i < len(before); i++ {
		a, b := before[i], after[i]
		if len(a) != len(b) {
			t.Fatalf("entrée %d : taille changée", i)
		}
		seen := map[uint16]bool{}
		for p := 0; p+4 <= len(b); p += 4 {
			m, lv := binary.LittleEndian.Uint16(b[p:]), binary.LittleEndian.Uint16(b[p+2:])
			if m == 0xFFFF {
				if binary.LittleEndian.Uint16(a[p:]) != 0xFFFF || lv != 0xFFFF {
					t.Fatalf("entrée %d : fin de liste déplacée", i)
				}
				break
			}
			if lv != binary.LittleEndian.Uint16(a[p+2:]) {
				t.Fatalf("entrée %d : niveau changé", i)
			}
			if m == 0 || m > maxMove || m == 165 || seen[m] {
				t.Fatalf("entrée %d : attaque %d", i, m)
			}
			seen[m] = true
			if p == 0 && !isDamaging[m] {
				t.Fatalf("entrée %d : première attaque %d sans dégâts", i, m)
			}
		}
	}
	if string(after[0]) != string(before[0]) {
		t.Fatal("entrée 0 changée")
	}
	again, _, _ := RandomizeLevelUp(g, 3)
	other, _, _ := RandomizeLevelUp(g, 4)
	if string(again) != string(out) || string(other) == string(out) {
		t.Fatal("tirage non déterministe ou indépendant de la graine")
	}
	if _, _, err := RandomizeLevelUp(garcOf([][]byte{{0, 0, 0, 0}}), 3); err == nil {
		t.Fatal("archive trop courte acceptée")
	}
}
