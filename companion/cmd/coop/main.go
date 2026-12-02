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
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azsetup"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/trace"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/app"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/battlemodel"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/bench"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/peer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/pilot"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/roomrelay"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/tunnel"
)

// logOut : sortie des journaux de coop (lue par la fenêtre), copiée dans les traces (rapports de gel).
var logOut io.Writer = io.MultiWriter(os.Stderr, trace.Log)

var logger = log.New(logOut, "", log.Ltime)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// Traces détaillées et rapports de gel (COOP_TRACE=0 les coupe) : dossier « rapports » des données.
	if err := trace.Open(filepath.Join(app.DataDir(), "rapports")); err != nil {
		logger.Printf("traces indisponibles : %v", err)
	}
	log.SetOutput(logOut)
	trace.Printf("coop %s lancé : %s", app.AppVersion, strings.Join(os.Args[1:], " "))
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
	case "lieux":
		err = cmdPlaceNames(os.Args[2:])
	case "installer":
		err = cmdInstall(os.Args[2:])
	case "verifier-jeu":
		err = cmdCheckGame(os.Args[2:])
	case "randomiser":
		err = cmdRandom(os.Args[2:])
	case "suiveurs":
		err = cmdFollowers(os.Args[2:])
	case "faux-azahar":
		err = cmdFakeAzahar(ctx, os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("coop %s (protocole %d, %s/%s)\n", app.AppVersion, proto.Version, runtime.GOOS, runtime.GOARCH)
	default:
		fmt.Println("Commandes : host, join <lien>, bench, lieux <jeu.3ds>, installer, verifier-jeu <jeu.3ds>, randomiser [<graine>|retirer], suiveurs [preparer|retirer], version. Sans argument : menu.")
		os.Exit(2)
	}
	if err != nil {
		logger.Printf("erreur : %v", err)
		os.Exit(1)
	}
}

// defaultName : pseudo quand le joueur n'en donne pas. Jamais le nom de l'ordinateur (vu chez un
// ami le 02/12 : « DESKTOP-A7RN5MM » au-dessus du personnage).
func defaultName() string { return "Dresseur" }

// askName : pseudo libre, choisi par le joueur (ce n'est pas un identifiant imposé).
func askName(ask func(string) string) string {
	def := defaultName()
	name := ask(fmt.Sprintf("Votre pseudo, tel que votre ami le verra (au choix) [%s] : ", def))
	if name == "" {
		name = def
	}
	return name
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
	slBlock := fs.Bool("soullink-bloquer", os.Getenv("COOP_SOULLINK_BLOQUER") != "0", "Soul Link : met à 0 PV les Pokémon d'un lien rompu (seulement quand vous marchez, jamais en combat, jamais le dernier Pokémon valide) ; -soullink-bloquer=false ou COOP_SOULLINK_BLOQUER=0 pour ne pas le faire")
	pluginAddr := fs.String("plugin-addr", "127.0.0.1:47810", "adresse locale où le plugin se connecte")
	dur := fs.Duration("duration", 0, "s'arrêter après cette durée (tests)")
	salon := fs.String("salon", fmt.Sprintf("127.0.0.1:%d", roomrelay.DefaultPort), "salon Azahar de l'hôte (Multiplayer > Create Room, type Unlisted) relayé vers l'ami pour les échanges et combats ; vide = désactivé")
	pf := pilotFlags(fs)
	fs.Parse(args)
	if !*noBridge {
		ensurePlaceNames(isTerminal(os.Stdin))
	}
	ctx, cancel := withDuration(ctx, *dur)
	defer cancel()

	hj, err := journal.Open(filepath.Join(app.DataDir(), "hub-journal.jsonl"))
	if err != nil {
		return err
	}
	defer hj.Close()
	h := hub.New(app.PeerID(), hj, logger)
	h.App = "coop/" + app.AppVersion
	if *salon != "" {
		h.Extra = map[string]http.Handler{"/room": roomrelay.HostHandler(*salon, logger)}
	}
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
	p := &app.Player{Name: *name, URL: fmt.Sprintf("ws://127.0.0.1:%d/ws", *port), UseBridge: !*noBridge, BridgeAddr: *pluginAddr, Log: logger, SoulBlock: *slBlock, QuitOnEOF: os.Getenv("COOP_FENETRE") == "1", Window: os.Getenv("COOP_FENETRE") == "1"}
	if !*noBridge {
		attachGameImages(p)
	}
	attachRandomizer(p)
	p.ExtraPilot = pf.start(ctx, !*noBridge, *pluginAddr)
	if *slBlock {
		logger.Printf("Soul Link : blocage activé pendant un run (Pokémon d'un lien rompu mis à 0 PV quand vous marchez ; COOP_SOULLINK_BLOQUER=0 pour l'arrêter). Gardez une copie de votre sauvegarde.")
	}
	if *salon != "" {
		logger.Printf("échanges et combats : dans Azahar, Multiplayer > Create Room (port %s, type Unlisted), puis l'ami se connecte de son côté", portOf(*salon))
	}
	logger.Printf("tapez un message + Entrée pour discuter avec l'ami ; Ctrl+C pour quitter")
	return p.Run(ctx)
}

