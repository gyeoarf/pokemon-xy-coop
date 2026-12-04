package azrpc

// Faux Azahar pour les tests : serveur RPC (UDP, protocole v2) au-dessus d'une mémoire simulée
// qui reprend la disposition de Pokémon X/Y 1.0 (voir tools/rpc-spikes/addresses.json).
// Un joueur marche en rond ; un PNJ au modèle du héros sert de fantôme. Aucun fichier du jeu.

import (
	"bytes"
	"encoding/binary"
	"math"
	"net"
	"sync"
	"time"
)

const (
	fakePID        = 0x27
	fakePlayerAct  = 0x09000000
	fakeGhostAct   = 0x09001000
	fakeGhostIndex = 1
)

type Fake struct {
	Refused int     // appels refusés par la porte (drapeau 3, jeu pas libre à l'instant de l'appel)
	Speed   float64 // vitesse d'émulation annoncée par GetPerfStats (0 = 1)
	TitleID uint64
	Zone    uint16
	Center  [3]float32 // centre du cercle parcouru par le joueur
	Radius  float32
	Period  time.Duration
	// GameSlots : places de personnages prises par le jeu en plus du joueur et du PNJ (en fin de
	// réserve, sans personnage affiché), pour simuler une carte pleine comme la Route 22.
	GameSlots int
	// NoGate : simule une version du jeu sans la porte d'appel (le pilote emprunte alors un PNJ).
	NoGate bool
	// PluginGate : le plugin tient la porte (COOP_PORTE_PLUGIN=1) : il s'annonce dans la boîte, prête
	// sa place (fakePlugScratch) et exécute les appels quand la porte du compagnon n'est pas posée.
	PluginGate  bool
	loadRecent  bool // carte chargée il y a moins de 2 s (refus du plugin, raison 3)
	PluginCalls int  // appels exécutés par la porte du plugin
	PluginRel   int  // pointeurs remplacés dans les données des appels du plugin
	// NoBalls : sac sans Poké Ball (début de partie, avant le tuto de capture).
	NoBalls bool
	// ZoneFull : les données de la zone occupent aussi la place lointaine (scratchFar) : spawn doit
	// alors emprunter scratchOld, et rendre l'une comme l'autre intacte.
	ZoneFull bool
	// NPCModel : modèle du PNJ empruntable (0 = 2, celui que le mode emprunt cherche). Les seuls
	// modèles chargés sur la carte sont celui du joueur (1) et celui-ci : créer un personnage avec
	// un autre modèle fige le jeu, comme dans le vrai X/Y (vu à Quenelles).
	NPCModel uint16
	// PlayerModel : modèle du héros du joueur simulé (0 = 1).
	PlayerModel uint16
	// Team : équipe écrite (chiffrée, comme dans le jeu) dans la mémoire simulée au démarrage.
	Team  []FakeMon
	still bool // joueur immobile (combat, menu) : SetStill
	// Multi : plusieurs personnages créés à la fois (3 ou 4 joueurs : un fantôme par ami) ; sans lui,
	// une seule création à la fois, comme avant.
	Multi bool
	extra []uint32 // emplacements créés en plus du premier (Multi)

	mu sync.Mutex
	// Selected : processus choisi (SetGetProcess) ; 0 = aucun, comme Azahar après une relance du jeu.
	// Unselected compte les lectures faites sans processus choisi.
	Selected, Unselected uint32
	pages                map[uint32][]byte
	conn                 *net.UDPConn
	done                 chan struct{}
	start                time.Time
	// Écritures reçues sur le fantôme
	ghostWrites  int
	created      uint32 // adresse de l'emplacement créé par la porte d'appel (0 = aucun)
	frozen       bool   // jeu figé (modèle non chargé demandé)
	createdModel uint16
	anims        map[uint16]int
	// Tenues demandées (en-têtes reçus par la demande de tenue) et libérées.
	outfitAsked, outfitFreed [][]byte
	destroyed                int
}

