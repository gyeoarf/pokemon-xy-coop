// rpcpilot : pilote RPC seul (voir internal/pilot). « coop host » et « coop join » le lancent
// déjà tout seuls ; ce programme sert aux tests et au débogage.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/pilot"
)

func main() {
	rpcAddr := flag.String("rpc", azrpc.DefaultAddr, "serveur RPC d'Azahar")
	link := flag.String("compagnon", "127.0.0.1:47810", "lien local du compagnon")
	hz := flag.Int("hz", 20, "positions envoyées par seconde")
	delay := flag.Duration("retard", 150*time.Millisecond, "retard d'affichage du fantôme (interpolation)")
	ghostMode := flag.String("fantome", "auto", "auto, aucun, ou numéro d'emplacement du PNJ à emprunter")
	autre := flag.Bool("autre-sexe", false, "essai : vrai personnage d'un ami de l'autre sexe (tenue préchargée, pas encore validé en jeu)")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	lg := log.New(os.Stderr, "[rpcpilot] ", log.Ltime)
	if err := pilot.Run(ctx, pilot.Options{RPCAddr: *rpcAddr, Link: *link, Hz: *hz, Delay: *delay, GhostMode: *ghostMode, OppositeSex: *autre, Log: lg}); err != nil && ctx.Err() == nil {
		lg.Fatal(err)
	}
}
