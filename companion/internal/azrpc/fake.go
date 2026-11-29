package azrpc

// Faux Azahar pour les tests : serveur RPC (UDP, protocole v2) au-dessus d'une mémoire simulée
// qui reprend la disposition de Pokémon X/Y 1.0 (voir tools/rpc-spikes/addresses.json).
// Un joueur marche en rond ; un PNJ au modèle du héros sert de fantôme. Aucun fichier du jeu.

import (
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
	TitleID uint64
	Zone    uint16
	Center  [3]float32 // centre du cercle parcouru par le joueur
	Radius  float32
	Period  time.Duration

	mu    sync.Mutex
	pages map[uint32][]byte
	conn  *net.UDPConn
	done  chan struct{}
	start time.Time
	// Écritures reçues sur le fantôme
	ghostWrites int
}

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
	f.w16(saveSit, f.Zone)
	slots := []struct {
		ev, model, move uint16
		act             uint32
	}{{0xFF, 1, 1, fakePlayerAct}, {5, 2, 0x2F, fakeGhostAct}}
	for k, s := range slots {
		a := uint32(pool + k*slotSize)
		f.w32(a, moveVT)
		f.w16(a+0x0C, s.ev)
		f.w16(a+0x10, s.model)
		f.w16(a+0x12, s.move)
		f.w32(a+0x97C, s.act)
		f.w32(s.act, actorVT)
	}
	f.w32(fakeGhostAct+0x4C, 2) // fantôme à l'arrêt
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

// Ghost renvoie la position actuelle du PNJ fantôme et le nombre d'écritures reçues.
func (f *Fake) Ghost() ([3]float32, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.read(uint32(pool+fakeGhostIndex*slotSize)+0xEC, 12)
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
		a := uint32(pool)
		for i := 0; i < 3; i++ {
			f.wf(a+0xEC+uint32(4*i), p[i])
		}
		f.write(fakePlayerAct+0x4C, []byte{0, 0, 4}) // marche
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
			if len(data) >= 8 {
				out = f.read(le.Uint32(data), le.Uint32(data[4:]))
			}
		case tWrite:
			if len(data) >= 8 {
				a, sz := le.Uint32(data), le.Uint32(data[4:])
				if int(sz) <= len(data)-8 {
					f.write(a, data[8:8+sz])
					if a == uint32(pool+fakeGhostIndex*slotSize)+0xEC {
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
		}
		f.mu.Unlock()
		resp := make([]byte, 16+len(out))
		copy(resp, buf[:12])
		le.PutUint32(resp[12:], uint32(len(out)))
		copy(resp[16:], out)
		f.conn.WriteToUDP(resp, from)
	}
}