const fakeResMgr = 0x08E00000

const fakeCreatedAct = 0x09002000

func (f *Fake) page(a uint32) []byte {
	p := f.pages[a&^0xFFF]
	if p == nil {
		p = make([]byte, 0x1000)
		f.pages[a&^0xFFF] = p
	}
	return p
}

func (f *Fake) read(a, n uint32) []byte {
	out := make([]byte, n)
	for i := uint32(0); i < n; i++ {
		out[i] = f.page(a + i)[(a+i)&0xFFF]
	}
	return out
}

func (f *Fake) write(a uint32, d []byte) {
	for i := range d {
		x := a + uint32(i)
		f.page(x)[x&0xFFF] = d[i]
	}
}

func (f *Fake) w16(a uint32, v uint16) {
	b := make([]byte, 2)
	binary.LittleEndian.PutUint16(b, v)
	f.write(a, b)
}
func (f *Fake) w32(a uint32, v uint32) {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	f.write(a, b)
}
func (f *Fake) wf(a uint32, v float32) { f.w32(a, math.Float32bits(v)) }

// StartFake ouvre le faux serveur sur addr (« 127.0.0.1:0 » pour un port libre) et renvoie son adresse.
func StartFake(addr string, f *Fake) (string, error) {
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return "", err
	}
	c, err := net.ListenUDP("udp", ua)
	if err != nil {
		return "", err
	}
	if f.TitleID == 0 {
		f.TitleID = 0x0004000000055D00
	}
	if f.Radius == 0 {
		f.Radius = 54
	}
	if f.Period == 0 {
		f.Period = 8 * time.Second
	}
	f.conn = c
	f.done = make(chan struct{})
	f.pages = map[uint32][]byte{}
	f.start = time.Now()
	f.mu.Lock()
	f.write(scratchOld, zoneScript)
	if f.ZoneFull {
		f.write(scratchFar, zoneScript) // données de zone jusqu'au bout du tampon : place lointaine prise
	} // script de la zone simulé, relu au retour d'un menu (voir SetBusy)
	f.w16(saveSit, f.Zone)
	if f.NPCModel == 0 {
		f.NPCModel = 2
	}
	if f.PlayerModel == 0 {
		f.PlayerModel = 1
	}
	for i, m := range f.Team {
		f.writeMon(i, m)
	}
	slots := []struct {
		ev, model, move uint16
		act             uint32
	}{{0xFF, f.PlayerModel, 1, fakePlayerAct}, {5, f.NPCModel, 0x2F, fakeGhostAct}}
	for k, s := range slots {
		a := uint32(pool + k*slotSize)
		f.w32(a, moveVT)
		f.write(a+4, []byte{1})
		f.w16(a+0x0C, s.ev)
		f.w16(a+0x10, s.model)
		f.w16(a+0x12, s.move)
		f.w32(a+0x97C, s.act)
		f.w32(s.act, actorVT)
	}
	for k := 0; k < f.GameSlots; k++ {
		a := uint32(pool + (slotCount-1-k)*slotSize)
		f.w32(a, moveVT)
		f.write(a+4, []byte{1})
	}
	f.w32(fakeGhostAct+0x4C, 2) // fantôme à l'arrêt
	f.w32(modelResMgr, fakeResMgr)
	f.anims = map[uint16]int{}
	if !f.NoGate {
		f.w32(gateSite, gateOrigBL) // code d'origine de X/Y 1.0 à l'endroit de la porte
	}
	if !f.NoBalls { // sac : 10 Poké Balls dans la 3e case (pas forcément la première)
		f.w16(bagItems+8, 4)
		f.w16(bagItems+10, 10)
	}
	f.mu.Unlock()
	go f.walk()
	go f.serve()
	return c.LocalAddr().String(), nil
}

func (f *Fake) Close() { close(f.done); f.conn.Close() }