func portOf(addr string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		return p
	}
	return addr
}

func cmdJoin(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("join", flag.ExitOnError)
	name := fs.String("name", defaultName(), "votre nom affiché chez l'ami")
	noBridge := fs.Bool("no-bridge", false, "ne pas attendre le plugin (tests sans jeu)")
	slBlock := fs.Bool("soullink-bloquer", os.Getenv("COOP_SOULLINK_BLOQUER") != "0", "Soul Link : met à 0 PV les Pokémon d'un lien rompu (seulement quand vous marchez, jamais en combat, jamais le dernier Pokémon valide) ; -soullink-bloquer=false ou COOP_SOULLINK_BLOQUER=0 pour ne pas le faire")
	pluginAddr := fs.String("plugin-addr", "127.0.0.1:47810", "adresse locale où le plugin se connecte")
	dur := fs.Duration("duration", 0, "s'arrêter après cette durée (tests)")
	salon := fs.String("salon", fmt.Sprintf("127.0.0.1:%d", roomrelay.DefaultPort), "adresse locale où votre Azahar rejoint le salon de l'hôte (Direct Connect) ; vide = désactivé")
	pf := pilotFlags(fs)
	fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage : coop join <lien reçu de l'hôte>")
	}
	if !*noBridge {
		ensurePlaceNames(isTerminal(os.Stdin))
	}
	url, err := peer.NormalizeURL(fs.Arg(0))
	if err != nil {
		return err
	}
	ctx, cancel := withDuration(ctx, *dur)
	defer cancel()
	logger.Printf("connexion à %s", url)
	p := &app.Player{Guest: true, Name: *name, URL: url, UseBridge: !*noBridge, BridgeAddr: *pluginAddr, Log: logger, SoulBlock: *slBlock, QuitOnEOF: os.Getenv("COOP_FENETRE") == "1", Window: os.Getenv("COOP_FENETRE") == "1"}
	if !*noBridge {
		attachGameImages(p)
	}
	attachRandomizer(p)
	p.ExtraPilot = pf.start(ctx, !*noBridge, *pluginAddr)
	if *slBlock {
		logger.Printf("Soul Link : blocage activé pendant un run (Pokémon d'un lien rompu mis à 0 PV quand vous marchez ; COOP_SOULLINK_BLOQUER=0 pour l'arrêter). Gardez une copie de votre sauvegarde.")
	}
	if *salon != "" {
		g := &roomrelay.Guest{URL: strings.TrimSuffix(url, "/ws") + "/room", Listen: *salon, Log: logger}
		go func() {
			if err := g.Run(ctx); err != nil && ctx.Err() == nil {
				logger.Printf("salon : relais local indisponible (%v)", err)
			}
		}()
		h, pt, _ := net.SplitHostPort(*salon)
		logger.Printf("échanges et combats : dans Azahar, Multiplayer > Direct Connect to Room, adresse %s, port %s, un pseudo de 4 à 20 caractères (différent de l'ami)", h, pt)
	}
	logger.Printf("tapez un message + Entrée pour discuter avec l'ami ; Ctrl+C pour quitter")
	return p.Run(ctx)
}

// Pilote RPC intégré : lit la position du joueur dans Azahar et y fait jouer l'ami (internal/pilot).
type pilotOpts struct {
	on   *bool
	rpc  *string
	slot *string
}

