// Package bridge : lien local avec le plugin 3GX qui tourne dans Azahar.
//
// Le plugin se connecte en TCP à 127.0.0.1:47810 (soc:U d'Azahar = sockets de l'ordinateur).
// Protocole texte, une commande par ligne, voir docs/PROTOCOLE.md.
package bridge

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
)

const DefaultAddr = "127.0.0.1:47810"

// PluginHello : informations envoyées par le plugin à la connexion.
type PluginHello struct {
	Version int
	TitleID uint64
	GameVer int
}

// Game renvoie "X", "Y" ou "" d'après l'identifiant du titre.
func (h PluginHello) Game() string {
	switch h.TitleID {
	case 0x0004000000055D00:
		return "X"
	case 0x0004000000055E00:
		return "Y"
	}
	return ""
}

type Bridge struct {
	Log          *log.Logger
	OnHello      func(h PluginHello)
	OnLine       func(cmd string, args []string) // commandes autres que HELLO/PING
	OnDisconnect func()

	mu    sync.Mutex
	conns map[net.Conn]bool // plusieurs clients locaux à la fois : le plugin 3GX (dessin) et le pilote RPC (position, fantôme)
}

func (b *Bridge) Listen(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("port du plugin %s occupé (un autre compagnon tourne ?) : %w", addr, err)
	}
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go b.serve(c)
		}
	}()
	return nil
}

// ListenLocal : comme Listen, sur un port libre de 127.0.0.1 ; renvoie l'adresse (pilote d'un ami en
// plus, à 3 ou 4 joueurs).
func (b *Bridge) ListenLocal(ctx context.Context) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go b.serve(c)
		}
	}()
	return ln.Addr().String(), nil
}

func (b *Bridge) Connected() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.conns) > 0
}

// Send envoie une ligne au plugin (ignoré si absent). Les sauts de ligne sont retirés.
// La police du plugin ne rend pas les accents : on les retire (é -> e, ç -> c…) pour tous les clients.
var asciiFold = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "î", "i", "ï", "i",
	"ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c", "ÿ", "y", "œ", "oe", "æ", "ae",
	"À", "A", "Â", "A", "É", "E", "È", "E", "Ê", "E", "Î", "I", "Ô", "O", "Ù", "U", "Û", "U", "Ç", "C",
	"á", "a", "í", "i", "ó", "o", "ú", "u", "ì", "i", "ò", "o", "ñ", "n", "Ñ", "N", "ß", "ss", "Ä", "A", "Ö", "O", "Ü", "U",
	"’", "'", "«", "\"", "»", "\"", "…", "...", "\u00a0", " ", "\u202f", " ")

// Fold renvoie la ligne sans accents (exportée pour les tests).
func Fold(line string) string { return asciiFold.Replace(line) }

func (b *Bridge) Send(line string) {
	line = Fold(line)
	line = strings.NewReplacer("\n", " ", "\r", " ").Replace(line)
	if len(line) > 200 {
		line = line[:200]
	}
	b.write(line)
}

// SendRaw envoie une ligne ASCII sans la replier ni la couper à 200 caractères (images en base64,
// lignes de 1000 caractères au plus : tampon de ligne du plugin).
func (b *Bridge) SendRaw(line string) {
	if len(line) > 1000 || strings.ContainsAny(line, "\r\n") {
		return
	}
	b.write(line)
}

func (b *Bridge) write(line string) {
	b.mu.Lock()
	cs := make([]net.Conn, 0, len(b.conns))
	for c := range b.conns {
		cs = append(cs, c)
	}
	b.mu.Unlock()
	for _, c := range cs { // chaque client ignore les commandes qui ne le concernent pas
		c.Write([]byte(line + "\n"))
	}
}

func (b *Bridge) serve(c net.Conn) {
	b.mu.Lock()
	if b.conns == nil {
		b.conns = map[net.Conn]bool{}
	}
	if len(b.conns) >= 4 { // garde-fou : jamais plus de quelques clients locaux
		b.mu.Unlock()
		c.Close()
		return
	}
	b.conns[c] = true
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.conns, c)
		last := len(b.conns) == 0
		b.mu.Unlock()
		c.Close()
		if last && b.OnDisconnect != nil {
			b.OnDisconnect()
		}
	}()

	sc := bufio.NewScanner(c)
	lines := 0
	defer func() {
		if os.Getenv("COOP_DEBUG_BRIDGE") != "" {
			b.Log.Printf("plugin déconnecté après %d lignes (erreur : %v)", lines, sc.Err())
		}
	}()
	for sc.Scan() {
		lines++
		if os.Getenv("COOP_DEBUG_BRIDGE") != "" {
			b.Log.Printf("plugin -> %q", sc.Text())
		}
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		cmd, args := fields[0], fields[1:]
		switch cmd {
		case "PING":
			if len(args) > 0 {
				c.Write([]byte("PONG " + args[0] + "\n"))
			}
		case "HELLO":
			var h PluginHello
			if len(args) >= 3 {
				h.Version, _ = strconv.Atoi(args[0])
				h.TitleID, _ = strconv.ParseUint(args[1], 16, 64)
				h.GameVer, _ = strconv.Atoi(args[2])
			}
			b.Log.Printf("plugin connecté : protocole %d, titre %016X (%s), version %d", h.Version, h.TitleID, orQ(h.Game()), h.GameVer)
			if b.OnHello != nil {
				b.OnHello(h)
			}
		default:
			if b.OnLine != nil {
				b.OnLine(cmd, args)
			}
		}
	}
}

func orQ(s string) string {
	if s == "" {
		return "jeu inconnu"
	}
	return "Pokémon " + s
}