// PlayerAt donne la position du joueur simulé à l'instant t.
func (f *Fake) PlayerAt(t time.Time) [3]float32 {
	a := 2 * math.Pi * float64(t.Sub(f.start)) / float64(f.Period)
	return [3]float32{f.Center[0] + f.Radius*float32(math.Cos(a)), f.Center[1], f.Center[2] + f.Radius*float32(math.Sin(a))}
}

// FakeMon : un Pokémon de l'équipe simulée.
type FakeMon struct {
	EC           uint32
	Species, Met uint16
	Level        uint8
	HP, HPMax    uint16
	Name         string
}

func (f *Fake) writeMon(i int, m FakeMon) {
	ek := EncryptPK6(FakePK6(m.EC, m.Species, m.Met, m.EC*7, m.Name, []uint16{33}))
	base := uint32(partyBase + partyStride*i)
	f.write(base, ek)
	st := make([]byte, 28)
	st[4] = m.Level
	binary.LittleEndian.PutUint16(st[8:], m.HP)
	binary.LittleEndian.PutUint16(st[10:], m.HPMax)
	f.write(base+0x158, CryptStats(st, m.EC))
}

// SetMon remplace le Pokémon i de l'équipe simulée (ex. PV à 0 pour un K.O.).
func (f *Fake) SetMon(i int, m FakeMon) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writeMon(i, m)
}

// SetBusy : le jeu retire la main au joueur (chargement de carte, menu, scène). Une création de
// personnage demandée à ce moment fige le jeu simulé.
func (f *Fake) SetBusy(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b := byte(0)
	if v {
		b = 1
	}
	if !v && f.read(busyFlag, 1)[0] != 0 && (!bytes.Equal(f.read(scratchOld, uint32(len(zoneScript))), zoneScript) || f.ZoneFull && !bytes.Equal(f.read(scratchFar, uint32(len(zoneScript))), zoneScript) || !f.ZoneFull && !bytes.Equal(f.read(scratchFar, scratchSize), make([]byte, scratchSize))) {
		f.frozen = true // retour de menu : le jeu relit le script de la zone, abîmé (gel vu sur le Mac le 01/12)
	}
	f.write(busyFlag, []byte{b})
}

// fakePlugScratch : mémoire du plugin simulé où il recopie les données d'un appel (étape 3b).
const fakePlugScratch = 0x07123400

// RunPluginCall fait ce que fait le plugin pour une ligne PCALL : données recopiées dans sa mémoire,
// adresses de la place virtuelle remplacées, appel par la boîte au tour suivant. Renvoie le résultat,
// ou ErrNotCalm / ErrNotRun comme le compagnon les reçoit.
func (f *Fake) RunPluginCall(flag byte, fn uint32, args [4]uint32, buf []byte, rel []uint32) (uint32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.PluginGate || binary.LittleEndian.Uint32(f.read(gateSite, 4)) != gateOrigBL {
		return 0, ErrNotRun
	}
	reloc := func(v uint32) uint32 {
		if inVirt(v) {
			return fakePlugScratch + v - virtBase
		}
		return v
	}
	data := make([]byte, virtSize)
	copy(data, buf)
	for _, r := range rel {
		binary.LittleEndian.PutUint32(data[r:], reloc(binary.LittleEndian.Uint32(data[r:])))
	}
	f.write(fakePlugScratch, data)
	f.PluginRel += len(rel)
	f.w32(gateMbox+4, fn)
	for i, a := range args {
		f.w32(gateMbox+8+uint32(4*i), reloc(a))
	}
	f.w32(gateMbox, uint32(flag))
	f.frame()
	switch binary.LittleEndian.Uint32(f.read(gateMbox, 4)) {
	case 0:
		return binary.LittleEndian.Uint32(f.read(gateMbox+24, 4)), nil
	case 4:
		f.w32(gateMbox, 0)
		return 0, ErrNotCalm
	}
	f.w32(gateMbox, 0)
	return 0, ErrNotRun
}

// SetLoadRecent : carte chargée il y a moins de 2 s (la porte du plugin refuse les créations).
func (f *Fake) SetLoadRecent(v bool) {
	f.mu.Lock()
	f.loadRecent = v
	f.mu.Unlock()
}

