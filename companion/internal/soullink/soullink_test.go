package soullink

import (
	"encoding/json"
	"math/rand"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

type gen struct {
	n  map[string]uint64
	at int64
}

func (g *gen) ev(origin, kind string, data any) proto.Event {
	if g.n == nil {
		g.n = map[string]uint64{}
	}
	g.n[origin]++
	g.at += 1000
	raw, _ := json.Marshal(data)
	return proto.Event{Origin: origin, N: g.n[origin], Kind: kind, At: g.at, Data: raw}
}

func scenario() []proto.Event {
	var g gen
	return []proto.Event{
		g.ev("A", KindRun, RunData{Run: "r1", Name: "test", Players: []string{"A", "B"}}),
		g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 10, EC: 1, Species: 656, Name: "Grenousse"}),
		g.ev("B", KindCatch, CatchData{Run: "r1", Loc: 10, EC: 2, Species: 650, Name: "Marisson"}),
		g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 10, EC: 3, Name: "Doublon"}), // pas la 1re rencontre
		g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 20, EC: 4, Name: "Passerouge"}),
		g.ev("B", KindCatch, CatchData{Run: "r1", Loc: 20, EC: 5, Name: "Chenipan"}),
		g.ev("B", KindFaint, MonRef{Run: "r1", EC: 5}), // rompt le lien 20
		g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 30, EC: 6, Name: "Fouinette"}),
		g.ev("B", KindMiss, MissData{Run: "r1", Loc: 30}),                           // rompt le lien 30
		g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 40, EC: 7, Name: "Pikachu"}), // en attente
		g.ev("C", KindCatch, CatchData{Run: "r1", Loc: 50, EC: 8}),                  // joueur hors run
		g.ev("A", KindApplied, MonRef{Run: "r1", EC: 4}),
	}
}

func TestRules(t *testing.T) {
	r := Build(scenario())
	run := r.Runs["r1"]
	if run == nil || r.Last != "r1" {
		t.Fatal("run absent")
	}
	want := map[uint16]LinkState{10: Alive, 20: Broken, 30: Broken, 40: Waiting}
	for loc, st := range want {
		if l := run.Links[loc]; l == nil || l.State != st {
			t.Fatalf("lieu %d : état %v, attendu %v", loc, l, st)
		}
	}
	if run.Links[50] != nil || len(run.Ignored) != 2 {
		t.Fatalf("événements écartés : %v", run.Ignored)
	}
	// A : Passerouge déjà appliqué, reste Fouinette ; B : Chenipan (K.O. lui-même).
	if got := run.ToApply("A"); len(got) != 1 || got[0].EC != 6 {
		t.Fatalf("A doit appliquer %v", got)
	}
	if got := run.ToApply("B"); len(got) != 1 || got[0].EC != 5 {
		t.Fatalf("B doit appliquer %v", got)
	}
	t.Log("\n" + run.Summary(func(s string) string { return s }))
}

// Même registre quel que soit l'ordre d'arrivée et avec des doublons (resynchronisation).
func TestOrderAndDuplicates(t *testing.T) {
	base := Build(scenario()).Runs["r1"].Summary(func(s string) string { return s })
	for i := 0; i < 50; i++ {
		evs := scenario()
		evs = append(evs, evs[3], evs[6], evs[0])
		rand.Shuffle(len(evs), func(a, b int) { evs[a], evs[b] = evs[b], evs[a] })
		if got := Build(evs).Runs["r1"].Summary(func(s string) string { return s }); got != base {
			t.Fatalf("ordre %d : registre différent\n%s\n---\n%s", i, got, base)
		}
	}
}

// Capture du partenaire après la rupture : son Pokémon est aussi à appliquer.
func TestLateCatchOnBrokenLink(t *testing.T) {
	var g gen
	evs := []proto.Event{
		g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B"}}),
		g.ev("A", KindCatch, CatchData{Run: "r", Loc: 1, EC: 11, Name: "x"}),
		g.ev("A", KindFaint, MonRef{Run: "r", EC: 11}),
		g.ev("B", KindCatch, CatchData{Run: "r", Loc: 1, EC: 12, Name: "y"}),
	}
	run := Build(evs).Runs["r"]
	if run.Links[1].State != Broken || len(run.ToApply("B")) != 1 {
		t.Fatalf("lien %v, B doit appliquer %v", run.Links[1].State, run.ToApply("B"))
	}
}

