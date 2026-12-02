package peer

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/coder/websocket"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

func TestNormalizeURL(t *testing.T) {
	cases := map[string]string{
		"https://abc-def.trycloudflare.com": "wss://abc-def.trycloudflare.com/ws",
		"abc-def.trycloudflare.com":         "wss://abc-def.trycloudflare.com/ws",
		"100.64.0.2":                        "ws://100.64.0.2:47800/ws",
		"100.64.0.2:5000":                   "ws://100.64.0.2:5000/ws",
		" ws://127.0.0.1:47800/ws ":         "ws://127.0.0.1:47800/ws",
	}
	for in, want := range cases {
		got, err := NormalizeURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeURL(%q) = %q, %v ; attendu %q", in, got, err, want)
		}
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("délai dépassé : %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Un joueur joue seul (hors ligne), puis se connecte : l'autre reçoit tout, sans doublon.
func TestOfflineEventsAreResynced(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, _ := journal.Open("")
	h := hub.New("host", hj, quiet)
	addr, err := h.Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "ws://" + addr + "/ws"

	ja, _ := journal.Open("")
	a := &Client{URL: url, Journal: ja, Log: quiet, Hello: proto.Hello{PeerID: "A", Name: "A"}}
	jb, _ := journal.Open("")
	b := &Client{URL: url, Journal: jb, Log: quiet, Hello: proto.Hello{PeerID: "B", Name: "B"}}
	var got atomic.Int32
	b.CB.OnEvent = func(ev proto.Event) { got.Add(1) }

	// A hors ligne : 3 événements
	for i := 0; i < 3; i++ {
		a.Emit("catch", map[string]int{"i": i})
	}
	go b.Run(ctx)
	waitFor(t, "B connecté", b.Connected)
	go a.Run(ctx)
	waitFor(t, "A connecté", a.Connected)
	waitFor(t, "B reçoit les 3 événements hors ligne", func() bool { return got.Load() == 3 })
	// En ligne : 1 de plus
	a.Emit("chat", proto.Chat{Text: "salut"})
	waitFor(t, "B reçoit l'événement en ligne", func() bool { return got.Load() == 4 })
	if k := jb.Known()["A"]; k != 4 {
		t.Fatalf("B connaît %d événements de A, attendu 4", k)
	}
	if hj.Len() != 4 {
		t.Fatalf("le journal de l'hôte a %d événements, attendu 4", hj.Len())
	}
}

func TestVersionMismatchIsRejected(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, _ := journal.Open("")
	addr, _ := hub.New("host", hj, quiet).Listen(ctx, "127.0.0.1:0")
	ws, _, err := websocket.Dial(ctx, "ws://"+addr+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	ws.Write(ctx, websocket.MessageText, proto.MustEncode(proto.THello, "Z", proto.Hello{Proto: 99, PeerID: "Z"}))
	_, data, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	env, _ := proto.Decode(data)
	if env.Type != proto.TReject {
		t.Fatalf("attendu reject, reçu %q", env.Type)
	}
}

func TestAppVersionMismatchIsRejected(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, _ := journal.Open("")
	h := hub.New("host", hj, quiet)
	h.App = "coop/0.9.20"
	addr, _ := h.Listen(ctx, "127.0.0.1:0")
	for _, c := range []struct {
		app    string
		reject bool
	}{{"coop/0.9.19", true}, {"coop/0.9.20", false}} {
		ws, _, err := websocket.Dial(ctx, "ws://"+addr+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		ws.Write(ctx, websocket.MessageText, proto.MustEncode(proto.THello, "Z", proto.Hello{Proto: proto.Version, App: c.app, PeerID: "Z"}))
		_, data, err := ws.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		env, _ := proto.Decode(data)
		var r proto.Reject
		json.Unmarshal(env.Body, &r)
		if got := env.Type == proto.TReject; got != c.reject || (got && !strings.Contains(r.Message, "0.9.19")) {
			t.Fatalf("%s : reçu %s %q", c.app, env.Type, r.Message)
		}
		ws.CloseNow()
	}
}

// Un compagnon refusé pour une autre version s'arrête au lieu de réessayer en boucle.
func TestRunStopsOnFinalReject(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, _ := journal.Open("")
	h := hub.New("host", hj, quiet)
	h.App = "coop/0.9.20"
	addr, _ := h.Listen(ctx, "127.0.0.1:0")
	j, _ := journal.Open("")
	var rejects atomic.Int32
	c := &Client{URL: "ws://" + addr + "/ws", Journal: j, Log: quiet, Hello: proto.Hello{App: "coop/0.9.19", PeerID: "Z", Name: "Z"}}
	c.CB.OnReject = func(proto.Reject) { rejects.Add(1) }
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("Run réessaie encore après un refus de version")
	}
	if rejects.Load() != 1 {
		t.Fatalf("%d refus", rejects.Load())
	}
}

// Deux joueurs avec le même peer_id.txt (dossier copié) : le second est refusé avec la marche à suivre
// et s'arrête, le premier reste connecté ; le même joueur qui revient remplace toujours son ancienne
// connexion.
func TestSameIdentityIsRejected(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	quiet := log.New(io.Discard, "", 0)
	hj, _ := journal.Open("")
	addr, _ := hub.New("host", hj, quiet).Listen(ctx, "127.0.0.1:0")
	hello := func(name string) (*websocket.Conn, proto.Envelope) {
		ws, _, err := websocket.Dial(ctx, "ws://"+addr+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		ws.Write(ctx, websocket.MessageText, proto.MustEncode(proto.THello, "Z", proto.Hello{Proto: proto.Version, PeerID: "Z", Name: name}))
		_, data, err := ws.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		env, _ := proto.Decode(data)
		return ws, env
	}
	a, env := hello("Lea")
	defer a.CloseNow()
	if env.Type != proto.TWelcome {
		t.Fatalf("premier joueur : %s", env.Type)
	}
	go func() { // comme un vrai compagnon : lit, donc répond à la fermeture à la reconnexion
		for {
			if _, _, err := a.Read(ctx); err != nil {
				return
			}
		}
	}()
	b, env := hello("Nono")
	b.CloseNow()
	var r proto.Reject
	json.Unmarshal(env.Body, &r)
	if env.Type != proto.TReject || r.Code != "same-id" || !strings.Contains(r.Message, "Lea") || !strings.Contains(r.Message, "peer_id.txt") {
		t.Fatalf("second joueur : %s %q", env.Type, r.Message)
	}
	if !(&RejectedError{r}).Final() {
		t.Fatal("le second réessaierait en boucle")
	}
	c, env := hello("Lea") // reconnexion de Léa
	defer c.CloseNow()
	if env.Type != proto.TWelcome {
		t.Fatalf("reconnexion : %s", env.Type)
	}
}