func pilotFlags(fs *flag.FlagSet) pilotOpts {
	return pilotOpts{
		on:   fs.Bool("pilote", true, "lire et piloter le jeu par le serveur RPC d'Azahar (désactiver si le plugin 3GX s'en charge)"),
		rpc:  fs.String("rpc", "127.0.0.1:45987", "serveur RPC d'Azahar"),
		slot: fs.String("fantome", "cree", "personnage de l'ami : cree (créé par le jeu), auto (emprunte un PNJ), aucun, ou numéro d'emplacement"),
	}
}

// start lance le pilote principal. À 3 ou 4 joueurs, la fonction renvoyée lance le pilote d'un ami en
// plus (mêmes réglages, une fois ceux du principal prêts) ; nil si le pilote est coupé. Vu marcher à 3
// et 4 sur le Mac le 02/12 ; COOP_PLUSIEURS_AMIS=0 n'affiche que le premier ami (secours).
func (o pilotOpts) start(ctx context.Context, bridge bool, link string) func(context.Context, int, string) {
	if !*o.on || !bridge {
		return nil
	}
	lg := log.New(logOut, "[jeu] ", log.Ltime)
	ready := make(chan pilot.Options)
	var shared pilot.Options
	extra := func(ctx context.Context, k int, link string) {
		select {
		case <-ready:
		case <-ctx.Done():
			return
		}
		po := shared
		po.Link, po.Friend = link, k
		po.Log = log.New(logOut, fmt.Sprintf("[jeu, ami %d] ", k+1), log.Ltime)
		if err := pilot.Run(ctx, po); err != nil && ctx.Err() == nil {
			po.Log.Printf("pilote arrêté : %v", err)
		}
	}
	go func() {
		// Vrai personnage d'un ami de l'autre sexe : actif par défaut depuis 0.9.7 (vérifié dans X et Y,
		// sauvegarde et changement de carte compris). COOP_AUTRE_SEXE=0 le coupe (double du joueur local).
		autre := os.Getenv("COOP_AUTRE_SEXE") != "0"
		if !autre {
			lg.Printf("ami de l'autre sexe affiché avec votre personnage (COOP_AUTRE_SEXE=0)")
		}
		// Pokémon qui suit : actif par défaut (COOP_SUIVEUR=0 le coupe) ; modèles lus dans le jeu du joueur.
		var models map[uint16][]byte
		var forms map[uint32]uint16
		var costs map[uint16]int
		budget := 0
		if os.Getenv("COOP_SUIVEUR") != "0" {
			var err error
			if models, err = fieldModels(); err != nil {
				lg.Printf("Pokémon qui suit indisponible : %v", err)
			} else if !battlemodel.Enabled() {
				// Modèles convertis coupés (COOP_SUIVEURS_CONVERTIS=0).
			} else if forms, costs, err = convertedFollowers(models); err != nil {
				lg.Printf("Pokémon qui suit : %v", err)
			} else if forms == nil {
				lg.Printf("Pokémon qui suit : seulement les ~20 espèces qui ont un modèle de carte (préparez les autres dans la fenêtre Coop)")
			} else {
				if v, err := strconv.Atoi(os.Getenv("COOP_SUIVEUR_BUDGET_KO")); err == nil && v > 0 {
					budget = v << 10
				}
				lg.Printf("Pokémon qui suit : %d formes converties prêtes", len(forms))
			}
		}
		po := pilot.Options{RPCAddr: *o.rpc, Link: link, GhostMode: *o.slot, OppositeSex: autre, FieldModels: models, FollowerForms: forms, FollowerCost: costs, FollowerBudget: budget, FollowerRelease: os.Getenv("COOP_SUIVEUR_LIBERER") == "1", Log: lg}
		shared = po
		close(ready)
		pilot.AzaharRunning = azsetup.Running
		go pilot.WatchFreeze(ctx, *o.rpc, lg)
		if err := pilot.Run(ctx, po); err != nil && ctx.Err() == nil {
			lg.Printf("pilote arrêté : %v", err)
		}
	}()
	if os.Getenv("COOP_PLUSIEURS_AMIS") == "0" {
		return nil
	}
	return extra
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
	if setupAzahar(ask) {
		fmt.Println("Azahar est prêt. Lancez-y Pokémon X ou Y 1.0 et chargez votre partie (avant ou après).")
	} else {
		fmt.Println("Avant de jouer : dans Azahar, « Enable RPC server » coché (Emulation > Configure > Debug).")
	}
	fmt.Println()
	fmt.Println("  1) Héberger la partie (je crée le lien)")
	fmt.Println("  2) Rejoindre une partie (j'ai reçu un lien)")
	fmt.Println("  3) Tester ma connexion (1 minute, via Cloudflare)")
	fmt.Println("  4) Héberger, ancien mode du fantôme (PNJ de la carte emprunté)")
	fmt.Println("  5) Rejoindre, ancien mode du fantôme (PNJ de la carte emprunté)")
	var err error
	choice := ask("\nVotre choix : ")
	mode := "cree"
	if choice == "4" || choice == "5" {
		mode = "auto"
	}
	switch choice {
	case "1", "4":
		askPlaceNames(ask)
		name := askName(ask)
		err = cmdHost(ctx, []string{"-name", name, "-fantome", mode})
	case "2", "5":
		askPlaceNames(ask)
		link := ask("Collez le lien reçu (celui que l'organisateur vous a envoyé) : ")
		name := askName(ask)
		err = cmdJoin(ctx, []string{"-name", name, "-fantome", mode, link})
	case "3":
		err = cmdBench(ctx, []string{"-tunnel", "-duration", "60s"})
	}
	if err != nil {
		fmt.Println("Erreur :", err)
	}
	ask("\nAppuyez sur Entrée pour fermer.")
}

