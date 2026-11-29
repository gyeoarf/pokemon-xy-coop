package roomrelay

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Salon simulé : renvoie chaque datagramme préfixé de l'adresse de l'expéditeur vue par le salon.
func echoRoom(t *testing.T) string {
	uc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { uc.Close() })
	go func() {
		buf := make([]byte, 65536)
		for {
			n, src, err := uc.ReadFromUDP(buf)
			if err != nil {
				return
			}
			uc.WriteToUDP(append([]byte(src.String()+"|"), buf[:n]...), src)
		}
	}()
	return uc.LocalAddr().String()
}

func freeUDP(t *testing.T) string {
	c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().String()
}

// Deux « Azahar » invités passent par le relais : chacun reçoit ses propres réponses, et le salon voit
// deux clients distincts. Gros datagrammes (jusqu'à 1400 octets, taille ENet) intacts.
func TestRelayTwoClients(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	srv := httptest.NewServer(HostHandler(echoRoom(t), quiet))
	defer srv.Close()
	listen := freeUDP(t)
	g := &Guest{URL: "ws" + strings.TrimPrefix(srv.URL, "http"), Listen: listen, Log: quiet}
	go g.Run(ctx)
	time.Sleep(100 * time.Millisecond)

	seen := map[string]bool{}
	for k := 0; k < 2; k++ {
		c, err := net.Dial("udp", listen)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		for i := 0; i < 20; i++ {
			msg := bytes.Repeat([]byte{byte('a' + k)}, 1+i*70)
			msg = append(msg, []byte(fmt.Sprintf("#%d", i))...)
			c.Write(msg)
			c.SetReadDeadline(time.Now().Add(3 * time.Second))
			buf := make([]byte, 65536)
			n, err := c.Read(buf)
			if err != nil {
				t.Fatalf("client %d, datagramme %d : %v", k, i, err)
			}
			parts := strings.SplitN(string(buf[:n]), "|", 2)
			if len(parts) != 2 || parts[1] != string(msg) {
				t.Fatalf("client %d : réponse inattendue (%d octets)", k, n)
			}
			seen[parts[0]] = true
		}
	}
	if len(seen) != 2 {
		t.Fatalf("le salon devrait voir 2 clients, il en voit %d", len(seen))
	}
}

// cutProxy : relais TCP qu'on peut couper (panne du tunnel simulée).
type cutProxy struct {
	mu    sync.Mutex
	conns []net.Conn
	down  bool
}

func (c *cutProxy) start(t *testing.T, target string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			a, err := ln.Accept()
			if err != nil {
				return
			}
			c.mu.Lock()
			if c.down {
				c.mu.Unlock()
				a.Close()
				continue
			}
			b, err := net.Dial("tcp", target)
			if err != nil {
				c.mu.Unlock()
				a.Close()
				continue
			}
			c.conns = append(c.conns, a, b)
			c.mu.Unlock()
			go io.Copy(a, b)
			go io.Copy(b, a)
		}
	}()
	return ln.Addr().String()
}

func (c *cutProxy) set(down bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.down = down
	if down {
		for _, x := range c.conns {
			x.Close()
		}
		c.conns = nil
	}
}

// Coupure du tunnel pendant un échange : le relais se refait seul, et le salon voit toujours la même
// adresse pour l'invité (sinon ENet l'expulserait du salon).
func TestRelayResumesAfterCut(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	srv := httptest.NewServer(HostHandler(echoRoom(t), quiet))
	defer srv.Close()
	px := &cutProxy{}
	addr := px.start(t, strings.TrimPrefix(srv.URL, "http://"))
	listen := freeUDP(t)
	g := &Guest{URL: "ws://" + addr + "/room", Listen: listen, Log: quiet}
	go g.Run(ctx)
	time.Sleep(100 * time.Millisecond)
	c, err := net.Dial("udp", listen)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// ask envoie jusqu'à obtenir une réponse (comme ENet qui renvoie), renvoie l'adresse vue par le salon.
	ask := func(i int, within time.Duration) string {
		msg := fmt.Sprintf("paquet %d", i)
		end := time.Now().Add(within)
		buf := make([]byte, 65536)
		for time.Now().Before(end) {
			c.Write([]byte(msg))
			c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			for {
				n, err := c.Read(buf)
				if err != nil {
					break
				}
				parts := strings.SplitN(string(buf[:n]), "|", 2)
				if len(parts) == 2 && parts[1] == msg {
					return parts[0]
				}
			}
		}
		t.Fatalf("paquet %d : pas de réponse en %s", i, within)
		return ""
	}
	before := ask(0, 3*time.Second)
	for i := 1; i < 10; i++ {
		ask(i, 3*time.Second)
	}
	px.set(true)
	time.Sleep(1500 * time.Millisecond) // le joueur continue d'envoyer pendant la coupure
	for i := 0; i < 5; i++ {
		c.Write([]byte("perdu"))
	}
	px.set(false)
	after := ask(100, 8*time.Second)
	if after != before {
		t.Fatalf("après la coupure, le salon voit une autre adresse (%s au lieu de %s) : Azahar serait expulsé", after, before)
	}
	for i := 101; i < 120; i++ {
		if a := ask(i, 3*time.Second); a != before {
			t.Fatalf("adresse changée en cours de route")
		}
	}
}

// Sans identifiant de session (compagnon 0.6), le relais marche comme avant.
func TestRelayWithoutSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv := httptest.NewServer(HostHandler(echoRoom(t), log.New(io.Discard, "", 0)))
	defer srv.Close()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	ws.Write(ctx, websocket.MessageBinary, []byte("bonjour"))
	_, b, err := ws.Read(ctx)
	if err != nil || !strings.HasSuffix(string(b), "|bonjour") {
		t.Fatalf("réponse inattendue : %q %v", b, err)
	}
}
