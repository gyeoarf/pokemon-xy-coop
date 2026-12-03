// Package azrpc : client du serveur RPC d'Azahar (UDP 45987, protocole version 2) et lecture
// de l'état de Pokémon X/Y 1.0 (adresses vérifiées le 29/11/2026, voir tools/rpc-spikes/addresses.json).
//
// Sert de « pilote RPC » : il tient le rôle du plugin sur le lien local tant que le plugin
// ne sait pas lire la position ni piloter un personnage. Émulateur seulement.
package azrpc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/trace"
	"math"
	"math/rand"
	"net"
	"sync"
	"time"
)

const (
	DefaultAddr = "127.0.0.1:45987"
	version     = 2
	tRead       = 1
	tWrite      = 2
	tProcList   = 3
	tSetProc    = 4
)

type Client struct {
	conn net.Conn
	buf  []byte
	// Octets d'origine des données de la zone sous le bloc d'apparence (writeLook), à remettre.
	lookMu  sync.Mutex
	lookOld []byte
	lookAt  uint32 // adresse du bloc d'apparence posé (si lookOld)
	held    bool   // ce client tient la place empruntée (scratchMu), voir holdScratch
	ids     IDs    // identifiants de nos personnages pour l'ami suivi (zéro : ami 0)
	friend  int    // ami suivi enregistré (SetFriend, k > 0), rendu par Close
	depth   int    // profondeur des opérations sur les tables du jeu (lockGame)
	// Processus du jeu choisi dans le serveur RPC : Azahar l'oublie à chaque lancement du jeu (nouveau
	// serveur), et sans lui chaque lecture écrit « No target process selected » dans son journal, plein
	// (100 Mo) en un quart d'heure (journaux des amis du 02/12) ; le choix est donc refait toutes les 3 s.
	selAt time.Time
	inSel bool
	// Tag : nom de ce client dans les traces (« ami 1 écr. »…), vide = « rpc ».
	Tag string
}

func (c *Client) tag() string {
	if c.Tag == "" {
		return "rpc"
	}
	return c.Tag
}

// keepGame refait le choix du processus du jeu au plus toutes les 3 secondes (ou tout de suite après
// une lecture incomplète : processus disparu après une relance du jeu).
func (c *Client) keepGame() {
	if c.inSel || time.Since(c.selAt) < 3*time.Second {
		return
	}
	c.inSel = true
	c.SelectGame()
	c.inSel = false
	c.selAt = time.Now()
}

func Dial(addr string) (*Client, error) {
	c, err := net.Dial("udp", addr)
	if err != nil {
		return nil, err
	}
	return &Client{conn: c, buf: make([]byte, 33*1024)}, nil
}

func (c *Client) Close() {
	c.SetFriend(0)
	c.conn.Close()
}

func (c *Client) request(typ uint32, data []byte) ([]byte, error) {
	id := rand.Uint32()
	pkt := make([]byte, 16+len(data))
	le := binary.LittleEndian
	le.PutUint32(pkt[0:], version)
	le.PutUint32(pkt[4:], id)
	le.PutUint32(pkt[8:], typ)
	le.PutUint32(pkt[12:], uint32(len(data)))
	copy(pkt[16:], data)
	for try := 0; try < 3; try++ {
		if _, err := c.conn.Write(pkt); err != nil {
			return nil, err
		}
		c.conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		for {
			n, err := c.conn.Read(c.buf)
			if err != nil {
				break // délai dépassé : on renvoie la requête
			}
			if n >= 16 && le.Uint32(c.buf[0:]) == version && le.Uint32(c.buf[4:]) == id && le.Uint32(c.buf[8:]) == typ {
				out := make([]byte, n-16)
				copy(out, c.buf[16:n])
				return out, nil
			}
		}
	}
	return nil, errors.New("pas de réponse du serveur RPC d'Azahar (option « Enable RPC server » cochée ? jeu lancé ?)")
}