// Boucle complète : l'équipe lue chez chaque joueur produit les événements, le registre les relit.
func TestObserveFromTeams(t *testing.T) {
	var g gen
	evs := []proto.Event{g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B"}})}
	step := func(who string, team []proto.TeamMon) []Out {
		run := Build(evs).Runs["r"]
		outs := Observe(run, who, team)
		for _, o := range outs {
			evs = append(evs, g.ev(who, o.Kind, o.Data))
		}
		return outs
	}
	starterA := proto.TeamMon{EC: 11, Species: 650, Name: "Marisson", MetLoc: 8, HP: 20, HPMax: 20}
	starterB := proto.TeamMon{EC: 21, Species: 653, Name: "Feunnec", MetLoc: 8, HP: 20, HPMax: 20}
	egg := proto.TeamMon{EC: 12, Egg: true, MetLoc: 30}
	traded := proto.TeamMon{EC: 13, HT: true, MetLoc: 30, Name: "Echange"}
	if o := step("A", []proto.TeamMon{starterA, egg, traded}); len(o) != 1 || o[0].Kind != KindCatch {
		t.Fatalf("A : une seule capture attendue (ni œuf ni échangé), obtenu %+v", o)
	}
	if o := step("A", []proto.TeamMon{starterA}); len(o) != 0 {
		t.Fatalf("capture redemandée : %+v", o)
	}
	step("B", []proto.TeamMon{starterB})
	run := Build(evs).Runs["r"]
	if run.Links[8].State != Alive {
		t.Fatalf("lien du lieu 8 : %s", run.Links[8].State)
	}
	// B capture deux fois au lieu 12 : la seconde ne compte pas et doit être signalée.
	b1 := proto.TeamMon{EC: 22, Name: "Chenipan", MetLoc: 12, HP: 10, HPMax: 10}
	b2 := proto.TeamMon{EC: 23, Name: "Aspicot", MetLoc: 12, HP: 10, HPMax: 10}
	step("B", []proto.TeamMon{starterB, b1})
	step("B", []proto.TeamMon{starterB, b1, b2})
	if o := step("B", []proto.TeamMon{starterB, b1, b2}); len(o) != 0 {
		t.Fatalf("capture écartée redemandée en boucle : %+v", o)
	}
	run = Build(evs).Runs["r"]
	if w := Warnings(run, "B", []proto.TeamMon{starterB, b1, b2}); len(w) != 1 || w[0].EC != 23 {
		t.Fatalf("avertissement attendu pour Aspicot seulement : %+v", w)
	}
	// K.O. du starter de A : le lien 8 rompt, B doit mettre Feunnec au PC.
	ko := starterA
	ko.HP = 0
	if o := step("A", []proto.TeamMon{ko}); len(o) != 1 || o[0].Kind != KindFaint {
		t.Fatalf("K.O. attendu : %+v", o)
	}
	if o := step("A", []proto.TeamMon{ko}); len(o) != 0 {
		t.Fatalf("K.O. redemandé : %+v", o)
	}
	run = Build(evs).Runs["r"]
	if run.Links[8].State != Broken {
		t.Fatal("le lien 8 devrait être rompu")
	}
	w := Warnings(run, "B", []proto.TeamMon{starterB, b1})
	if len(w) != 1 || w[0].EC != 21 {
		t.Fatalf("B doit être averti pour Feunnec : %+v", w)
	}
	// Feunnec mis à 0 PV par le blocage : ce n'est pas un nouveau K.O.
	blocked := starterB
	blocked.HP = 0
	if o := step("B", []proto.TeamMon{blocked, b1}); len(o) != 0 {
		t.Fatalf("blocage compté comme un K.O. : %+v", o)
	}
	run = Build(evs).Runs["r"]
	if !run.Broken()[8] || len(run.Broken()) != 1 {
		t.Fatalf("lieux rompus : %v", run.Broken())
	}
	// Un joueur hors du run n'émet rien.
	if o := Observe(run, "C", []proto.TeamMon{{EC: 99, MetLoc: 5}}); o != nil {
		t.Fatalf("joueur hors run : %+v", o)
	}
}

// Règles choisies le 30/11 : chromatique hors lien, clause doublons, dons à part, fin de run.
func TestRunOptions(t *testing.T) {
	var g gen
	evs := []proto.Event{
		g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B"}, Dupes: true, GiftsApart: true}),
		g.ev("A", KindCatch, CatchData{Run: "r", Loc: 8, EC: 1, Species: 650, Name: "Starter", Gift: true}),
		g.ev("B", KindCatch, CatchData{Run: "r", Loc: 8, EC: 2, Species: 653, Name: "Starter B", Gift: true}),
		g.ev("A", KindCatch, CatchData{Run: "r", Loc: 8, EC: 3, Species: 16, Name: "Sauvage"}), // même lieu, pas un don
		g.ev("A", KindCatch, CatchData{Run: "r", Loc: 12, EC: 4, Species: 16, Name: "Doublon"}),
		g.ev("A", KindCatch, CatchData{Run: "r", Loc: 12, EC: 5, Species: 19, Name: "Rattata"}),
		g.ev("A", KindCatch, CatchData{Run: "r", Loc: 12, EC: 6, Species: 25, Name: "Chroma", Shiny: true}),
		g.ev("B", KindWipe, MonRef{Run: "r"}),
	}
	run := Build(evs).Runs["r"]
	if l := run.Links[8|GiftFlag]; l == nil || l.State != Alive {
		t.Fatalf("lien des dons : %+v", l)
	}
	if l := run.Links[8]; l == nil || l.Mons["A"] == nil || l.Mons["A"].EC != 3 {
		t.Fatalf("rencontre sauvage du lieu des dons : %+v", l)
	}
	if run.Rejected[4] != "A" || run.Links[12].Mons["A"].EC != 5 {
		t.Fatalf("clause doublons : %v %+v", run.Rejected, run.Links[12].Mons["A"])
	}
	if run.Bonus[6] != "A" || len(Warnings(run, "A", []proto.TeamMon{{EC: 6, Name: "Chroma"}})) != 0 {
		t.Fatal("chromatique : doit rester hors lien et utilisable")
	}
	if !run.Over || run.OverWhy != "B" || Place(8|GiftFlag) != "Gift : lieu 8" {
		t.Fatalf("fin du run : %v %q", run.Over, run.OverWhy)
	}
	g2 := g
	run = Build(append(evs, g2.ev("A", KindContinue, MonRef{Run: "r"}))).Runs["r"]
	if run.Over || run.Wipes != 1 {
		t.Fatal("continuer le run")
	}
	// Sans options (runs d'avant le 30/11) : le don prend la place de la rencontre, pas de clause doublons.
	var h gen
	run = Build([]proto.Event{
		h.ev("A", KindRun, RunData{Run: "s", Players: []string{"A", "B"}}),
		h.ev("A", KindCatch, CatchData{Run: "s", Loc: 8, EC: 1, Species: 16, Gift: true}),
		h.ev("A", KindCatch, CatchData{Run: "s", Loc: 8, EC: 2, Species: 19}),
		h.ev("A", KindCatch, CatchData{Run: "s", Loc: 9, EC: 3, Species: 16}),
	}).Runs["s"]
	if run.Links[8].Mons["A"].EC != 1 || run.Rejected[2] != "A" || run.Links[9] == nil {
		t.Fatal("run sans options")
	}
}

func TestMonName(t *testing.T) {
	SpeciesName = func(sp uint16) string { return "espece" }
	defer func() { SpeciesName = func(sp uint16) string { return "" } }()
	if monName(proto.TeamMon{Name: "Rocky"}) != "Rocky" || monName(proto.TeamMon{Name: ""}) != "espece" || monName(proto.TeamMon{Name: " "}) != "espece" {
		t.Fatal("nom")
	}
}

func TestSeedFor(t *testing.T) {
	same := &Run{Seed: 7}
	each := &Run{Seed: 7, SeedEach: true}
	if same.SeedFor("A") != 7 || same.SeedFor("B") != 7 || (&Run{}).SeedFor("A") != 0 {
		t.Fatal("graine commune")
	}
	if a, b := each.SeedFor("A"), each.SeedFor("B"); a == b || a == 0 || a != each.SeedFor("A") {
		t.Fatal("une graine par joueur")
	}
}

func TestStop(t *testing.T) {
	g := &gen{}
	evs := []proto.Event{g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B"}})}
	if r := Build(evs); r.Last != "r" || r.Runs["r"].Created != evs[0].At {
		t.Fatalf("run : %+v", r)
	}
	evs = append(evs, g.ev("C", KindStop, MonRef{Run: "r"}))
	if Build(evs).Last != "r" {
		t.Fatal("arrêté par un joueur hors du run")
	}
	evs = append(evs, g.ev("B", KindStop, MonRef{Run: "r"}))
	if Build(evs).Last != "" {
		t.Fatal("run pas arrêté")
	}
	evs = append(evs, g.ev("A", KindRun, RunData{Run: "s", Players: []string{"A", "B"}}))
	if Build(evs).Last != "s" {
		t.Fatal("nouveau run après un arrêt")
	}
}

// Échange entre les joueurs (évolution par échange comprise : même EC, autre espèce) : le Pokémon reçu
// n'est pas une capture, son K.O. chez l'autre joueur rompt son lien, et il est bloqué chez celui qui l'a.
func TestTradedMon(t *testing.T) {
	var g gen
	evs := []proto.Event{g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B"}})}
	step := func(who string, team []proto.TeamMon) []Out {
		outs := Observe(Build(evs).Runs["r"], who, team)
		for _, o := range outs {
			evs = append(evs, g.ev(who, o.Kind, o.Data))
		}
		return outs
	}
	machoc := proto.TeamMon{EC: 31, Species: 66, Name: "Machoc", MetLoc: 9, HP: 30, HPMax: 30}
	b := proto.TeamMon{EC: 41, Species: 16, Name: "Roucool", MetLoc: 9, HP: 30, HPMax: 30}
	step("A", []proto.TeamMon{machoc})
	step("B", []proto.TeamMon{b})
	// A échange Machoc à B, qui le reçoit évolué en Mackogneur (échangé : HT).
	got := proto.TeamMon{EC: 31, Species: 68, Name: "Mackogneur", MetLoc: 9, HP: 50, HPMax: 50, HT: true}
	if o := step("B", []proto.TeamMon{b, got}); len(o) != 0 {
		t.Fatalf("Pokémon reçu compté comme capture : %+v", o)
	}
	ko := got
	ko.HP = 0
	if o := step("B", []proto.TeamMon{b, ko}); len(o) != 1 || o[0].Kind != KindFaint {
		t.Fatalf("K.O. du Pokémon reçu attendu : %+v", o)
	}
	run := Build(evs).Runs["r"]
	if run.Links[9].State != Broken {
		t.Fatal("lien 9 non rompu")
	}
	if w := Warnings(run, "B", []proto.TeamMon{b, ko}); len(w) != 2 {
		t.Fatalf("B doit bloquer Roucool et Mackogneur : %+v", w)
	}
	// Un joueur hors du run ne peut pas rompre un lien.
	evs2 := append(append([]proto.Event{}, evs[:3]...), g.ev("C", KindFaint, MonRef{Run: "r", EC: 31}))
	if Build(evs2).Runs["r"].Links[9].State == Broken {
		t.Fatal("K.O. émis par un joueur hors du run accepté")
	}
}

// Règle des paires : séparation signalée seulement si le run la demande et que l'équipe de l'ami est
// connue ; un Pokémon tenu à 0 PV par la règle stricte n'est pas un K.O., ses PV sont gardés pour le
// retour du partenaire, et il redevient normal dès qu'il a de nouveau des PV.
func TestPairs(t *testing.T) {
	var g gen
	evs := []proto.Event{
		g.ev("A", KindRun, RunData{Run: "r1", Players: []string{"A", "B"}, Pairs: "strict"}),
		g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 10, EC: 1, Name: "Grenousse"}),
		g.ev("B", KindCatch, CatchData{Run: "r1", Loc: 10, EC: 2, Name: "Marisson"}),
		g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 20, EC: 3, Name: "Passerouge"}), // en attente
	}
	run := Build(evs).Runs["r1"]
	mine := []proto.TeamMon{{EC: 1, Name: "Grenousse", HP: 20, HPMax: 20}, {EC: 3, Name: "Passerouge", HP: 9, HPMax: 9}}
	if s := Separated(run, "A", mine, nil); s != nil {
		t.Fatalf("équipe de l'ami inconnue : %v", s)
	}
	if s := Separated(run, "A", mine, map[string][]proto.TeamMon{"B": nil}); s != nil {
		t.Fatalf("équipe de l'ami inconnue : %v", s)
	}
	s := Separated(run, "A", mine, map[string][]proto.TeamMon{"B": {{EC: 9}}})
	if len(s) != 1 || s[0].EC != 1 || s[0].Reason != "Marisson n'est pas dans l'équipe de l'ami" {
		t.Fatalf("séparés : %+v", s)
	}
	if s := Separated(run, "A", mine, map[string][]proto.TeamMon{"B": {{EC: 2}}}); len(s) != 0 {
		t.Fatalf("partenaire présent : %+v", s)
	}
	// Le partenaire est cherché dans l'équipe de SON dresseur, pas dans celle d'un autre joueur.
	if s := Separated(run, "A", mine, map[string][]proto.TeamMon{"B": {{EC: 9}}, "C": {{EC: 2}}}); len(s) != 1 {
		t.Fatalf("partenaire chez un autre joueur : %+v", s)
	}
	if s := Separated(run, "A", mine, map[string][]proto.TeamMon{"B": {{EC: 2}}, "C": {}}); len(s) != 0 {
		t.Fatalf("partenaire présent : %+v", s)
	}
	// Tenu à 0 PV : pas un K.O. ; ses PV d'avant sont gardés.
	evs = append(evs, g.ev("A", KindApart, MonRef{Run: "r1", EC: 1, HP: 17}))
	run = Build(evs).Runs["r1"]
	if !run.Apart[1] || run.ApartHP[1] != 17 {
		t.Fatalf("à l'écart : %v %v", run.Apart, run.ApartHP)
	}
	held := []proto.TeamMon{{EC: 1, Name: "Grenousse", HP: 0, HPMax: 20}}
	for _, o := range Observe(run, "A", held) {
		if o.Kind == KindFaint || o.Kind == KindTogether {
			t.Fatalf("tenu à 0 PV noté %s", o.Kind)
		}
	}
	// PV rendus : de nouveau ensemble.
	held[0].HP = 17
	var back bool
	for _, o := range Observe(run, "A", held) {
		back = back || o.Kind == KindTogether
	}
	if !back {
		t.Fatal("PV rendus mais toujours à l'écart")
	}
	evs = append(evs, g.ev("A", KindTogether, MonRef{Run: "r1", EC: 1}))
	if run = Build(evs).Runs["r1"]; run.Apart[1] || run.ApartHP[1] != 0 {
		t.Fatal("toujours à l'écart")
	}
}