// zoneScript : octets simulés des données de zone que spawn emprunte (tout sauf des zéros).
var zoneScript = bytes.Repeat([]byte{0x5A, 0xA5, 0x13, 0x37}, 0x90/4)

// SetStill : le joueur simulé s'arrête (combat, menu) ou repart.
func (f *Fake) SetStill(v bool) {
	f.mu.Lock()
	f.still = v
	f.mu.Unlock()
}

// MonHP relit les PV du Pokémon i ; ok est faux si l'emplacement est abîmé (somme de contrôle).
func (f *Fake) MonHP(i int) (hp uint16, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	base := uint32(partyBase + partyStride*i)
	ek := f.read(base, 232)
	if _, ok := DecryptPK6(ek); !ok {
		return 0, false
	}
	st := CryptStats(f.read(base+0x158, 28), binary.LittleEndian.Uint32(ek))
	return binary.LittleEndian.Uint16(st[8:]), true
}

// CreatedModel : modèle demandé à la création du fantôme (0 = pas créé).
func (f *Fake) CreatedModel() uint16 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.createdModel
}

// Frozen indique si le jeu simulé s'est figé (création avec un modèle non chargé).
func (f *Fake) Frozen() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.frozen
}

// Created indique si le fantôme a été créé par la porte d'appel, et les animations demandées.
func (f *Fake) Created() (bool, map[uint16]int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := map[uint16]int{}
	for k, v := range f.anims {
		m[k] = v
	}
	return f.created != 0, m
}