func (c *Client) Read(addr, size uint32) ([]byte, error) {
	if inVirt(addr) {
		return virtRead(addr, size)
	}
	d := make([]byte, 8)
	binary.LittleEndian.PutUint32(d[0:], addr)
	binary.LittleEndian.PutUint32(d[4:], size)
	c.keepGame()
	r, err := c.request(tRead, d)
	if err == nil && uint32(len(r)) != size {
		err = fmt.Errorf("lecture incomplète à %08X", addr)
		c.selAt = time.Time{}
	}
	return r, err
}

func (c *Client) Write(addr uint32, data []byte) error {
	if inVirt(addr) {
		return virtWrite(addr, data)
	}
	d := make([]byte, 8+len(data))
	binary.LittleEndian.PutUint32(d[0:], addr)
	binary.LittleEndian.PutUint32(d[4:], uint32(len(data)))
	copy(d[8:], data)
	c.keepGame()
	trace.Write(c.tag(), addr, data)
	_, err := c.request(tWrite, d)
	if err != nil {
		trace.Printf("%s : écriture en %08X ratée : %v", c.tag(), addr, err)
	}
	return err
}

// SelectGame choisit le processus du jeu (kujira-1 = X, kujira-2 = Y) et renvoie son identifiant de titre.
func (c *Client) SelectGame() (uint64, error) {
	d := make([]byte, 8)
	binary.LittleEndian.PutUint32(d[4:], 0x7FFFFFFF)
	r, err := c.request(tProcList, d)
	if err != nil {
		return 0, err
	}
	if len(r) < 4 {
		return 0, errors.New("aucun jeu lancé dans Azahar")
	}
	n := int(binary.LittleEndian.Uint32(r))
	for i := 0; i < n && 4+(i+1)*0x14 <= len(r); i++ {
		e := r[4+i*0x14:]
		pid := binary.LittleEndian.Uint32(e)
		tid := binary.LittleEndian.Uint64(e[4:])
		if tid == 0x0004000000055D00 || tid == 0x0004000000055E00 {
			s := make([]byte, 8)
			binary.LittleEndian.PutUint32(s[0:], 1)
			binary.LittleEndian.PutUint32(s[4:], pid)
			_, err := c.request(tSetProc, s)
			if err == nil {
				c.selAt = time.Now()
			}
			return tid, err
		}
	}
	return 0, errors.New("Pokémon X ou Y n'est pas lancé dans Azahar")
}

// ---- Pokémon X/Y 1.0 ----

const (
	saveSit   = 0x08C67180 // u16 zone, u16 direction, +0x10 : x, y, z (float32)
	busyFlag  = 0x08C67028 // u8 : 0 = le joueur est libre, 1 = dialogue, scène, combat ou menu
	pool      = 0x08D03924 // réserve des personnages de la carte
	slotSize  = 0xAA8
	slotCount = 19
	moveVT    = 0x005996A8
	actorVT   = 0x007AB31C
	heapLo    = 0x08000000
	heapHi    = 0x0E000000
)

type Slot struct {
	Index    int
	Addr     uint32
	Actor    uint32
	EventID  uint16
	Model    uint16
	MoveCode uint16
}

type PlayerState struct {
	Zone uint16
	Pos  [3]float32
	Yaw  float32 // radians : 0 = bas, pi/2 = droite, pi = haut
	Anim uint16  // 2 arrêt, 4 marche, 5 course
	Rail bool    // position de l'emplacement sur un rail (extérieur d'Illumis) : Pos vient de l'acteur
	// RailData : fiches de rail de l'emplacement du héros ([+0x64, +0x114), voir RailOf), nil hors rail.
	RailData []byte
	RailID   uint32 // u32 brut en +0xEC (identifiant du rail sur un rail), pour le diagnostic
}

func u32(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }
func u16(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }
func f32(b []byte) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(b))
}
func putF(b []byte, v float32) { binary.LittleEndian.PutUint32(b, math.Float32bits(v)) }

