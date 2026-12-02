package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/peer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// Coupures : un refus n'est pas redit comme une « connexion perdue » ; un hôte injoignable rappelle
// que son lien change s'il a relancé.
func TestLostMessage(t *testing.T) {
	if m := lostMessage(&peer.RejectedError{Reject: proto.Reject{Code: "full", Message: "Partie pleine."}}); m != "" {
		t.Fatalf("refus redit : %q", m)
	}
	if m := lostMessage(errors.New("failed to WebSocket dial: expected handshake response status code 101 but got 530")); !strings.Contains(m, "nouveau") {
		t.Fatalf("lien périmé : %q", m)
	}
	if m := lostMessage(errors.New("l'hôte ne répond plus")); !strings.Contains(m, "Reconnexion") {
		t.Fatalf("coupure muette : %q", m)
	}
}

// À trois : Tom perd le réseau ; pendant sa coupure, Léa (son ami affiché) quitte pour de bon. À son
// retour, Tom doit afficher Zoé, pas attendre Léa pour toujours.
func TestFriendLeftWhileDisconnected(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	if testing.Verbose() {
		quiet = log.Default()
	}
	hj, _ := journal.Open("")
	haddr, err := hub.New("hub", hj, quiet).Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	px := &cutProxy{}
	paddr := px.start(t, haddr)
	mk := func(name, addr string) *Player {
		return &Player{Name: name, URL: "ws://" + addr + "/ws", UseBridge: true, BridgeAddr: freePort(t), Log: quiet, Dir: t.TempDir()}
	}
	a, b, c := mk("Lea", haddr), mk("Tom", paddr), mk("Zoe", haddr)
	actx, acancel := context.WithCancel(ctx)
	go a.Run(actx)
	pa := dialPlugin(t, a.BridgeAddr)
	for !a.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	go b.Run(ctx)
	pb := dialPlugin(t, b.BridgeAddr)
	for !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	go c.Run(ctx)
	pc := dialPlugin(t, c.BridgeAddr)
	for !c.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	pa.send("POS 12 100.00 0.00 200.00 0.0000 2")
	pb.wait(t, 0, "GHOST 12 100.00", 5*time.Second)

	px.set(true)
	for b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	acancel() // Léa part pendant la coupure de Tom
	time.Sleep(500 * time.Millisecond)
	k := pb.n()
	px.set(false)
	for !b.connected() {
		time.Sleep(20 * time.Millisecond)
	}
	for i := 0; i < 40; i++ {
		pc.send(fmt.Sprintf("POS 12 9%02d.00 0.00 900.00 0.0000 4", i))
		time.Sleep(50 * time.Millisecond)
	}
	pb.wait(t, k, "GHOST 12 9", 5*time.Second)
}