// frame simule la boucle principale du jeu : si la porte est posée, exécute l'appel demandé.
func (f *Fake) frame() {
	le := binary.LittleEndian
	if f.frozen {
		return
	}
	site := le.Uint32(f.read(gateSite, 4))
	if f.PluginGate {
		f.w32(gateMbox+plugOffset, plugMagic)
	}
	byPlugin := f.PluginGate && site == gateOrigBL
	if site != gateNewBL && !byPlugin {
		return
	}
	f.w32(gateMbox+0x1C, le.Uint32(f.read(gateMbox+0x1C, 4))+1) // compteur des tours de boucle
	switch le.Uint32(f.read(gateMbox, 4)) {
	case 1:
	case 3: // appel seulement si le jeu est libre à cet instant (code de la porte)
		if le.Uint32(f.read(procPtr, 4)) != 0 || f.read(busyFlag, 1)[0] != 0 {
			f.Refused++
			f.w32(gateMbox, 4)
			return
		}
		if byPlugin && f.loadRecent {
			f.Refused++
			f.w32(gateMbox+0x2C, 3)
			f.w32(gateMbox, 4)
			return
		}
	default:
		return
	}
	if byPlugin {
		f.PluginCalls++
	}
	mb := f.read(gateMbox, 24)
	fn, r0, r1, r3 := le.Uint32(mb[4:]), le.Uint32(mb[8:]), le.Uint32(mb[12:]), le.Uint32(mb[20:])
	var ret uint32
	switch fn {
	case fnOutfitRequest, fnOutfitRelease:
		if r0 != fakeResMgr {
			f.frozen = true
			return
		}
		h := append([]byte{}, f.read(r1, lookHead)...)
		if fn == fnOutfitRequest && le.Uint16(f.read(le.Uint32(f.read(r1+lookHead, 4))+lookItemsV9, 2)) == 0 {
			f.frozen = true // liste tronquée à 0x30 : plantage vu sur le Mac le 30/11
			return
		}
		for i := uint32(0); i < outfitEntries; i++ {
			a := fakeResMgr + outfitTable + i*outfitEntrySize
			e := f.read(a, outfitEntrySize)
			mine := bytes.Equal(e[4:4+lookHead], h)
			if fn == fnOutfitRelease && mine {
				f.write(a, make([]byte, outfitEntrySize))
				f.outfitFreed = append(f.outfitFreed, h)
				break
			}
			if fn == fnOutfitRequest && e[1] == 0 {
				f.write(a, []byte{1, outfitLoaded})
				f.write(a+4, h)
				f.outfitAsked = append(f.outfitAsked, h)
				break
			}
		}
	case fnAddNPC:
		if f.read(busyFlag, 1)[0] != 0 {
			f.frozen = true // création pendant un chargement de carte : gel vu à Illumis le 01/12
			return
		}
		if r0 == npcMgr && f.created != 0 && f.Multi {
			e := f.read(r1, 0x30)
			m := le.Uint16(e[2:])
			if m != f.PlayerModel && m != f.NPCModel && !f.outfitReady(m, r3) {
				f.frozen = true
				return
			}
			k := 0
			for k < len(f.extra) && f.extra[k] != 0 {
				k++
			}
			if k == len(f.extra) {
				f.extra = append(f.extra, 0)
			}
			if k >= slotCount-3 {
				break // plus d'emplacement libre
			}
			a := uint32(pool + (3+k)*slotSize)
			act := uint32(fakeCreatedAct + 0x100*(k+1))
			f.w32(a, moveVT)
			f.write(a+4, []byte{1})
			f.w16(a+0x0C, le.Uint16(e[0:]))
			f.w16(a+0x10, m)
			f.w32(a+0x97C, act)
			f.w32(act, actorVT)
			f.extra[k], ret = a, a
		} else if r0 == npcMgr && f.created == 0 {
			e := f.read(r1, 0x30)
			m := le.Uint16(e[2:])
			if m != f.PlayerModel && m != f.NPCModel && !f.outfitReady(m, r3) {
				f.frozen = true // le vrai jeu ne revient jamais de la création
				return
			}
			f.createdModel = m
			a := uint32(pool + 2*slotSize)
			f.w32(a, moveVT)
			f.write(a+4, []byte{1})
			f.w16(a+0x0C, le.Uint16(e[0:]))
			f.w16(a+0x10, le.Uint16(e[2:]))
			f.w32(a+0x97C, fakeCreatedAct)
			f.w32(fakeCreatedAct, actorVT)
			f.created, ret = a, a
		}
	case fnDestroyNPC:
		f.w32(r0+0x97C, 0)
		f.write(r0+4, []byte{0})
		if r0 == f.created {
			f.created = 0
		}
		for k, a := range f.extra {
			if a == r0 {
				f.extra[k] = 0
			}
		}
		f.destroyed++
	case fnSetAnim:
		if r0 == fakeCreatedAct {
			f.write(fakeCreatedAct+0x4E, []byte{byte(r1)})
			f.anims[uint16(r1)]++
		}
	}
	f.w32(gateMbox+24, ret)
	f.w32(gateMbox, 0)
}

// outfitReady : modèle ajouté à la table de la carte et tenue chargée avec exactement l'en-tête passé.
func (f *Fake) outfitReady(m uint16, look uint32) bool {
	le := binary.LittleEndian
	if look == 0 {
		return false
	}
	n := le.Uint32(f.read(modelCount, 4))
	inTable := false
	for i := uint32(0); i < n && i < 32; i++ {
		if le.Uint16(f.read(modelTable+0x18*i, 2)) == m {
			inTable = true
		}
	}
	h := f.read(look, lookHead)
	for i := uint32(0); i < outfitEntries && inTable; i++ {
		e := f.read(fakeResMgr+outfitTable+i*outfitEntrySize, outfitEntrySize)
		if e[1] == outfitLoaded && bytes.Equal(e[4:4+lookHead], h) {
			return true
		}
	}
	return false
}