// faux-azahar : simule Azahar et le jeu (serveur RPC + mémoire de X/Y 1.0) pour tester la chaîne
// complète sans le jeu, y compris entre deux machines. Le joueur simulé tourne autour de -centre.
// Avec -ami-centre, vérifie à la fin que le fantôme a suivi l'ami (qui tourne autour de ce point).
func cmdFakeAzahar(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("faux-azahar", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:45987", "adresse du faux serveur RPC")
	cx := fs.Float64("centre", 200, "centre (x) du cercle parcouru par le joueur simulé")
	fx := fs.Float64("ami-centre", math.NaN(), "centre (x) du cercle de l'ami, pour vérifier le fantôme")
	dur := fs.Duration("duree", 0, "durée (0 = sans fin)")
	noGate := fs.Bool("sans-porte", false, "simuler un jeu sans porte d'appel (repli sur le PNJ emprunté)")
	fs.Parse(args)
	ctx, cancel := withDuration(ctx, *dur)
	defer cancel()
	f := &azrpc.Fake{Zone: 7, Center: [3]float32{float32(*cx), 0, 300}, NoGate: *noGate}
	if !*noGate {
		f.NPCModel = 0x30 // seul le modèle du joueur est chargé : créer avec un autre fige le jeu
	}
	a, err := azrpc.StartFake(*addr, f)
	if err != nil {
		return err
	}
	defer f.Close()
	logger.Printf("faux Azahar sur %s (joueur simulé autour de x=%.0f)", a, *cx)
	var samples, onCircle, writes int
	minA, maxA := math.Inf(1), math.Inf(-1)
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			if math.IsNaN(*fx) {
				return nil
			}
			if f.Frozen() {
				return fmt.Errorf("jeu simulé figé : personnage créé avec un modèle non chargé sur la carte")
			}
			created, anims := f.Created()
			logger.Printf("bilan : %d écritures du fantôme, %d/%d relevés sur le cercle de l'ami, angle parcouru %.0f°, créé par le jeu %v, animations %v",
				writes, onCircle, samples, (maxA-minA)*180/math.Pi, created, anims)
			if writes < 100 || samples == 0 || onCircle*10 < samples*8 || maxA-minA < math.Pi/2 {
				return fmt.Errorf("le fantôme n'a pas suivi l'ami")
			}
			if created == *noGate || (created && anims[4] == 0) {
				return fmt.Errorf("mode du fantôme inattendu (créé %v, animations %v)", created, anims)
			}
			logger.Printf("OK : le fantôme a suivi l'ami")
			return nil
		case <-tk.C:
			g, w := f.Ghost()
			writes = w
			if math.IsNaN(*fx) || w == 0 || g[1] < -1000 { // fantôme rangé sous le sol : ami absent
				continue
			}
			samples++
			dx, dz := float64(g[0])-*fx, float64(g[2])-300
			r := math.Hypot(dx, dz)
			if math.Abs(r-float64(f.Radius)) < 3 {
				onCircle++
				ang := math.Atan2(dz, dx)
				minA, maxA = math.Min(minA, ang), math.Max(maxA, ang)
			}
			logger.Printf("fantôme en (%.1f, %.1f), à %.1f du centre de l'ami, %d écritures", g[0], g[2], r, w)
		}
	}
}
