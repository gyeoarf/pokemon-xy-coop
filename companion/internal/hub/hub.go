// Package hub : serveur embarqué dans le compagnon de l'hôte.
// Il accepte les joueurs en WebSocket sur /ws, relaie états et événements,
// répond aux pings, et garde sa propre copie du journal d'événements.
package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

const MaxPlayers = 4 // jusqu'à 4 joueurs (coop et Soul Link)

// ReadTimeout : sans rien recevoir d'un joueur pendant ce temps (il envoie un ping par seconde),
// sa connexion est tenue pour morte : Wi-Fi perdu, machine gelée, tunnel figé sans fermeture.
var ReadTimeout = 15 * time.Second

// aliveWindow : un joueur dont on a reçu quelque chose dans ce délai est bien vivant ; un second
// compagnon qui arrive avec la même identité (et un autre lancement) ne doit pas le chasser.
const aliveWindow = 3 * time.Second

type conn struct {
	ws       *websocket.Conn
	info     proto.PeerInfo
	instance string
	lastSeen atomic.Int64 // UnixNano du dernier message reçu
	out      chan []byte  // file d'envoi ; un état est jeté si la file est pleine
	done     chan struct{}
}

type Hub struct {
	// Extra : autres points d'entrée HTTP servis par le même serveur (ex. "/room" pour le salon Azahar).
	Extra      map[string]http.Handler
	HostPeerID string
	// App : version du compagnon de l'hôte (« coop/0.9.20 ») ; un joueur avec une autre version est
	// refusé (protocole commun mais randomiseur, plugin ou règles qui peuvent différer). Vide = pas de contrôle.
	App     string
	Journal *journal.Journal
	Log     *log.Logger

	mu    sync.Mutex
	conns map[string]*conn
}

func New(hostPeerID string, j *journal.Journal, logger *log.Logger) *Hub {
	return &Hub{HostPeerID: hostPeerID, Journal: j, Log: logger, conns: map[string]*conn{}}
}

func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "pokemon-xy-coop hub ok, proto %d\n", proto.Version)
	})
	mux.HandleFunc("/ws", h.serveWS)
	for path, handler := range h.Extra {
		mux.Handle(path, handler)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Serveur du mod coop Pokemon X/Y. Collez ce lien dans le compagnon (coop join).\n")
	})
	return mux
}

// Listen démarre le serveur HTTP sur addr (ex. 127.0.0.1:47800). Renvoie l'adresse réelle.
func (h *Hub) Listen(ctx context.Context, addr string) (string, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	srv := &http.Server{Handler: h.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		srv.Close()
		// Les WebSocket sont détournées du serveur HTTP : Close ne les ferme pas.
		h.mu.Lock()
		for _, c := range h.conns {
			c.ws.CloseNow() // sans attendre de réponse : on s'arrête
		}
		h.mu.Unlock()
	}()
	go srv.Serve(ln)
	return ln.Addr().String(), nil
}

func (h *Hub) peers() []proto.PeerInfo {
	var out []proto.PeerInfo
	for _, c := range h.conns {
		out = append(out, c.info)
	}
	return out
}

func (h *Hub) broadcast(msg []byte, except string, reliable bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, c := range h.conns {
		if id == except {
			continue
		}
		select {
		case c.out <- msg:
		default:
			if reliable {
				// File pleine sur un message fiable : on coupe, le client se resynchronisera.
				c.ws.Close(websocket.StatusPolicyViolation, "file d'envoi pleine")
			}
		}
	}
}

