package randomizer

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Tirage figé par version (choix de l'organisateur, 01/12 : un run en cours garde exactement le même
// tirage après une mise à jour du kit, chez les deux joueurs). Ce test calcule l'empreinte de chaque
// étape du tirage sur des données synthétiques, pour chaque version encore reproductible, et la compare
// à celle notée dans testdata/tirage-<version>.json. S'il échoue, une modification a changé le tirage
// d'une version existante : un run déjà commencé donnerait d'autres Pokémon après la mise à jour. Il faut
// alors monter Algo et garder l'ancien comportement derrière « if o.algo() < N ». Seulement si le contenu
// décompressé est identique (encodage LZ11 changé, par exemple), refaire les empreintes avec
// COOP_EMPREINTES=1 go test ./internal/randomizer -run TestDrawFrozen.

func sum(b ...[]byte) string {
	h := sha256.New()
	for _, x := range b {
		binary.Write(h, binary.LittleEndian, uint32(len(x)))
		h.Write(x)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// drawPrints : empreinte de chaque étape du tirage pour la version a.
func drawPrints(t *testing.T, a int) map[string]string {
	t.Helper()
	out := map[string]string{}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	evo := evoGarc()
	stages, err := Stages(evo)
	must(err)
	starters, err := StarterBases(evo)
	must(err)
	seeds := []uint64{1, 0x9E3779B97F4A7C15, 123456789}

	files := make([][]byte, 361)
	for i := range files {
		files[i] = CompressLZ11([]byte{1, 2, 3})
	}
	for _, z := range []int{12, 40, 259, 300} {
		files[z] = CompressLZ11(zone())
	}
	wild := garcOf(files)
	for _, opts := range []string{"", "base", "stade", "legendaires", "stade legendaires"} {
		o, err := ParseOptions(opts)
		must(err)
		o.Algo = a
		for _, s := range seeds {
			g, _, err := RandomizeWith(wild, s, o, stages)
			must(err)
			out[fmt.Sprintf("sauvages/%s/%d", opts, s)] = sum(g)
		}
	}

	td, tp := make([][]byte, 785), make([][]byte, 785)
	for i := range td {
		td[i] = make([]byte, 20)
	}
	for k, d := range []int{12, 37, 40, 200, 600} {
		td[d][0], td[d][3] = byte(2*(k%2)), byte(1+k%3) // format 0, ou 2 (objet tenu)
		for m := 0; m < 1+k%3; m++ {
			e := make([]byte, 8+int(td[d][0]))
			binary.LittleEndian.PutUint16(e[2:], uint16(10+5*m+k))
			binary.LittleEndian.PutUint16(e[4:], uint16(16+40*k+m))
			if td[d][0] == 2 {
				binary.LittleEndian.PutUint16(e[8:], uint16(656+k)) // gemme (méga)
			}
			tp[d] = append(tp[d], e...)
		}
	}
	tdg, tpg := garcOf(td), garcOf(tp)
	for _, opts := range []string{"dresseurs", "dresseurs base", "dresseurs megas-gardees", "dresseurs megas-echange"} {
		o, _ := ParseOptions(opts)
		o.Algo = a
		for _, s := range seeds {
			x, y, _, err := RandomizeTrainers(tdg, tpg, s, o, stages)
			must(err)
			out[fmt.Sprintf("dresseurs/%s/%d", opts, s)] = sum(x, y)
		}
	}

	field := make([]byte, giftOff+giftN*giftSize+16)
	copy(field[0x80:], "CRO0")
	for i := 0; i < giftN; i++ {
		binary.LittleEndian.PutUint16(field[giftOff+i*giftSize:], uint16(1+3*i))
		field[giftOff+i*giftSize+5] = 5
	}
	for i, sp := range []uint16{143, 150, 717, 716, 144} {
		binary.LittleEndian.PutUint16(field[staticOff+i*staticSize:], sp)
	}
	sel := make([]byte, 0x400)
	binary.LittleEndian.PutUint32(sel[0xB8:], 0x40)
	for k := 0; k < 6; k++ {
		binary.LittleEndian.PutUint16(sel[0x50+k*0x54:], uint16(1+3*k))
	}
	for _, opts := range []string{"starters", "starters histoire", "starters fixes-inchanges", "starters fixes-legendaires", "starters base"} {
		o, _ := ParseOptions(opts)
		o.Algo = a
		for _, s := range seeds {
			f, g, _, err := RandomizeGifts(field, sel, s, o, stages, starters)
			must(err)
			out[fmt.Sprintf("dons/%s/%d", opts, s)] = sum(f, g)
		}
	}

	code := make([]byte, 0x2000)
	copy(code[0x1000:], tmSig)
	off := 0x1000 + len(tmSig)
	for k := 0; k < tmCount; k++ {
		binary.LittleEndian.PutUint16(code[off+2*k:], uint16(400+k))
	}
	for _, s := range seeds {
		ips, _, err := TMPatch(code, s)
		must(err)
		out[fmt.Sprintf("ct/%d", s)] = sum(ips)
	}

	mk := func(off int, items []uint16) []byte {
		d := make([]byte, off+12*len(items))
		for i := range d[:off] {
			d[i] = byte(i * 7)
		}
		for i, it := range items {
			binary.LittleEndian.PutUint16(d[off+12*i:], it)
			binary.LittleEndian.PutUint32(d[off+12*i+4:], 0xFFFFFF00|uint32(i))
		}
		return d
	}
	var fi, hi []uint16
	for i := 0; i < 40; i++ {
		fi, hi = append(fi, uint16(17+i)), append(hi, uint16(40+i))
	}
	sc := make([][]byte, 30)
	for i := range sc {
		sc[i] = []byte{byte(i), 0, 0, 0}
	}
	sc[fieldItemsEntry] = amxOf(mk(fieldItemsOff, fi))
	sc[hiddenItemsEntry] = amxOf(mk(hiddenItemsOff, hi))
	scripts := garcOf(sc)
	for _, s := range seeds {
		g, _, err := RandomizeItems(scripts, s)
		must(err)
		out[fmt.Sprintf("objets/%d", s)] = sum(g)
	}

	pers, _ := personalGarc()
	ab, _ := abilityGarc()
	lv := levelUpGarc()
	for _, s := range seeds {
		for _, fam := range []bool{false, true} {
			g, _, err := RandomizeTMCompat(pers, evo, s, fam)
			must(err)
			out[fmt.Sprintf("apprenants/%v/%d", fam, s)] = sum(g)
			g, _, err = RandomizeAbilities(ab, evo, s, fam)
			must(err)
			out[fmt.Sprintf("talents/%v/%d", fam, s)] = sum(g)
		}
		g, _, err := RandomizeLevelUp(lv, s)
		must(err)
		out[fmt.Sprintf("attaques/%d", s)] = sum(g)
	}
	return out
}

func TestDrawFrozen(t *testing.T) {
	for a := MinAlgo; a <= Algo; a++ {
		path := filepath.Join("testdata", fmt.Sprintf("tirage-%d.json", a))
		got := drawPrints(t, a)
		if os.Getenv("COOP_EMPREINTES") == "1" {
			b, _ := json.MarshalIndent(got, "", "  ")
			if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("empreintes de la version %d absentes (%v) : une version publiée doit les garder", a, err)
		}
		var want map[string]string
		if err := json.Unmarshal(b, &want); err != nil {
			t.Fatal(err)
		}
		var bad []string
		for k, v := range want {
			if got[k] != v {
				bad = append(bad, k)
			}
		}
		sort.Strings(bad)
		if len(bad) > 0 {
			t.Fatalf("tirage de la version %d changé (%s) : un run en cours changerait après la mise à jour ; montez Algo et gardez l'ancien tirage derrière la version", a, strings.Join(bad, ", "))
		}
		if len(want) < 50 {
			t.Fatalf("version %d : seulement %d empreintes", a, len(want))
		}
	}
}

// Les deux joueurs mettent à jour à des moments différents : le run créé en version 6 est refait à
// l'identique par un kit dont la version actuelle est plus récente, et les fichiers déjà posés restent.
func TestRunKeepsItsDraw(t *testing.T) {
	o, _ := ParseOptions("stade dresseurs starters ct")
	o.Algo = LegacyAlgo
	if err := o.CheckAlgo(); err != nil {
		t.Fatal(err)
	}
	cur := o
	cur.Algo = 0
	if o.algo() != 6 || cur.algo() != Algo {
		t.Fatal("version demandée mal lue")
	}
	m := mark{Seed: 77, Algo: 6, Opts: "stade,dresseurs,starters,ct"}
	if !m.keeps(77, o) {
		t.Fatal("fichiers du run (même graine, options, version) refaits")
	}
	if !m.keeps(77, mustOpts(t, "ct starters dresseurs stade", 6)) {
		t.Fatal("même options écrites autrement : fichiers refaits")
	}
	if m.keeps(78, o) || m.keeps(77, mustOpts(t, "stade", 6)) {
		t.Fatal("autre run gardé")
	}
	old := mark{Seed: 77, Algo: 5, Opts: m.Opts}
	if old.keeps(77, o) {
		t.Fatal("fichiers d'une autre version gardés pour ce run")
	}
	newer := o
	newer.Algo = Algo + 1
	if err := newer.CheckAlgo(); err == nil || !strings.Contains(err.Error(), "mettez Coop XY à jour") {
		t.Fatalf("run d'une version plus récente accepté : %v", err)
	}
	older := o
	older.Algo = MinAlgo - 1
	if older.CheckAlgo() == nil {
		t.Fatal("version plus reproductible acceptée")
	}
	// Même tirage demandé par un joueur à jour et par l'autre : mêmes fichiers.
	a, b := drawPrints(t, 6), drawPrints(t, LegacyAlgo)
	for k := range a {
		if a[k] != b[k] {
			t.Fatalf("%s différent", k)
		}
	}
}

func mustOpts(t *testing.T, s string, a int) Options {
	o, err := ParseOptions(s)
	if err != nil {
		t.Fatal(err)
	}
	o.Algo = a
	return o
}