// Slots liste les personnages vivants de la carte courante.
func (c *Client) Slots() ([]Slot, error) {
	var out []Slot
	for k := 0; k < slotCount; k++ {
		a := uint32(pool + k*slotSize)
		h, err := c.Read(a, 0x14)
		if err != nil {
			return nil, err
		}
		if u32(h) != moveVT {
			continue
		}
		p, err := c.Read(a+0x97C, 4)
		if err != nil {
			return nil, err
		}
		act := u32(p)
		if act < heapLo || act >= heapHi {
			continue
		}
		v, err := c.Read(act, 4)
		if err != nil {
			return nil, err
		}
		if u32(v) != actorVT {
			continue
		}
		out = append(out, Slot{Index: k, Addr: a, Actor: act, EventID: u16(h[0x0C:]), Model: u16(h[0x10:]), MoveCode: u16(h[0x12:])})
	}
	return out, nil
}

// Alive vérifie qu'un emplacement désigne toujours le même personnage (faux après un changement de carte).
func (c *Client) Alive(s Slot) bool {
	p, err := c.Read(s.Addr+0x97C, 4)
	if err != nil || u32(p) != s.Actor {
		return false
	}
	v, err := c.Read(s.Actor, 4)
	return err == nil && u32(v) == actorVT
}

func (c *Client) Zone() (uint16, error) {
	d, err := c.Read(saveSit, 2)
	if err != nil {
		return 0, err
	}
	return u16(d), nil
}

// Busy dit si le jeu a retiré la main au joueur : dialogue ou panneau ouvert, scène scriptée, combat,
// menu (équipe, sac, sauvegarde). Vérifié en jeu le 30/11 sur X 1.0 (dialogue et menu X), et sur 96
// relevés d'une vraie partie : 0 chaque fois que le joueur pouvait marcher, 1 sinon.
func (c *Client) Busy() (bool, error) {
	d, err := c.Read(busyFlag, 1)
	if err != nil {
		return false, err
	}
	return d[0] != 0, nil
}

// Player lit l'état du joueur (player = emplacement dont l'identifiant vaut 0xFF).
func (c *Client) Player(player Slot) (PlayerState, error) {
	var st PlayerState
	z, err := c.Zone()
	if err != nil {
		return st, err
	}
	sb, err := c.Read(player.Addr+RailStart, 0x120-RailStart)
	if err != nil {
		return st, err
	}
	d := sb[0xEC-RailStart:]
	a, err := c.Read(player.Actor+0x4C, 0x11C)
	if err != nil {
		return st, err
	}
	st.Zone = z
	for i := 0; i < 3; i++ {
		st.Pos[i] = f32(d[4*i:])
	}
	st.Anim = uint16(a[2])
	// Position seulement : le mode rail se décide sur les fiches (RailOf), pas sur un écart de positions
	// qui peut aussi venir d'un passage de porte.
	st.Pos, _ = worldPos(st.Pos, a)
	st.RailID = u32(sb[0xEC-RailStart:])
	if r := RailOf(sb[:RailEnd-RailStart]); r != nil {
		// Sur un rail : la position dans le monde est en +0x114 (calculée par le jeu, égale à la
		// translation de la matrice de l'acteur ; relevé du Mac le 01/12).
		st.Rail, st.RailData = true, r
		w := sb[0x114-RailStart:]
		st.Pos = [3]float32{f32(w), f32(w[4:]), f32(w[8:])}
	}
	// Rotation en angles d'Euler (x, y, z) en +0x160. Tourné vers le haut, le jeu écrit (pi, 0, pi)
	// et non (0, pi, 0) : le lacet seul vaudrait 0, comme vers le bas. On ramène ce cas à pi - y.
	st.Yaw = yawFromEuler(f32(a[0x160-0x4C:]), f32(a[0x164-0x4C:]))
	return st, nil
}