func (h *Hub) serveWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	ws.SetReadLimit(256 * 1024)
	ctx := r.Context()

	// 1) hello obligatoire en premier, sous 10 s
	hctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	_, data, err := ws.Read(hctx)
	cancel()
	if err != nil {
		ws.Close(websocket.StatusProtocolError, "hello attendu")
		return
	}
	env, err := proto.Decode(data)
	var hello proto.Hello
	if err == nil && env.Type == proto.THello {
		err = json.Unmarshal(env.Body, &hello)
	}
	if err != nil || env.Type != proto.THello || hello.PeerID == "" {
		ws.Close(websocket.StatusProtocolError, "hello invalide")
		return
	}
	if env.V != proto.Version || hello.Proto != proto.Version {
		msg := proto.MustEncode(proto.TReject, "", proto.Reject{Code: "version",
			Message: fmt.Sprintf("Versions différentes : hôte en protocole %d, vous en %d. Mettez les deux compagnons à jour.", proto.Version, hello.Proto)})
		ws.Write(ctx, websocket.MessageText, msg)
		ws.Close(websocket.StatusNormalClosure, "version")
		return
	}
	if h.App != "" && hello.App != h.App {
		msg := proto.MustEncode(proto.TReject, "", proto.Reject{Code: "app",
			Message: fmt.Sprintf("Pas la même version de Coop X/Y : l'hôte a %s, vous %s. Prenez tous les deux le même kit.", appVer(h.App), appVer(hello.App))})
		ws.Write(ctx, websocket.MessageText, msg)
		ws.Close(websocket.StatusNormalClosure, "version")
		h.Log.Printf("refusé : %s a la version %s (hôte %s)", hello.Name, appVer(hello.App), appVer(h.App))
		return
	}

	c := &conn{ws: ws, info: proto.PeerInfo{PeerID: hello.PeerID, Name: hello.Name, Game: hello.Game},
		instance: hello.Instance, out: make(chan []byte, 256), done: make(chan struct{})}
	c.lastSeen.Store(time.Now().UnixNano())

	h.mu.Lock()
	if old, ok := h.conns[hello.PeerID]; ok && old.info.Name != hello.Name {
		// Même identité, autre nom, l'ancien encore là : dossier du compagnon copié d'un joueur à l'autre.
		// Remplacer ferait reconnecter les deux en boucle ; le nouveau venu est refusé avec la marche à suivre.
		h.mu.Unlock()
		ws.Write(ctx, websocket.MessageText, proto.MustEncode(proto.TReject, "", proto.Reject{Code: "same-id",
			Message: fmt.Sprintf("%s a déjà la même identité que vous : votre dossier Coop X/Y a été copié depuis celui d'un autre joueur. Supprimez le fichier peer_id.txt de votre dossier Coop X/Y, puis relancez.", old.info.Name)}))
		ws.Close(websocket.StatusNormalClosure, "même identité")
		h.Log.Printf("refusé : %s a la même identité que %s (dossier copié)", hello.Name, old.info.Name)
		return
	}
	if old, ok := h.conns[hello.PeerID]; ok && old.instance != hello.Instance && hello.Instance != "" &&
		time.Since(time.Unix(0, old.lastSeen.Load())) < aliveWindow {
		// Même identité et même pseudo (le « Dresseur » par défaut), mais un autre compagnon alors que
		// l'ancien est bien vivant : dossier copié. Le remplacer ferait se chasser les deux en boucle.
		// Refus non définitif : si c'est en fait une relance rapide, l'ancienne connexion sera vite morte.
		h.mu.Unlock()
		ws.Write(ctx, websocket.MessageText, proto.MustEncode(proto.TReject, "", proto.Reject{Code: "same-id-busy",
			Message: fmt.Sprintf("Un autre joueur (%s) a déjà la même identité que vous : votre dossier Coop X/Y a été copié depuis le sien. Supprimez le fichier peer_id.txt de votre dossier Coop X/Y, changez de pseudo, puis relancez.", old.info.Name)}))
		ws.Close(websocket.StatusNormalClosure, "même identité")
		h.Log.Printf("refusé : un second %s avec la même identité (dossier copié ?)", hello.Name)
		return
	}
	if old, ok := h.conns[hello.PeerID]; ok {
		// Même joueur qui revient (reconnexion, ou relance après un plantage) : on remplace l'ancienne connexion.
		old.ws.Close(websocket.StatusNormalClosure, "remplacé par une nouvelle connexion")
		delete(h.conns, hello.PeerID)
	}
	if len(h.conns) >= MaxPlayers {
		h.mu.Unlock()
		ws.Write(ctx, websocket.MessageText, proto.MustEncode(proto.TReject, "", proto.Reject{Code: "full", Message: "Partie pleine."}))
		ws.Close(websocket.StatusNormalClosure, "plein")
		return
	}
	h.conns[hello.PeerID] = c
	peers := h.peers()
	h.mu.Unlock()
	h.Log.Printf("joueur connecté : %s (%s, jeu %s)", hello.Name, short(hello.PeerID), orUnknown(hello.Game))

	// Écrivain dédié
	go func() {
		defer close(c.done)
		for msg := range c.out {
			wctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := ws.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				ws.CloseNow() // la lecture s'arrête aussi : le joueur est vu parti et se reconnectera
				return
			}
		}
	}()
	// send : file d'envoi fiable, sans rester bloqué si l'écrivain s'est arrêté (connexion morte).
	send := func(b []byte) {
		select {
		case c.out <- b:
		case <-c.done:
		}
	}

	welcome := struct {
		proto.Welcome
		Known map[string]uint64 `json:"known"`
	}{proto.Welcome{Proto: proto.Version, Peers: peers, Host: h.HostPeerID}, h.Journal.Known()}
	send(proto.MustEncode(proto.TWelcome, "", welcome))
	// Resynchronisation : on renvoie au joueur ce qu'il n'a pas.
	for _, ev := range h.Journal.Missing(hello.Known) {
		send(proto.MustEncode(proto.TEvent, ev.Origin, ev))
	}
	h.broadcast(proto.MustEncode(proto.TPeerJoin, hello.PeerID, c.info), hello.PeerID, true)

	defer func() {
		h.mu.Lock()
		if h.conns[hello.PeerID] == c {
			delete(h.conns, hello.PeerID)
			h.mu.Unlock()
			h.broadcast(proto.MustEncode(proto.TPeerLeave, hello.PeerID, c.info), hello.PeerID, true)
			h.Log.Printf("joueur parti : %s", hello.Name)
		} else {
			h.mu.Unlock()
		}
		close(c.out)
		ws.CloseNow()
	}()

	for {
		rctx, rcancel := context.WithTimeout(ctx, ReadTimeout)
		_, data, err := ws.Read(rctx)
		timedOut := rctx.Err() == context.DeadlineExceeded
		rcancel()
		if err != nil {
			if ctx.Err() == nil && timedOut {
				h.Log.Printf("%s ne répond plus depuis %s : connexion fermée", hello.Name, ReadTimeout)
			}
			return
		}
		c.lastSeen.Store(time.Now().UnixNano())
		env, err := proto.Decode(data)
		if err != nil || env.V != proto.Version {
			continue
		}
		switch env.Type {
		case proto.TPing:
			var p proto.Ping
			json.Unmarshal(env.Body, &p)
			select {
			case c.out <- proto.MustEncode(proto.TPong, "", proto.Pong{T0: p.T0}):
			default:
			}
		case proto.TState:
			env.From = hello.PeerID
			b, _ := json.Marshal(env)
			h.broadcast(b, hello.PeerID, false)
		case proto.TEvent:
			var ev proto.Event
			if json.Unmarshal(env.Body, &ev) != nil || ev.Origin == "" {
				continue
			}
			if h.Journal.Add(ev) {
				h.broadcast(proto.MustEncode(proto.TEvent, ev.Origin, ev), hello.PeerID, true)
			}
		case proto.TSyncReq:
			var s proto.SyncReq
			json.Unmarshal(env.Body, &s)
			for _, ev := range h.Journal.Missing(s.Known) {
				send(proto.MustEncode(proto.TEvent, ev.Origin, ev))
			}
		default:
			// type inconnu : ignoré (compatibilité ascendante)
		}
	}
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func orUnknown(s string) string {
	if s == "" {
		return "pas encore lancé"
	}
	return s
}

// appVer : « coop/0.9.20 » -> « 0.9.20 » (« inconnue » si absent).
func appVer(a string) string {
	if a = strings.TrimPrefix(a, "coop/"); a == "" {
		return "inconnue"
	}
	return a
}
