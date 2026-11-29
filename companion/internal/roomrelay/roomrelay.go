// Package roomrelay : échanges et combats natifs (sans-fil local de X/Y) entre deux joueurs à distance,
// sans serveur central ni port ouvert.
//
// Le sans-fil local de deux Azahar passe par un « salon » Azahar (protocole ENet sur UDP, port 24872).
// Le tunnel Cloudflare ne transporte que du HTTP/WebSocket : on fait donc passer chaque datagramme UDP
// dans un message WebSocket binaire, par le même lien que le reste du mod.
//
//	Azahar invité --UDP--> compagnon invité (127.0.0.1:24872) ==WebSocket /room==> compagnon hôte
//	    --UDP--> salon de l'Azahar hôte (Multiplayer > Host Room, 127.0.0.1:24872)
//
// Un message WebSocket = un datagramme, dans les deux sens. ENet gère lui-même pertes et ordre.
package roomrelay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// DefaultPort : port par défaut des salons Azahar (network/room.h, DefaultRoomPort).
const DefaultPort = 24872

const maxDatagram = 64 * 1024

// HostHandler : point d'entrée /room du serveur de l'hôte. Chaque session d'invité (paramètre « s »
// de l'URL) a sa propre socket UDP vers le salon (roomAddr) : le salon voit chaque invité comme un
// client distinct. Si le lien WebSocket tombe (coupure du tunnel), la socket UDP est gardée
// SessionGrace : l'invité qui revient avec le même « s » reprend la même adresse vue par le salon,
// et ENet continue la session au lieu d'expulser le joueur. Sans « s » (ancien compagnon), pas de reprise.
func HostHandler(roomAddr string, lg *log.Logger) http.Handler {
	return &host{room: roomAddr, lg: lg, sess: map[string]*hostSession{}}
}

// SessionGrace : durée pendant laquelle une session d'invité coupée reste reprenable.
var SessionGrace = 2 * time.Minute

type host struct {
	room string
	lg   *log.Logger
	mu   sync.Mutex
	sess map[string]*hostSession
}

type hostSession struct {
	uc   *net.UDPConn
	mu   sync.Mutex
	ws   *websocket.Conn // lien courant (nil pendant une coupure)
	gen  int
	gone time.Time // fin du dernier lien
}

func (h *host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	ws.SetReadLimit(maxDatagram)
	sid := r.URL.Query().Get("s")
	if len(sid) > 64 {
		sid = sid[:64]
	}
	s, resumed, err := h.session(sid)
	if err != nil {
		ws.Close(websocket.StatusInternalError, "salon injoignable")
		return
	}
	s.mu.Lock()
	if s.ws != nil {
		s.ws.CloseNow() // ancien lien encore ouvert : le nouveau le remplace
	}
	s.ws = ws
	s.gen++
	gen := s.gen
	s.mu.Unlock()
	if resumed {
		h.lg.Printf("salon : l'invité revient après une coupure, sa place dans le salon est gardée")
	} else {
		h.lg.Printf("salon : un invité se relie au salon de l'hôte (%s)", h.room)
	}
	ctx := r.Context()
	for {
		typ, b, err := ws.Read(ctx)
		if err != nil {
			break
		}
		if typ == websocket.MessageBinary {
			if _, err := s.uc.Write(b); err != nil {
				break
			}
		}
	}
	ws.CloseNow()
	s.mu.Lock()
	if s.gen == gen {
		s.ws = nil
		s.gone = time.Now()
	}
	s.mu.Unlock()
	if sid == "" {
		s.uc.Close()
		h.lg.Printf("salon : invité parti")
		return
	}
	h.lg.Printf("salon : lien de l'invité interrompu (reprise possible pendant %s)", SessionGrace)
}

// session : session existante (reprise) ou nouvelle socket UDP vers le salon.
func (h *host) session(sid string) (*hostSession, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sid != "" {
		if s := h.sess[sid]; s != nil {
			return s, true, nil
		}
	}
	ra, err := net.ResolveUDPAddr("udp", h.room)
	if err != nil {
		return nil, false, err
	}
	uc, err := net.DialUDP("udp", nil, ra)
	if err != nil {
		return nil, false, err
	}
	s := &hostSession{uc: uc}
	if sid != "" {
		if len(h.sess) == 0 {
			go h.janitor()
		}
		h.sess[sid] = s
	}
	go s.fromRoom()
	return s, false, nil
}

// fromRoom : datagrammes du salon vers le lien courant (jetés pendant une coupure : ENet renvoie).
func (s *hostSession) fromRoom() {
	buf := make([]byte, maxDatagram)
	for {
		n, err := s.uc.Read(buf)
		if err != nil {
			return
		}
		s.mu.Lock()
		ws := s.ws
		s.mu.Unlock()
		if ws != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if ws.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
				ws.CloseNow()
			}
			cancel()
		}
	}
}