// Version du tirage figée dans le run (01/12) ; absente pour les runs d'avant.
func TestRunAlgo(t *testing.T) {
	g := &gen{}
	reg := Build([]proto.Event{
		g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B"}, Seed: 5, RandOpts: "stade", Algo: 6}),
		g.ev("A", KindRun, RunData{Run: "v", Players: []string{"A", "B"}, Seed: 7}),
	})
	if reg.Runs["r"].Algo != 6 || reg.Runs["v"].Algo != 0 {
		t.Fatalf("versions : %d %d", reg.Runs["r"].Algo, reg.Runs["v"].Algo)
	}
}

// À trois : un lien ne se forme qu'avec la capture de chacun au même lieu ; un K.O. le rompt pour les
// trois, et chacun doit écarter son Pokémon du lien.
func TestThreePlayersRun(t *testing.T) {
	var g gen
	evs := []proto.Event{
		g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B", "C"}}),
		g.ev("A", KindCatch, CatchData{Run: "r", Loc: 10, EC: 1, Name: "Grenousse"}),
		g.ev("B", KindCatch, CatchData{Run: "r", Loc: 10, EC: 2, Name: "Marisson"}),
	}
	if l := Build(evs).Runs["r"].Links[10]; l == nil || l.State != Waiting {
		t.Fatalf("deux captures sur trois : le lien attend encore (%+v)", l)
	}
	evs = append(evs, g.ev("C", KindCatch, CatchData{Run: "r", Loc: 10, EC: 3, Name: "Feunnec"}))
	if l := Build(evs).Runs["r"].Links[10]; l.State != Alive {
		t.Fatalf("trois captures : lien formé attendu (%v)", l.State)
	}
	evs = append(evs, g.ev("B", KindFaint, MonRef{Run: "r", EC: 2}))
	run := Build(evs).Runs["r"]
	if run.Links[10].State != Broken {
		t.Fatal("K.O. de B : lien rompu pour tous")
	}
	if w := Warnings(run, "A", []proto.TeamMon{{EC: 1, Name: "Grenousse", HP: 20}}); len(w) != 1 {
		t.Fatalf("A doit écarter Grenousse : %+v", w)
	}
	if w := Warnings(run, "C", []proto.TeamMon{{EC: 3, Name: "Feunnec", HP: 20}}); len(w) != 1 {
		t.Fatalf("C doit écarter Feunnec : %+v", w)
	}
}

