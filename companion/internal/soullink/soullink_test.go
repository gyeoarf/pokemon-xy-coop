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
