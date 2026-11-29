// coop : compagnon du mod coop Pokémon X/Y.
//
//	coop                      menu interactif (double-clic)
//	coop host [options]       héberger : serveur + tunnel Cloudflare, affiche le lien à envoyer
//	coop join <lien>          rejoindre avec le lien reçu
//	coop bench [options]      mesurer la latence (local, tunnel, ou vers un hôte)
//	coop version
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/bench"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/peer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/tunnel"
)

var logger = log.New(os.Stderr, "", log.Ltime)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if len(os.Args) < 2 {
		interactive(ctx)
		return
	}
	var err error
	switch os.Args[1] {
	case "host":
		err = cmdHost(ctx, os.Args[2:])
	case "join":
		err = cmdJoin(ctx, os.Args[2:])
	case "bench":
		err = cmdBench(ctx, os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("coop %s (protocole %d, %s/%s)\n", app.AppVersion, proto.Version, runtime.GOOS, runtime.GOARCH)
	default:
		fmt.Println("Commandes : host, join <lien>, bench, version. Sans argument : menu.")
		os.Exit(2)
	}
	if err != nil {
		logger.Printf("erreur : %v", err)
		os.Exit(1)
	}
}

func defaultName() string {
	if n, err := os.Hostname(); err == nil {
		return strings.Split(n, ".")[0]
	}
	return "Joueur"
}

func withDuration(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d > 0 {
		return context.WithTimeout(ctx, d)
	}
	return context.WithCancel(ctx)
}

func cmdHost(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("host", flag.ExitOnError)
	name := fs.String("name", defaultName(), "votre nom affiché chez l'ami")
	port := fs.Int("port", 47800, "port local du serveur")
	direct := fs.Bool("direct", false, "pas de tunnel : écoute sur toutes les interfaces (Tailscale, ZeroTier, réseau local)")
	linkFile := fs.String("link-file", "", "écrire le lien public dans ce fichier (tests automatiques)")
	noBridge := fs.Bool("no-bridge", false, "ne pas attendre le plugin (tests sans jeu)")
	pluginAddr := fs.String("plugin-addr", "127.0.0.1:47810", "adresse locale où le plugin se connecte")
	dur := fs.Duration("duration", 0, "s'arrêter après cette durée (tests)")
	fs.Parse(args)
	ctx, cancel := withDuration(ctx, *dur)
	defer cancel()

	hj, err := journal.Open(filepath.Join(app.DataDir(), "hub-journal.jsonl"))
	if err != nil {
		return err
	}
	defer hj.Close()
	h := hub.New(app.PeerID(), hj, logger)
	listen := fmt.Sprintf("127.0.0.1:%d", *port)
	if *direct {
		listen = fmt.Sprintf("0.0.0.0:%d", *port)
	}
	addr, err := h.Listen(ctx, listen)
	if err != nil {
		return fmt.Errorf("impossible d'ouvrir le port %d : %w", *port, err)
	}
	logger.Printf("serveur prêt sur %s", addr)

	link := ""
	if *direct {
		link = fmt.Sprintf("<votre adresse Tailscale/ZeroTier>:%d", *port)
		logger.Printf("mode direct : donnez à l'ami votre adresse IP Tailscale ou ZeroTier suivie de :%d", *port)
	} else {
		logger.Printf("ouverture du tunnel Cloudflare...")
		t, err := tunnel.Start(ctx, logger, "http://"+addr)
		if err != nil {
			return fmt.Errorf("tunnel : %w (essayez « coop host --direct » avec Tailscale)", err)
		}
		defer t.Close()
		if err := tunnel.WaitReachable(ctx, t.URL, 90*time.Second); err != nil {
			logger.Printf("attention : %v", err)
		}
		link = t.URL
		fmt.Printf("\n  ===> Lien à envoyer à votre ami :  %s\n\n", link)
	}
	if *linkFile != "" {
		os.WriteFile(*linkFile, []byte(link+"\n"), 0o644)
	}
	// L'hôte joue aussi : il se connecte à son propre serveur, en local.
	p := &app.Player{Name: *name, URL: fmt.Sprintf("ws://127.0.0.1:%d/ws", *port), UseBridge: !*noBridge, BridgeAddr: *pluginAddr, Log: logger}
	logger.Printf("tapez un message + Entrée pour discuter avec l'ami ; Ctrl+C pour quitter")
	return p.Run(ctx)
}

func cmdJoin(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("join", flag.ExitOnError)
	name := fs.String("name", defaultName(), "votre nom affiché chez l'ami")
	noBridge := fs.Bool("no-bridge", false, "ne pas attendre le plugin (tests sans jeu)")
	pluginAddr := fs.String("plugin-addr", "127.0.0.1:47810", "adresse locale où le plugin se connecte")
	dur := fs.Duration("duration", 0, "s'arrêter après cette durée (tests)")
	fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage : coop join <lien reçu de l'hôte>")
	}
	url, err := peer.NormalizeURL(fs.Arg(0))
	if err != nil {
		return err
	}
	ctx, cancel := withDuration(ctx, *dur)
	defer cancel()
	logger.Printf("connexion à %s", url)
	p := &app.Player{Name: *name, URL: url, UseBridge: !*noBridge, BridgeAddr: *pluginAddr, Log: logger}
	logger.Printf("tapez un message + Entrée pour discuter avec l'ami ; Ctrl+C pour quitter")
	return p.Run(ctx)
}

func cmdBench(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	useTunnel := fs.Bool("tunnel", false, "passer par un vrai tunnel Cloudflare rapide")
	join := fs.String("join", "", "mesurer vers un hôte distant (lien)")
	dur := fs.Duration("duration", 60*time.Second, "durée de la mesure")
	rate := fs.Int("rate", 20, "états envoyés par seconde")
	out := fs.String("json", "", "écrire le rapport JSON dans ce fichier")
	fs.Parse(args)
	logger.Printf("mesure pendant %s...", *dur)
	rep, err := bench.Run(ctx, bench.Options{Tunnel: *useTunnel, JoinURL: *join, Duration: *dur, Rate: *rate,
		OS: runtime.GOOS + "/" + runtime.GOARCH, Progress: os.Stdout}, logger)
	if err != nil {
		return err
	}
	rep.Print(os.Stdout)
	if *out != "" {
		return rep.WriteJSON(*out)
	}
	return nil
}

func interactive(ctx context.Context) {
	in := bufio.NewReader(os.Stdin)
	ask := func(q string) string {
		fmt.Print(q)
		s, err := in.ReadString('\n')
		if err == io.EOF {
			os.Exit(0)
		}
		return strings.TrimSpace(s)
	}
	fmt.Printf("Mod coop Pokémon X/Y — compagnon %s\n\n", app.AppVersion)
	fmt.Println("  1) Héberger la partie (je crée le lien)")
	fmt.Println("  2) Rejoindre une partie (j'ai reçu un lien)")
	fmt.Println("  3) Tester ma connexion (1 minute, via Cloudflare)")
	var err error
	switch ask("\nVotre choix : ") {
	case "1":
		name := ask("Votre nom : ")
		if name == "" {
			name = defaultName()
		}
		err = cmdHost(ctx, []string{"-name", name})
	case "2":
		link := ask("Collez le lien reçu : ")
		name := ask("Votre nom : ")
		if name == "" {
			name = defaultName()
		}
		err = cmdJoin(ctx, []string{"-name", name, link})
	case "3":
		err = cmdBench(ctx, []string{"-tunnel", "-duration", "60s"})
	}
	if err != nil {
		fmt.Println("Erreur :", err)
	}
	ask("\nAppuyez sur Entrée pour fermer.")
}