// worldPos : à l'extérieur d'Illumis (zone 67, mode « rail »), l'emplacement +0xEC donne une
// coordonnée sur le rail (0, 0, 18) et non la position dans le monde. La vraie position est la
// translation de la matrice 3×4 de l'acteur (+0x90) : x en +0x9C, y en +0xAC, z en +0xBC (relevé du Mac,
// 01/12 ; ailleurs x et z y valent exactement l'emplacement pendant la marche). a : acteur depuis +0x4C.
// La position de l'emplacement reste la référence partout ailleurs (vérifiée) ; celle de l'acteur
// n'est prise que si elle en est loin (plus de 40, deux cases), donc sur un rail.
func worldPos(slot [3]float32, a []byte) ([3]float32, bool) {
	m := [3]float32{f32(a[0x9C-0x4C:]), f32(a[0xAC-0x4C:]), f32(a[0xBC-0x4C:])}
	if m == ([3]float32{}) || math.IsNaN(float64(m[0])) || math.IsNaN(float64(m[2])) {
		return slot, false
	}
	if math.Abs(float64(m[0]-slot[0])) > 40 || math.Abs(float64(m[2]-slot[2])) > 40 {
		return m, true
	}
	return slot, false
}

// Rues d'Illumis (relevés du Mac, 01/12, X 1.0) : sur un rail, les trois triplets de case de
// l'emplacement sont des fiches de rail de 0x2C octets en +0x64, +0x90 et +0xBC (+4 identifiant de rail,
// +8 segment, +0xC position le long du rail en cases, +0x10 écart latéral en cases, puis des directions),
// et +0xE8 une quatrième fiche en unités (+0xEC identifiant, +0xF4 le long du rail, +0xF8 latéral). Le jeu
// en déduit lui-même la position dans le monde (+0x114) et la matrice de l'acteur. Recopier ces octets
// d'un emplacement à un autre y place le personnage (essai S1 du Mac : Lucario debout derrière le héros).
const (
	RailStart = 0x64
	RailEnd   = 0x114
)

// RailOf : fiches de rail ([+0x64, +0x114) d'un emplacement, lues à partir de +0x64) si le personnage est
// sur un rail, sinon nil. Reconnu à l'identifiant de rail en +0xEC : soit un petit nombre (0x00018975,
// 0x0001E048 en zone 69 ; lu comme un flottant, un dénormalisé, ce qu'une vraie position n'est jamais),
// soit un nombre quelconque repris par les quatre fiches (zone 67).
func RailOf(b []byte) []byte {
	if len(b) < RailEnd-RailStart {
		return nil
	}
	id := u32(b[0xEC-RailStart:])
	// Identifiant du rail en +0xEC : petit nombre en zone 69 (0x0001E048), grand en zone 67 (0x0203E3CD,
	// relevé du Mac le 01/12), où il est repris par les quatre fiches (+0x68, +0x94, +0xC0, +0xEC). Hors
	// rail, +0x68 est une case et +0xEC une position du monde : jamais égales.
	same := id == u32(b[0x68-RailStart:]) && id == u32(b[0x94-RailStart:]) && id == u32(b[0xC0-RailStart:])
	if id == 0 || id >= 0x00800000 && !same {
		return nil
	}
	return append([]byte{}, b[:RailEnd-RailStart]...)
}

// RailShift : copie de fiches de rail avancée de d cases le long du rail (négatif : en arrière), comme
// dans l'essai S1 du Mac : +d aux trois positions en cases (+0x70, +0x9C, +0xC8), +18 d en unités (+0xF4).
func RailShift(r []byte, d float32) []byte {
	if len(r) != RailEnd-RailStart {
		return nil
	}
	out := append([]byte{}, r...)
	for _, off := range []int{0x70, 0x9C, 0xC8} {
		putF(out[off-RailStart:], f32(out[off-RailStart:])+d)
	}
	putF(out[0xF4-RailStart:], f32(out[0xF4-RailStart:])+18*d)
	return out
}

// Fiches de position sur un rail : le long du rail en cases (+0x70, +0x9C, +0xC8) et en unités (+0xF4,
// 18 par case) ; en travers du rail, mêmes fiches 4 octets plus loin (+0x74, +0xA0, +0xCC, +0xF8 :
// repérées par le Mac le 01/12, pas encore essayées seules).
var railAlong = []int{0x70, 0x9C, 0xC8, 0xF4}
var railAcross = []int{0x74, 0xA0, 0xCC, 0xF8}

