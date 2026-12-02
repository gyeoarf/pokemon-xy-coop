// Package peer : client WebSocket d'un joueur, avec reconnexion automatique.
package peer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/netx"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// ReadTimeout : sans rien recevoir de l'hôte pendant ce temps (il répond à un ping par seconde),
// la connexion est tenue pour morte et on se reconnecte. Sans ça, un Wi-Fi perdu ou un tunnel
// figé sans fermeture laisse le joueur « connecté » à une partie qui ne lui parle plus.
var ReadTimeout = 10 * time.Second

// Callbacks : tout est optionnel. Appelés depuis le fil de lecture.
type Callbacks struct {
	OnConnected    func(w proto.Welcome)
	OnDisconnected func(err error)
	OnPeerJoin     func(p proto.PeerInfo)
	OnPeerLeave    func(p proto.PeerInfo)
	OnState        func(from string, s proto.State)
	OnEvent        func(ev proto.Event) // seulement les nouveaux (pas les doublons)
	OnRTT          func(rtt time.Duration)
	OnReject       func(r proto.Reject)
}

type Client struct {
	URL     string
	Hello   proto.Hello
	Journal *journal.Journal
	CB      Callbacks
	Log     *log.Logger

	mu         sync.Mutex
	helloMu    sync.Mutex // Hello.Game/GameVer changent quand le plugin se connecte (SetGame)
	ws         *websocket.Conn
	connected  atomic.Bool
	stateSeq   atomic.Uint32
	stopped    atomic.Bool
	Reconnects atomic.Int64
	instance   string // tiré au premier Run : distingue une reconnexion d'un second compagnon à la même identité
}

// NormalizeURL accepte un lien trycloudflare collé tel quel (https://xxx.trycloudflare.com),
// une adresse directe (100.64.1.2:47800, ws://...) et renvoie l'URL WebSocket /ws.
func NormalizeURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("lien vide")
	}
	if !strings.Contains(s, "://") {
		if strings.Contains(s, "trycloudflare.com") {
			s = "https://" + s
		} else {
			s = "ws://" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	case "ws", "wss":
	default:
		return "", fmt.Errorf("schéma inconnu : %s", u.Scheme)
	}
	if u.Scheme == "ws" && u.Port() == "" {
		u.Host += ":47800"
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/ws"
	}
	return u.String(), nil
}

func (c *Client) Connected() bool { return c.connected.Load() }

func (c *Client) send(ctx context.Context, msg []byte) error {
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()
	if ws == nil {
		return fmt.Errorf("non connecté")
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return ws.Write(wctx, websocket.MessageText, msg)
}

// SendState envoie un état (non fiable : perdu si non connecté).
func (c *Client) SendState(s proto.State) {
	if !c.Connected() {
		return
	}
	s.Seq = c.stateSeq.Add(1)
	c.send(context.Background(), proto.MustEncode(proto.TState, c.Hello.PeerID, s))
}

// SetGame : jeu du joueur (annoncé par le plugin), pris en compte à la prochaine (re)connexion.
func (c *Client) SetGame(game string, ver int) {
	c.helloMu.Lock()
	c.Hello.Game, c.Hello.GameVer = game, ver
	c.helloMu.Unlock()
}

// Emit crée un événement fiable : journalisé tout de suite, envoyé si connecté,
// sinon renvoyé automatiquement à la prochaine connexion (via la resynchronisation).
func (c *Client) Emit(kind string, data any) proto.Event {
	raw, _ := json.Marshal(data)
	ev := proto.Event{Origin: c.Hello.PeerID, N: c.Journal.Next(c.Hello.PeerID), Kind: kind,
		At: time.Now().UnixMilli(), Data: raw}
	c.Journal.Add(ev)
	if c.Connected() {
		c.send(context.Background(), proto.MustEncode(proto.TEvent, c.Hello.PeerID, ev))
	}
	return ev
}

// errSilent : l'hôte ne répond plus (connexion ouverte mais muette).
var errSilent = errors.New("l'hôte ne répond plus")

// RejectedError : l'hôte a refusé la connexion.
type RejectedError struct{ proto.Reject }

func (e *RejectedError) Error() string { return "refusé : " + e.Message }

// Final : refus qui ne changera pas en réessayant (versions différentes, identité déjà prise).
func (e *RejectedError) Final() bool {
	return e.Code == "version" || e.Code == "app" || e.Code == "same-id"
}

// Run se connecte et se reconnecte jusqu'à l'annulation de ctx, ou jusqu'à un refus définitif de l'hôte
// (versions différentes : réessayer ne changerait rien).
func (c *Client) Run(ctx context.Context) {
	if c.instance == "" {
		b := make([]byte, 8)
		rand.Read(b)
		c.instance = hex.EncodeToString(b)
	}
	backoff := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := c.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if c.CB.OnDisconnected != nil {
			c.CB.OnDisconnected(err)
		}
		var rej *RejectedError
		if errors.As(err, &rej) && rej.Final() {
			return
		}
		if time.Since(start) > 30*time.Second {
			backoff = time.Second
		}
		c.Reconnects.Add(1)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 10*time.Second {
			backoff *= 2
		}
	}
}

