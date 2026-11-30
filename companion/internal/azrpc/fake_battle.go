package azrpc

// Combats simulés (tests) : même chaîne de pointeurs que le vrai jeu.
const (
	fakeProc      = 0x09100000
	fakeProcA     = 0x09100100
	fakeProcB     = 0x09100200
	fakeBattleMon = 0x09101000 // Pokémon de combat, 0x40 octets chacun
)

// SetBattle met le jeu simulé en combat avec ces équipes (nil : fin du combat, joueur libre).
func (f *Fake) SetBattle(mine, foes []BattleMon) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if mine == nil {
		f.w32(procPtr, 0)
		return
	}
	f.w32(procPtr, fakeProc)
	f.w32(fakeProc, vtBattle)
	f.w32(fakeProc+4, fakeProcA)
	f.w32(fakeProcA+0x18, fakeProcB)
	box := uint32(fakeProcB + bContainerOff)
	k := uint32(0)
	put := func(list []BattleMon, ptrs, count uint32) {
		for i, m := range list {
			a := fakeBattleMon + 0x40*k
			k++
			f.w32(box+ptrs+4*uint32(i), a)
			f.w16(a+0x0C, m.Species)
			f.w16(a+0x0E, m.HPMax)
			f.w16(a+0x10, m.HP)
			f.write(a+0x18, []byte{m.Level})
		}
		f.w32(box+count, uint32(len(list)))
	}
	put(mine, 0x04, 0x1C)
	put(foes, 0x20, 0x38)
}

// SetBattleFlags écrit les drapeaux du combat simulé (0x126 sauvage, 0x12E dresseur).
func (f *Fake) SetBattleFlags(v uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.w32(fakeProcB+bFlagsOff, v)
}

// SetCatchScreen simule la fin d'une capture (animation puis Pokédex).
func (f *Fake) SetCatchScreen() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.w32(procPtr, fakeProc)
	f.w32(fakeProc, vtCatchAnim)
}