// janitor ferme les sessions coupées depuis plus de SessionGrace.
func (h *host) janitor() {
	tk := time.NewTicker(SessionGrace / 4)
	defer tk.Stop()
	for range tk.C {
		h.mu.Lock()
		for id, s := range h.sess {
			s.mu.Lock()
			dead := s.ws == nil && !s.gone.IsZero() && time.Since(s.gone) > SessionGrace
			s.mu.Unlock()
			if dead {
				s.uc.Close()
				delete(h.sess, id)
			}
		}
		empty := len(h.sess) == 0
		h.mu.Unlock()
		if empty {
			return
		}
	}
}

// Guest : côté invité. Écoute en UDP sur listen (127.0.0.1:24872 par défaut) ; l'Azahar local s'y
// connecte par « Multiplayer > Direct Connect to Room ». Les datagrammes partent vers wsURL (/room de
// l'hôte). Une source UDP = une session (reprise après coupure) ; une source silencieuse 60 s est oubliée.
type Guest struct {
	URL    string // ws(s)://hôte/room
	Listen string
	Log    *log.Logger

	mu    sync.Mutex
	peers map[string]*guestPeer
}

type guestPeer struct {
	in   chan []byte
	last time.Time
}

func (g *Guest) Run(ctx context.Context) error {
	if g.Listen == "" {
		g.Listen = "127.0.0.1:24872"
	}
	la, err := net.ResolveUDPAddr("udp", g.Listen)
	if err != nil {
		return err
	}
	uc, err := net.ListenUDP("udp", la)
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); uc.Close() }()
	g.peers = map[string]*guestPeer{}
	buf := make([]byte, maxDatagram)
	for {
		n, src, err := uc.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return err
			}
			continue
		}
		b := append([]byte(nil), buf[:n]...)
		g.mu.Lock()
		p := g.peers[src.String()]
		if p == nil {
			p = &guestPeer{in: make(chan []byte, 256)}
			g.peers[src.String()] = p
			go g.serve(ctx, uc, src, p)
		}
		p.last = time.Now()
		g.mu.Unlock()
		select {
		case p.in <- b:
		default: // file pleine : on jette, ENet renverra
		}
	}
}

// serve : une source UDP (l'Azahar local) reliée au salon de l'hôte. Le lien WebSocket est refait
// tout seul après une coupure, avec le même identifiant de session : l'hôte garde la même socket
// vers le salon, donc Azahar reste dans le salon (ENet renvoie ce qui s'est perdu entre-temps).
func (g *Guest) serve(ctx context.Context, uc *net.UDPConn, src *net.UDPAddr, p *guestPeer) {
	defer func() {
		g.mu.Lock()
		delete(g.peers, src.String())
		g.mu.Unlock()
	}()
	sep := "?"
	if strings.Contains(g.URL, "?") {
		sep = "&"
	}
	url := g.URL + sep + "s=" + newSessionID()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() { // inactivité : Azahar a quitté le salon
		tk := time.NewTicker(5 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
				g.mu.Lock()
				idle := time.Since(p.last) > GuestIdle
				g.mu.Unlock()
				if idle {
					stop()
					return
				}
			}
		}
	}()
	wait := 250 * time.Millisecond
	linked, failing := false, false
	for ctx.Err() == nil {
		dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		ws, _, err := websocket.Dial(dctx, url, nil)
		cancel()
		if err != nil {
			if !failing {
				g.Log.Printf("salon : impossible de joindre l'hôte (%v), nouvelle tentative...", err)
				failing = true
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
			wait = min(wait*2, 4*time.Second)
			continue
		}
		failing, wait = false, 250*time.Millisecond
		if linked {
			g.Log.Printf("salon : lien avec l'hôte rétabli")
		} else {
			g.Log.Printf("salon : Azahar relié au salon de l'hôte")
			linked = true
		}
		ws.SetReadLimit(maxDatagram)
		g.link(ctx, ws, uc, src, p)
		if ctx.Err() == nil {
			g.Log.Printf("salon : lien avec l'hôte coupé, reconnexion...")
		}
	}
	g.Log.Printf("salon : liaison avec le salon de l'hôte terminée")
}

// GuestIdle : une source UDP silencieuse plus longtemps est oubliée (Azahar a quitté le salon).
var GuestIdle = 60 * time.Second

// link relaie sur un lien WebSocket jusqu'à sa fin.
func (g *Guest) link(ctx context.Context, ws *websocket.Conn, uc *net.UDPConn, src *net.UDPAddr, p *guestPeer) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer ws.CloseNow()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-p.in:
				if ws.Write(ctx, websocket.MessageBinary, b) != nil {
					cancel()
					return
				}
			}
		}
	}()
	pipeRead(ctx, ws, func(b []byte) error { _, err := uc.WriteToUDP(b, src); return err })
}

func newSessionID() string {
	var b [12]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func pipeRead(ctx context.Context, ws *websocket.Conn, out func([]byte) error) {
	for {
		typ, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if typ == websocket.MessageBinary && out(b) != nil {
			return
		}
	}
}