func (c *Client) session(ctx context.Context) error {
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	ws, _, err := websocket.Dial(dctx, c.URL, &websocket.DialOptions{HTTPClient: netx.HTTPClient(0)})
	cancel()
	if err != nil {
		return err
	}
	ws.SetReadLimit(1024 * 1024)
	defer ws.CloseNow()

	c.helloMu.Lock()
	hello := c.Hello
	c.helloMu.Unlock()
	hello.Proto = proto.Version
	hello.Instance = c.instance
	hello.Known = c.Journal.Known()
	wctx, wcancel := context.WithTimeout(ctx, 10*time.Second)
	err = ws.Write(wctx, websocket.MessageText, proto.MustEncode(proto.THello, hello.PeerID, hello))
	wcancel()
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.ws = ws
	c.mu.Unlock()
	defer func() {
		c.connected.Store(false)
		c.mu.Lock()
		c.ws = nil
		c.mu.Unlock()
	}()

	sctx, scancel := context.WithCancel(ctx)
	defer scancel()

	for {
		rctx, rcancel := context.WithTimeout(sctx, ReadTimeout)
		_, data, err := ws.Read(rctx)
		timedOut := rctx.Err() == context.DeadlineExceeded
		rcancel()
		if err != nil {
			if ctx.Err() == nil && timedOut {
				return errSilent
			}
			return err
		}
		env, err := proto.Decode(data)
		if err != nil || env.V != proto.Version {
			continue
		}
		switch env.Type {
		case proto.TWelcome:
			var w struct {
				proto.Welcome
				Known map[string]uint64 `json:"known"`
			}
			json.Unmarshal(env.Body, &w)
			c.connected.Store(true)
			// Ce que l'hôte n'a pas (joué hors ligne) : on le renvoie.
			for _, ev := range c.Journal.Missing(w.Known) {
				c.send(ctx, proto.MustEncode(proto.TEvent, ev.Origin, ev))
			}
			go c.pingLoop(sctx)
			if c.CB.OnConnected != nil {
				c.CB.OnConnected(w.Welcome)
			}
		case proto.TReject:
			var r proto.Reject
			json.Unmarshal(env.Body, &r)
			if c.CB.OnReject != nil {
				c.CB.OnReject(r)
			}
			return &RejectedError{r}
		case proto.TPong:
			var p proto.Pong
			json.Unmarshal(env.Body, &p)
			if c.CB.OnRTT != nil && p.T0 != 0 {
				c.CB.OnRTT(time.Duration(time.Now().UnixNano() - p.T0))
			}
		case proto.TPeerJoin, proto.TPeerLeave:
			var p proto.PeerInfo
			json.Unmarshal(env.Body, &p)
			if env.Type == proto.TPeerJoin && c.CB.OnPeerJoin != nil {
				c.CB.OnPeerJoin(p)
			}
			if env.Type == proto.TPeerLeave && c.CB.OnPeerLeave != nil {
				c.CB.OnPeerLeave(p)
			}
		case proto.TState:
			var s proto.State
			if json.Unmarshal(env.Body, &s) == nil && c.CB.OnState != nil {
				c.CB.OnState(env.From, s)
			}
		case proto.TEvent:
			var ev proto.Event
			if json.Unmarshal(env.Body, &ev) == nil && ev.Origin != "" && c.Journal.Add(ev) && c.CB.OnEvent != nil {
				c.CB.OnEvent(ev)
			}
		}
	}
}

func (c *Client) pingLoop(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if c.send(ctx, proto.MustEncode(proto.TPing, c.Hello.PeerID, proto.Ping{T0: time.Now().UnixNano()})) != nil {
				return
			}
		}
	}
}