// RailSide décale des fiches de rail de d cases en travers du rail (nil si la taille ne va pas).
func RailSide(r []byte, d float32) []byte {
	if len(r) != RailEnd-RailStart {
		return nil
	}
	out := append([]byte{}, r...)
	for i, off := range railAcross {
		k := d
		if i == 3 {
			k = 18 * d
		}
		putF(out[off-RailStart:], f32(out[off-RailStart:])+k)
	}
	return out
}

// RailAhead : fiches du point symétrique de back par rapport à now (autant devant now que back est
// derrière), le long et en travers ; nil si les deux points ne sont pas sur le même rail.
func RailAhead(now, back []byte) []byte {
	if len(now) != RailEnd-RailStart || len(back) != len(now) ||
		binary.LittleEndian.Uint32(now[0xEC-RailStart:]) != binary.LittleEndian.Uint32(back[0xEC-RailStart:]) {
		return nil
	}
	out := append([]byte{}, now...)
	for _, off := range append(append([]int{}, railAlong...), railAcross...) {
		o := off - RailStart
		putF(out[o:], 2*f32(now[o:])-f32(back[o:]))
	}
	return out
}

// PlaceOnRail pose un personnage sur un rail en écrivant ses fiches (copiées d'un autre personnage) ;
// le jeu calcule lui-même sa position dans le monde.
func (c *Client) PlaceOnRail(s Slot, rail []byte) error {
	if len(rail) != RailEnd-RailStart {
		return errors.New("fiches de rail de taille inattendue")
	}
	return c.Write(s.Addr+RailStart, rail)
}

// yawFromEuler : lacet du héros d'après ses angles d'Euler x et y (vérifié en jeu le 30/11 : vers le haut
// = (pi, 0, pi), vers le bas = (0, 0, 0)).
func yawFromEuler(rx, ry float32) float32 {
	if rx > 1.5 || rx < -1.5 {
		return math.Pi - ry
	}
	return ry
}

// MoveGhost place un personnage : position (maître +0xEC et copie +0x114), cases, direction.
func (c *Client) MoveGhost(s Slot, pos [3]float32, yaw float32) error {
	pb := make([]byte, 12)
	for i := 0; i < 3; i++ {
		putF(pb[4*i:], pos[i])
	}
	if err := c.Write(s.Addr+0xEC, pb); err != nil {
		return err
	}
	c.Write(s.Addr+0x114, pb)
	tx, tz := make([]byte, 4), make([]byte, 4)
	putF(tx, float32(math.Round(float64(pos[0]-9)/18)))
	putF(tz, float32(math.Round(float64(pos[2]-9)/18)))
	for _, off := range []uint32{0x68, 0x94, 0xC0} {
		c.Write(s.Addr+off, tx)
		c.Write(s.Addr+off+8, tz)
	}
	dv := make([]byte, 48)
	sn, cs := float32(math.Sin(float64(yaw))), float32(math.Cos(float64(yaw)))
	for i := 0; i < 4; i++ {
		putF(dv[12*i:], sn)
		putF(dv[12*i+8:], cs)
	}
	return c.Write(s.Addr+0x1C, dv)
}

// Poche « Objets » du sac (X et Y 1.0, image en mémoire du bloc de sauvegarde, décalage 0x400 du
// fichier) : 144 entrées {u16 objet, u16 quantité}, relevé du Mac le 02/12 (vérifié en jeu : (4, 10)
// puis (4, 9) après un lancer).
const (
	bagItems     = 0x08C67554
	bagItemSlots = 144
)

// isBall : numéros d'objet des Balls (1 à 16, Balls Noigrume 492 à 499, Rêve Ball 576).
func isBall(item uint16) bool {
	return (item >= 1 && item <= 16) || (item >= 492 && item <= 499) || item == 576
}

// Balls : nombre de Balls dans le sac (0 avant le tuto de capture).
func (c *Client) Balls() (int, error) {
	b, err := c.Read(bagItems, bagItemSlots*4)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := 0; i < bagItemSlots; i++ {
		if isBall(u16(b[4*i:])) {
			n += int(u16(b[4*i+2:]))
		}
	}
	return n, nil
}