// Outfits renvoie les en-têtes des tenues demandées puis libérées.
func (f *Fake) Outfits() (asked, freed [][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.outfitAsked, f.outfitFreed
}

// Ghost renvoie la position actuelle du PNJ fantôme et le nombre d'écritures reçues.
func (f *Fake) Ghost() ([3]float32, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := uint32(pool+fakeGhostIndex*slotSize) + 0xEC
	if f.created != 0 {
		a = f.created + 0xEC
	}
	d := f.read(a, 12)
	var p [3]float32
	for i := range p {
		p[i] = f32(d[4*i:])
	}
	return p, f.ghostWrites
}

func (f *Fake) walk() {
	tk := time.NewTicker(16 * time.Millisecond) // ~60 images/s
	defer tk.Stop()
	for {
		var now time.Time
		select {
		case <-f.done:
			return
		case now = <-tk.C:
		}
		p := f.PlayerAt(now)
		f.mu.Lock()
		if f.frozen {
			f.mu.Unlock()
			continue
		}
		if f.still { // en combat : le héros ne bouge plus dans le décor
			f.write(fakePlayerAct+0x4C, []byte{0, 0, 2})
			f.frame()
			f.mu.Unlock()
			continue
		}
		a := uint32(pool)
		for i := 0; i < 3; i++ {
			f.wf(a+0xEC+uint32(4*i), p[i])
		}
		f.write(fakePlayerAct+0x4C, []byte{0, 0, 4}) // marche
		f.frame()
		f.wf(fakePlayerAct+0x164, float32(math.Mod(2*math.Pi*float64(now.Sub(f.start))/float64(f.Period)+math.Pi/2, 2*math.Pi)))
		f.mu.Unlock()
	}
}

func (f *Fake) serve() {
	buf := make([]byte, 64*1024)
	le := binary.LittleEndian
	for {
		n, from, err := f.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if n < 16 || le.Uint32(buf) != version {
			continue
		}
		typ := le.Uint32(buf[8:])
		data := buf[16:n]
		var out []byte
		f.mu.Lock()
		switch typ {
		case tRead:
			if f.Selected == 0 {
				f.Unselected++
			}
			if len(data) >= 8 {
				out = f.read(le.Uint32(data), le.Uint32(data[4:]))
			}
		case tWrite:
			if len(data) >= 8 {
				a, sz := le.Uint32(data), le.Uint32(data[4:])
				if int(sz) <= len(data)-8 {
					f.write(a, data[8:8+sz])
					if a == uint32(pool+fakeGhostIndex*slotSize)+0xEC || (f.created != 0 && a == f.created+0xEC) {
						f.ghostWrites++
					}
				}
			}
		case tProcList:
			out = make([]byte, 4+0x14)
			le.PutUint32(out, 1)
			le.PutUint32(out[4:], fakePID)
			le.PutUint64(out[8:], f.TitleID)
			copy(out[16:], "kujira-1")
		case tSetProc:
			if len(data) >= 8 && le.Uint32(data) == 1 {
				f.Selected = le.Uint32(data[4:])
			}
		case tPerfStats:
			out = make([]byte, 8*11)
			sp := f.Speed
			if sp == 0 {
				sp = 1
			}
			binary.LittleEndian.PutUint64(out[8*perfSpeedIndex:], math.Float64bits(sp))
		}
		f.mu.Unlock()
		resp := make([]byte, 16+len(out))
		copy(resp, buf[:12])
		le.PutUint32(resp[12:], uint32(len(out)))
		copy(resp[16:], out)
		f.conn.WriteToUDP(resp, from)
	}
}

// AnimSpeed : vitesse d'animation écrite dans l'acteur du fantôme (0 si jamais écrite).
func (f *Fake) AnimSpeed() float32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.created
	if a == 0 {
		a = uint32(pool + fakeGhostIndex*slotSize)
	}
	act := binary.LittleEndian.Uint32(f.read(a+slotActorPointer, 4))
	return math.Float32frombits(binary.LittleEndian.Uint32(f.read(act+actorAnimSpeed, 4)))
}

// SetSpeed change la vitesse d'émulation annoncée.
func (f *Fake) SetSpeed(v float64) {
	f.mu.Lock()
	f.Speed = v
	f.mu.Unlock()
}
