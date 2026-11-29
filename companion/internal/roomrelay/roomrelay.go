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
	"errors"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// DefaultPort : port par défaut des salons Azahar (network/room.h, DefaultRoomPort).
const DefaultPort = 24872

const maxDatagram = 64 * 1024

// HostHandler : point d'entrée /room du serveur de l'hôte. Chaque connexion WebSocket reçoit sa propre
// socket UDP vers le salon (roomAddr), donc le salon voit chaque invité comme un client distinct.
func HostHandler(roomAddr string, lg *log.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		ws.SetReadLimit(maxDatagram)
		ra, err := net.ResolveUDPAddr("udp", roomAddr)
		if err != nil {
			ws.Close(websocket.StatusInternalError, "adresse du salon invalide")
			return
		}
		uc, err := net.DialUDP("udp", nil, ra)
		if err != nil {
			ws.Close(websocket.StatusInternalError, "salon injoignable")
			return
		}
		lg.Printf("salon : un invité se relie au salon de l'hôte (%s)", roomAddr)
		pipe(r.Context(), ws, func(b []byte) error { _, err := uc.Write(b); return err },
			func(b []byte) (int, error) { return uc.Read(b) }, func() { uc.Close() })
		lg.Printf("salon : invité parti")
	})
}

// pipe relaie dans les deux sens jusqu'à la fin de l'un des côtés.
func pipe(ctx context.Context, ws *websocket.Conn, udpWrite func([]byte) error, udpRead func([]byte) (int, error), closeUDP func()) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer closeUDP()
	defer ws.CloseNow()
	go func() {
		buf := make([]byte, maxDatagram)
		for {
			n, err := udpRead(buf)
			if err != nil {
				cancel()
				return
			}
			if err := ws.Write(ctx, websocket.MessageBinary, buf[:n]); err != nil {
				cancel()
				return
			}
		}
	}()
	go func() { <-ctx.Done(); closeUDP() }()
	for {
		typ, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if typ == websocket.MessageBinary {
			if udpWrite(b) != nil {
				return
			}
		}
	}
}

// Guest : côté invité. Écoute en UDP sur listen (127.0.0.1:24872 par défaut) ; l'Azahar local s'y
// connecte par « Multiplayer > Direct Connect to Room ». Les datagrammes partent vers wsURL (/room de
// l'hôte). Une source UDP = une connexion WebSocket ; une source silencieuse 60 s est oubliée.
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

func (g *Guest) serve(ctx context.Context, uc *net.UDPConn, src *net.UDPAddr, p *guestPeer) {
	defer func() {
		g.mu.Lock()
		delete(g.peers, src.String())
		g.mu.Unlock()
	}()
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	ws, _, err := websocket.Dial(dctx, g.URL, nil)
	cancel()
	if err != nil {
		g.Log.Printf("salon : impossible de joindre l'hôte (%v)", err)
		return
	}
	ws.SetReadLimit(maxDatagram)
	g.Log.Printf("salon : Azahar relié au salon de l'hôte")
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
				idle := time.Since(p.last) > 60*time.Second
				g.mu.Unlock()
				if idle {
					stop()
					return
				}
			}
		}
	}()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-p.in:
				if ws.Write(ctx, websocket.MessageBinary, b) != nil {
					stop()
					return
				}
			}
		}
	}()
	pipeRead(ctx, ws, func(b []byte) error { _, err := uc.WriteToUDP(b, src); return err })
	ws.CloseNow()
	g.Log.Printf("salon : liaison avec le salon de l'hôte terminée")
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
