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
	"testing"
	"time"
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