// Run créé en cours de partie (choix A) : l'équipe déjà en main est liée quand c'est possible, mais un
// second Pokémon du même lieu, un doublon ou un K.O. d'avant le run restent hors lien et utilisables ;
// ensuite les règles habituelles reprennent.
func TestTeamBeforeRun(t *testing.T) {
	var g gen
	evs := []proto.Event{g.ev("A", KindRun, RunData{Run: "r", Players: []string{"A", "B"}, Dupes: true})}
	apply := func(who string, team []proto.TeamMon) {
		run := Build(evs).Runs["r"]
		for _, o := range Observe(run, who, team) {
			evs = append(evs, g.ev(who, o.Kind, o.Data))
		}
	}
	apply("A", []proto.TeamMon{
		{EC: 1, Species: 653, Name: "Feunnec", MetLoc: 8, HP: 20, HPMax: 20},
		{EC: 2, Species: 661, Name: "Passerouge", MetLoc: 8, HP: 15, HPMax: 15}, // même lieu
		{EC: 3, Species: 653, Name: "Feunnec2", MetLoc: 12, HP: 10, HPMax: 10},  // doublon
	})
	apply("B", []proto.TeamMon{
		{EC: 11, Species: 650, Name: "Marisson", MetLoc: 8, HP: 0, HPMax: 20}, // K.O. avant le run
		{EC: 12, Species: 656, Name: "Grenousse", MetLoc: 12, HP: 20, HPMax: 20},
	})
	apply("B", []proto.TeamMon{{EC: 11, Species: 650, Name: "Marisson", MetLoc: 8, HP: 0, HPMax: 20}}) // revu à 0 PV
	run := Build(evs).Runs["r"]
	for _, ec := range []uint32{2, 3} {
		if run.Bonus[ec] != "A" || run.Why[ec] != WhyBefore || run.Rejected[ec] != "" {
			t.Fatalf("%d : bonus %q, raison %q, écarté %q", ec, run.Bonus[ec], run.Why[ec], run.Rejected[ec])
		}
	}
	if run.Bonus[11] != "B" {
		t.Fatal("K.O. d'avant le run lié")
	}
	if l := run.Links[8]; l == nil || l.State == Broken || l.Mons["A"] == nil || l.Mons["B"] != nil {
		t.Fatalf("lien de départ : %+v", l)
	}
	if w := Warnings(run, "A", []proto.TeamMon{{EC: 1}, {EC: 2}, {EC: 3}}); len(w) != 0 {
		t.Fatalf("Pokémon d'avant le run bloqués : %+v", w)
	}
	// Après : un second Pokémon du lieu 8 chez A ne compte pas (règle habituelle).
	apply("A", []proto.TeamMon{{EC: 1}, {EC: 4, Species: 1, Name: "Bulbizarre", MetLoc: 8, HP: 10, HPMax: 10}})
	if run = Build(evs).Runs["r"]; run.Rejected[4] != "A" {
		t.Fatal("capture après le début : règle du lieu non appliquée")
	}
}

