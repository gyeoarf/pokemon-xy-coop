package azrpc

import (
	"encoding/binary"
	"errors"
	"testing"
)

// Carte pleine (Route 22, 03/12) : coop ne prend jamais les KeepFree dernières places de personnages,
// ni pour l'ami ni pour le Pokémon qui suit (et ne charge alors aucun modèle).
func TestNoCreationOnFullMap(t *testing.T) {
	for _, tc := range []struct {
		game int
		ok   bool
	}{{slotCount - 2 - KeepFree, false}, {slotCount - 3 - KeepFree, true}} {
		f := &Fake{Zone: 285, PlayerModel: 1, NPCModel: 2, GameSlots: tc.game}
		c := pluginGateFake(t, f, false)
		if _, err := c.SelectGame(); err != nil {
			t.Fatal(err)
		}
		if err := c.InstallGate(); err != nil {
			t.Fatal(err)
		}
		free, err := c.FreeSlots()
		if err != nil || free != slotCount-2-tc.game {
			t.Fatalf("places libres : %d %v", free, err)
		}
		player := fakePlayer(t, c)
		entry := make([]byte, 0x18)
		binary.LittleEndian.PutUint16(entry, 0x1A3A)
		before, _ := c.LoadedModels()
		_, ferr := c.SpawnFollower(player, 285, 0x1A3A, entry)
		after, _ := c.LoadedModels()
		_, gerr := c.SpawnGhost(player, 285, 1)
		f.mu.Lock()
		created := f.created
		f.mu.Unlock()
		if tc.ok {
			if gerr != nil || created == 0 {
				t.Fatalf("%d places libres : création refusée : %v", free, gerr)
			}
			continue
		}
		if !errors.Is(gerr, ErrNoRoom) || created != 0 {
			t.Fatalf("%d places libres : fantôme créé quand même (%v)", free, gerr)
		}
		if !errors.Is(ferr, ErrNoRoom) || len(after) != len(before) {
			t.Fatalf("%d places libres : suiveur tenté (%v, modèles %d -> %d)", free, ferr, len(before), len(after))
		}
	}
}