// Run repris d'un fichier par un joueur dont le journal ne l'a plus : l'import transporte le run, qui
// redevient le run en cours ; ses nouveaux événements comptent même si le journal refait reprend les
// mêmes numéros.
func TestImportIntoFreshJournal(t *testing.T) {
	old := scenario()
	stop := gen{n: map[string]uint64{"A": 100}, at: 1e9}
	old = append(old, stop.ev("A", KindStop, MonRef{Run: "r1"}))
	if r := Build(old); r.Last != "" {
		t.Fatal("run arrêté encore en cours")
	}
	evs := RunEvents(old, "r1")
	var g gen
	g.at = 2e9
	fresh := []proto.Event{g.ev("A", KindImport, ImportData{Run: "r1", Events: evs})}
	r := Build(fresh)
	run := r.Runs["r1"]
	if r.Last != "r1" || run == nil || run.Resumed == 0 {
		t.Fatalf("run non repris : last %q", r.Last)
	}
	if got, want := run.Summary(func(s string) string { return s }), Build(scenario()).Runs["r1"].Summary(func(s string) string { return s }); got != want {
		t.Fatalf("run repris différent :\n%s\n---\n%s", got, want)
	}
	// Nouvelle capture de A (numéro 2, déjà pris par un ancien événement du run) : comptée.
	fresh = append(fresh, g.ev("A", KindCatch, CatchData{Run: "r1", Loc: 60, EC: 99, Name: "Nouveau"}))
	if l := Build(fresh).Runs["r1"].Links[60]; l == nil || l.Mons["A"] == nil {
		t.Fatal("capture après la reprise perdue")
	}
	// Réexport depuis ce journal : le même run.
	if again := RunEvents(fresh, "r1"); len(again) != len(evs)+1 {
		t.Fatalf("réexport : %d événements, attendu %d", len(again), len(evs)+1)
	}
}
