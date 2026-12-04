// Package pilot : « pilote RPC ». Il tient le rôle du plugin sur le lien local, en passant par le
// serveur RPC d'Azahar :
//
//   - lit zone, position, orientation et animation du joueur et les envoie au compagnon (POS) ;
//   - reçoit la position de l'ami (GHOST) et la fait jouer par un personnage de la carte.
//
// Prototype de l'étape 1. Limites connues : le fantôme glisse (pas d'animation de marche) et
// emprunte un PNJ de la carte (de préférence un PNJ au modèle du héros, sinon un passant).
// Écrit par le fil « Lire la position et afficher un fantôme » (cmd/rpcpilot), déplacé ici pour
// être lancé aussi par « coop host » et « coop join ».
package pilot

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/trace"
	"log"
	"math"
	"net"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

type Options struct {
	RPCAddr   string        // serveur RPC d'Azahar (défaut azrpc.DefaultAddr)
	Link      string        // lien local du compagnon (défaut 127.0.0.1:47810)
	Hz        int           // positions envoyées par seconde (défaut 20)
	Delay     time.Duration // retard d'affichage du fantôme (défaut 150 ms)
	GhostMode string        // "cree" (défaut : personnage créé par le jeu, repli sur "auto"), "auto" (emprunte un PNJ), "aucun", ou numéro d'emplacement
	// OppositeSex : vrai personnage d'un ami de l'autre sexe (tenue préchargée). coop l'active par
	// défaut (COOP_AUTRE_SEXE=0 le coupe) ; rpcpilot seulement avec -autre-sexe.
	OppositeSex bool
	// FieldModels : table des modèles de carte du jeu du joueur (a/0/2/2 : modèle -> entrée de 0x18
	// octets) ; avec elle, le premier Pokémon de l'équipe suit le joueur s'il a un modèle de carte.
	// nil = pas de Pokémon qui suit.
	FieldModels map[uint16][]byte
	// FollowerForms : modèles de combat convertis (FormKey -> modèle, entrées ajoutées à FieldModels),
	// pour les Pokémon sans modèle de carte. nil = seulement les modèles de carte du jeu.
	FollowerForms map[uint32]uint16
	// FollowerCost : mémoire occupée par chaque modèle converti (garde-fou contre le gel du jeu).
	FollowerCost map[uint16]int
	// FollowerRelease : libérer le modèle converti précédent (essais seulement : le jeu peut geler après).
	FollowerRelease bool
	// FollowerBudget : mémoire permise aux modèles convertis (0 : FollowerBudget du paquet).
	FollowerBudget int
	// Friend : à 3 ou 4 joueurs, numéro de l'ami affiché par ce pilote (0 = le pilote principal, seul
	// à deux). Un pilote d'ami 1 ou 2 ne fait qu'afficher cet ami et son Pokémon qui suit, avec ses
	// propres identifiants (azrpc.FriendIDs) : ni position du joueur, ni équipe, ni combats, ni suiveur
	// du joueur, ni Soul Link, que le pilote principal envoie déjà.
	Friend int
	Log    *log.Logger
}

type sample struct {
	t    time.Time
	zone uint16
	pos  [3]float32
	yaw  float32
	anim uint16
	rail []byte // fiches de rail de l'ami (rues d'Illumis), nil ailleurs
}

func (o *Options) defaults() {
	if o.RPCAddr == "" {
		o.RPCAddr = azrpc.DefaultAddr
	}
	if o.Link == "" {
		o.Link = "127.0.0.1:47810"
	}
	if o.Hz <= 0 {
		o.Hz = 20
	}
	if o.Delay == 0 {
		o.Delay = 150 * time.Millisecond
	}
	if o.GhostMode == "" {
		o.GhostMode = "cree"
	}
	if o.Log == nil {
		o.Log = log.Default()
	}
}

// waitGame attend qu'Azahar réponde avec Pokémon X ou Y lancé, puis sélectionne son processus.
func waitGame(ctx context.Context, rd, wr *azrpc.Client, lg *log.Logger) (uint64, error) {
	said := ""
	for {
		tid, err := rd.SelectGame()
		if err == nil {
			if _, err = wr.SelectGame(); err == nil {
				return tid, nil
			}
		}
		if err.Error() != said {
			said = err.Error()
			lg.Printf("en attente du jeu : %v", err)
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// testPanic : appelé à chaque tour de la boucle (tests seulement : simule une erreur interne).
var testPanic func()

// Run tourne jusqu'à l'annulation du contexte. Il attend Azahar et le compagnon s'ils ne sont pas prêts.
// Une erreur interne (panique) ne fait jamais mourir coop : le pilote repart seul une seconde après
// (plantage du 01/12 sur les rails d'Illumis), et le Pokémon qui suit est coupé après deux erreurs.
func Run(ctx context.Context, o Options) error {
	o.defaults()
	crashes := 0
	for {
		err, crashed := runGuarded(ctx, o)
		if !crashed || ctx.Err() != nil {
			return err
		}
		crashes++
		if crashes >= 2 && o.FieldModels != nil {
			o.FieldModels = nil
			o.Log.Printf("Pokémon qui suit coupé jusqu'au prochain lancement de coop, après deux erreurs")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
}

// runGuarded : un passage de run, avec sa panique rattrapée et ses fils arrêtés à la sortie.
func runGuarded(ctx context.Context, o Options) (err error, crashed bool) {
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			o.Log.Printf("erreur interne du pilote, il repart (merci de signaler ce journal) : %v\n%s", r, debug.Stack())
			err, crashed = nil, true
		}
	}()
	return run(cctx, o), false
}

func run(ctx context.Context, o Options) error {
	lg := o.Log
	rd, err := azrpc.Dial(o.RPCAddr) // lectures
	if err != nil {
		return err
	}
	defer rd.Close()
	wr, err := azrpc.Dial(o.RPCAddr) // écritures du fantôme
	if err != nil {
		return err
	}
	defer wr.Close()
	tid, err := waitGame(ctx, rd, wr, lg)
	if err != nil {
		return err
	}
	lg.Printf("jeu %016X trouvé dans Azahar (pilote %s)", tid, buildRev())
	friendOnly := o.Friend > 0
	if friendOnly {
		rd.SetFriend(o.Friend)
		wr.SetFriend(o.Friend)
	}
	ids := wr.IDs()

	var mu sync.Mutex
	var buf []sample
	hidden := true
	var friendModel uint16         // modèle du héros de l'ami (GHOSTLOOK), 0 = inconnu
	var friendSpeed float64        // vitesse du jeu de l'ami (GHOSTSPEED), 0 = inconnue
	var friendLook []byte          // apparence complète de l'ami (en-tête + pièces), si connue
	var block map[uint32]bool      // Soul Link (SLBLOCK) : Pokémon à garder à 0 PV, expérimental
	restore := map[uint32]uint16{} // Soul Link (SLRESTORE) : PV à rendre (paires strictes)
	folOff := false                // FOLLOW 0 : le joueur a caché son Pokémon qui suit (menu Coop ou fenêtre)
	var friendFol azrpc.Mon        // GHOSTFOL : Pokémon qui suit l'ami (espèce 0 = aucun ou caché par l'ami)
	var conn net.Conn
	// sendOK envoie une ligne au compagnon ; faux si le lien n'est pas encore établi.
	sendOK := func(s string) bool {
		mu.Lock()
		c := conn
		mu.Unlock()
		if c == nil {
			return false
		}
		_, err := c.Write([]byte(s + "\n"))
		return err == nil
	}
	send := func(s string) { sendOK(s) }
	go func() {
		<-ctx.Done()
		mu.Lock()
		if conn != nil {
			conn.Close()
		}
		mu.Unlock()
	}()

	// Lien local : connexion (et reconnexion) au compagnon, réception des lignes.
	go func() {
		for ctx.Err() == nil {
			c, err := net.Dial("tcp", o.Link)
			if err != nil {
				time.Sleep(2 * time.Second)
				continue
			}
			mu.Lock()
			conn = c
			mu.Unlock()
			fmt.Fprintf(c, "HELLO 1 %016X 0\n", tid)
			lg.Printf("relié au compagnon %s", o.Link)
			sc := bufio.NewScanner(c)
			for sc.Scan() {
				f := strings.Fields(sc.Text())
				if len(f) >= 2 && f[0] == "GHOSTSPEED" { // GHOSTSPEED <vitesse du jeu de l'ami, 1 = 100 %>
					if v, err := strconv.ParseFloat(f[1], 64); err == nil && v > 0 && v < 100 {
						mu.Lock()
						friendSpeed = v
						mu.Unlock()
					}
					continue
				}
				if len(f) >= 2 && f[0] == "GHOSTLOOK" {
					m, _ := strconv.ParseUint(f[1], 10, 16)
					mu.Lock()
					if friendModel != uint16(m) {
						lg.Printf("apparence de l'ami : modèle %d", m)
					}
					friendModel = uint16(m)
					if len(f) >= 3 { // GHOSTLOOK <modèle> <tenue hex> [suite de la tenue hex]
						if b, err := hex.DecodeString(f[2]); err == nil && len(b) == azrpc.LookSizeOld {
							var end []byte
							if len(f) >= 4 {
								end, _ = hex.DecodeString(f[3])
							}
							friendLook = azrpc.JoinLook(b, end)
						}
					}
					mu.Unlock()
					continue
				}
				if len(f) >= 3 && f[0] == "GHOSTFOL" { // GHOSTFOL <espèce> <forme> : Pokémon qui suit l'ami (0 = aucun)
					sp, err1 := strconv.ParseUint(f[1], 10, 16)
					fo, err2 := strconv.ParseUint(f[2], 10, 8)
					if err1 == nil && err2 == nil {
						mu.Lock()
						friendFol = azrpc.Mon{Species: uint16(sp), Form: uint8(fo), HP: 1}
						mu.Unlock()
					}
					continue
				}
				if len(f) == 2 && f[0] == "FOLLOW" { // FOLLOW 0|1 : Pokémon qui suit caché ou montré par le joueur
					mu.Lock()
					folOff = f[1] == "0"
					mu.Unlock()
					continue
				}
				if len(f) >= 1 && f[0] == "SLRESTORE" { // SLRESTORE <ec hex>:<pv> ... : PV à rendre une fois
					mu.Lock()
					for _, x := range f[1:] {
						a, b, ok := strings.Cut(x, ":")
						e, err1 := strconv.ParseUint(a, 16, 32)
						h, err2 := strconv.ParseUint(b, 10, 16)
						if ok && err1 == nil && err2 == nil && e != 0 && h != 0 {
							restore[uint32(e)] = uint16(h)
						}
					}
					mu.Unlock()
					continue
				}
				if len(f) >= 1 && f[0] == "SLBLOCK" { // SLBLOCK [ec hex ...] : liste complète, vide = rien
					m := map[uint32]bool{}
					for _, x := range f[1:] {
						if v, err := strconv.ParseUint(x, 16, 32); err == nil && v != 0 {
							m[uint32(v)] = true
						}
					}
					mu.Lock()
					block = m
					mu.Unlock()
					continue
				}
				if len(f) == 0 || f[0] != "GHOST" {
					continue
				}
				mu.Lock()
				if len(f) >= 6 {
					var s sample
					z, _ := strconv.ParseUint(f[1], 10, 16)
					s.zone = uint16(z)
					for i := 0; i < 3; i++ {
						v, _ := strconv.ParseFloat(f[2+i], 32)
						s.pos[i] = float32(v)
					}
					y, _ := strconv.ParseFloat(f[5], 32)
					s.yaw = float32(y)
					if len(f) >= 7 {
						an, _ := strconv.ParseUint(f[6], 10, 16)
						s.anim = uint16(an)
					}
					if len(f) >= 8 { // fiches de rail (rues d'Illumis), en hexadécimal
						if r, err := hex.DecodeString(f[7]); err == nil && len(r) == azrpc.RailEnd-azrpc.RailStart {
							s.rail = r
						}
					}
					s.t = time.Now()
					buf = append(buf, s)
					if len(buf) > 64 {
						buf = buf[len(buf)-64:]
					}
					hidden = false
				} else {
					hidden = true
					buf = nil
				}
				mu.Unlock()
			}
			c.Close()
			mu.Lock()
			conn = nil
			hidden = true
			buf = nil
			mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			lg.Printf("compagnon déconnecté, nouvelle tentative...")
			time.Sleep(2 * time.Second)
		}
	}()

	var player, ghost azrpc.Slot
	havePlayer, haveGhost := false, false
	created := false     // fantôme créé par le jeu (porte d'appel) plutôt qu'emprunté
	ghostReal := false   // fantôme créé dans cette session avec la vraie apparence de l'ami
	var ghostAnim uint16 // dernière animation appliquée au fantôme créé
	var lastAnimTry time.Time
	lastNear := false
	// gateMissing : la porte n'a pas pu être posée sur cette carte pour une raison passagère (lecture
	// ratée, jeu lent) : réessayée avant chaque création. Avant le 02/12, une seule erreur passagère
	// faisait emprunter un PNJ de la carte pour toute la session (vendeur ou Sannah qui suivait le
	// joueur, vu sous Windows).
	gateMissing := false
	var gateTry time.Time
	// Pokémon qui suit (voir follow.go).
	var fol azrpc.Slot
	var haveFol bool
	var folModel, folAnim uint16
	var folTrail trail
	var folTry, folAnimTry time.Time
	var folHidden bool            // caché pendant le Surf, le vélo ou une monture
	var folLand time.Time         // retour à pied (fin du Surf…) : il ressort après landDelay
	animSeen := map[uint16]bool{} // animations inconnues du héros déjà notées dans le journal
	railSaid := ""                // zone et mode rail déjà écrits dans le journal (une fois par carte)
	folOffSaid := false
	var ffol azrpc.Slot // Pokémon qui suit l'ami, derrière son fantôme
	var haveFFol, ffolHidden bool
	var ffolModel, ffolAnim, ffolWant uint16
	var ffolTrail trail
	var ffolTry, ffolAnimTry time.Time
	var ffolFails int
	var notCalmAt time.Time         // jusqu'à quand le joueur est tenu pour occupé (menu, dialogue, combat, chargement)
	hold := func(d time.Duration) { // repousse notCalmAt, jamais en arrière
		if t := time.Now().Add(d); t.After(notCalmAt) {
			notCalmAt = t
		}
	}
	wasBusy := false
	var folRail bool       // suiveur créé dans une rue à rails (placé par fiches de rail)
	var folRails railTrail // chemin du héros sur les rails
	folFails := 0
	folWhy := ""       // dernière raison donnée dans le journal (pas de Pokémon qui suit, ou lequel)
	memWhy := ""       // dernier refus du garde-fou mémoire donné dans le journal
	var folWant uint16 // Pokémon de tête voulu au dernier tour (un changement remet les essais à zéro)
	// Modèle converti à libérer après la destruction du suiveur : seulement quand le jeu a fini de
	// détruire l'acteur, au moins releaseDelay après, hors combat et hors moment « occupé » (essai du
	// Mac le 01/12 : libéré dans la même seconde, le jeu gardait un pointeur et gelait au combat suivant).
	var relPending bool
	var relSlot azrpc.Slot
	var relSince time.Time
	var ghostWrites, failures int
	var noPlayerSince time.Time
	warned := false
	lastPos := time.Time{}
	lastInfo := time.Now()
	var lastTrace time.Time
	var lastMove time.Time // dernier pas du joueur dans le décor : preuve qu'il n'est ni en combat ni dans un menu
	var lastMovePos [3]float32
	lastWarned := map[uint32]bool{} // Soul Link : « dernier Pokémon valide » dit une fois par Pokémon
	var lastTeam time.Time          // équipe relue toutes les 3 s, renvoyée si elle change ou toutes les 15 s
	var lastTeamLine string
	var lastTeamSent time.Time
	var lastLook string
	lookRefused := false // remis à faux à chaque changement de carte
	// Mémoire de la carte (gel des deux jeux reproduit sur le Mac le 02/12 à Neuvartault) : la tenue d'un ami
	// de l'autre sexe, notre suiveur converti et le sien ne tiennent pas ensemble ; le jeu se fige pendant
	// le chargement du dernier. Sur une même carte : pas de suiveur converti de l'ami si une tenue de l'autre
	// sexe est chargée, et pas de tenue de l'autre sexe si son suiveur converti a été chargé (rien n'est
	// déchargé avant le changement de carte). COOP_SUIVEUR_AMI_TENUE=1 rend l'ancien comportement (essais).
	outfitHere, ffolLoadedHere := false, false
	bothOK := os.Getenv("COOP_SUIVEUR_AMI_TENUE") == "1"
	var lastLookSent time.Time
	var settle azrpc.Slot // joueur candidat après un changement de carte (voir settleDelay)
	var settleZone uint16
	var settleSince time.Time
	ghostLost := 0 // créations faites sans personnage retrouvé sur cette carte
	// Carte où coop ne crée plus rien (plus assez de places de personnages, ou une création du jeu a
	// échoué) : gardé tant que la zone ne change pas, même après un combat ou un menu qui recharge la
	// carte (Route 22 le 03/12 : essais du suiveur relancés après chaque combat, puis plantage de l'ami).
	fullZone, fullSet := uint16(0), false
	failZone := uint16(0)                // zone des compteurs d'échecs ci-dessous (remis à zéro seulement en changeant de zone)
	var mapSince, lastSpawnTry time.Time // création du fantôme : carte stable depuis 700 ms, un essai toutes les 2 s
	var friendHereSince time.Time
	var loaded map[uint16]bool // modèles présents sur la carte (un modèle absent fige le jeu)
	// Vitesse du jeu (Azahar, GetPerfStats) : envoyée à l'ami (SPEED) ; l'animation du fantôme suit le
	// rapport vitesse de l'ami / vitesse locale, pour que ses pas ne glissent pas.
	localSpeed, lastSpeedSent := 1.0, 0.0
	var lastSpeedCheck, lastSpeedSend, lastGhostSpeed time.Time
	speedFails := 0
	var battle battleWatch // combats : Soul Link automatique (BATTLE, BFAINT, BATTLEEND)
	var box boxWatch       // captures arrivées dans le PC (BOXNEW)
	var lastMons []azrpc.Mon
	var ghostSpeed float32 // vitesse d'animation écrite dans le fantôme actuel, 0 = pas encore
	for ctx.Err() == nil {
		if testPanic != nil {
			testPanic()
		}
		// Azahar fermé ou jeu relancé : on attend de nouveau le jeu.
		if failures > 50 {
			lg.Printf("plus de réponse du jeu dans Azahar")
			havePlayer, haveGhost, failures = false, false, 0
			if tid, err = waitGame(ctx, rd, wr, lg); err != nil {
				return nil
			}
			lg.Printf("jeu %016X retrouvé", tid)
		}
		// (Re)trouver le joueur et le fantôme après un changement de carte.
		// Équipe : lue même quand le joueur n'est pas sur la carte (combat, menu).
		if !friendOnly && time.Since(lastTeam) > 500*time.Millisecond {
			lastTeam = time.Now()
			if mons, err := rd.ReadParty(); err == nil {
				lastMons = mons
				mons = applyBlock(rd, mons, &mu, &block, lastMove, lastWarned, lg, send)
				mons = applyRestore(rd, mons, &mu, restore, lastMove, lg)
				if mons == nil {
					mons = []azrpc.Mon{} // « [] » et non « null » : équipe vide connue
				}
				js, _ := json.Marshal(mons)
				line := "TEAMJ " + string(js)
				// Notée comme envoyée seulement si le lien est là : sinon (compagnon pas encore relié, ou
				// relié de nouveau) l'équipe attendait jusqu'à 15 s.
				if (line != lastTeamLine || time.Since(lastTeamSent) > 15*time.Second) && sendOK(line) {
					lastTeamLine, lastTeamSent = line, time.Now()
				}
			}
		}
		// Combats : suivis même quand le joueur n'est pas sur la carte.
		if friendOnly {
			battle.step(rd, nil, func(string) {}) // seulement pour savoir s'il y a un combat (rien créé pendant)
		} else {
			battle.step(rd, lastMons, send)
			box.step(rd, len(lastMons) > 0, battle.capturedAt, send)
		}
		if battle.in || time.Since(battle.lastSeen) < time.Second {
			// Combat, et juste après : le jeu reconstruit la carte et relit le script de la zone (gel du
			// 02/12 en zone 259, suiveur créé à la seconde même de la fin du combat).
			hold(loadQuiet)
		}
		if !havePlayer || !rd.Alive(player) || (haveGhost && !rd.Alive(ghost)) {
			havePlayer, haveGhost = false, false
			hold(loadQuiet) // carte en (re)chargement : rien créé avant loadQuiet après son retour
			sl, err := rd.Slots()
			if err != nil {
				failures++
				time.Sleep(100 * time.Millisecond)
				continue
			}
			for _, s := range sl {
				if s.EventID == 0xFF {
					player, havePlayer = s, true
				}
			}
			if !havePlayer {
				// Carte en cours de chargement, menu… ou adresses qui ne correspondent pas (jeu en 1.5).
				if noPlayerSince.IsZero() || battle.in || time.Since(battle.lastSeen) < 5*time.Second {
					// Pas de héros sur la carte pendant un combat : rien d'anormal.
					noPlayerSince = time.Now()
				} else if !warned && time.Since(noPlayerSince) > 20*time.Second {
					warned = true
					// La version n'est mise en cause que si le code du jeu le prouve : un joueur
					// simplement resté à l'écran titre ne doit pas croire que son jeu ne convient pas.
					if ok, err := rd.IsVersion10(); err == nil && !ok {
						lg.Printf("ce jeu n'est pas la version 1.0 de Pokémon X ou Y (mise à jour 1.5 installée ?) : coop ne fonctionne qu'avec la 1.0. Désinstallez la mise à jour dans Azahar (clic droit sur le jeu)")
					} else {
						lg.Printf("en attente de votre partie : chargez votre sauvegarde (ou commencez-en une), coop démarre tout seul ensuite")
					}
				}
				time.Sleep(50 * time.Millisecond)
				continue
			}
			// Carte vraiment chargée : le même personnage du joueur, dans la même zone, avec la main
			// (ni menu, ni scène, ni chargement) depuis settleDelay. Avant, un emplacement de l'ancienne
			// carte ou de la nouvelle encore en construction passait pour le joueur (« joueur en 9 » à
			// Illumis en sortant du Centre en courant, le 01/12) et les appels qui suivaient figeaient le jeu.
			z, zerr := rd.Zone()
			if zerr != nil || player.Addr != settle.Addr || player.Actor != settle.Actor || z != settleZone || wr.Calm(player) != nil {
				settle, settleZone, settleSince = player, z, time.Now()
			}
			if time.Since(settleSince) < settleDelay {
				havePlayer = false
				time.Sleep(50 * time.Millisecond)
				continue
			}
			settle = azrpc.Slot{}
			if warned {
				lg.Printf("joueur retrouvé")
			}
			noPlayerSince, warned = time.Time{}, false
			mapSince = time.Now()
			hold(loadQuiet)
			lookRefused = false
			outfitHere, ffolLoadedHere = false, false
			if n := wr.DropForeignGhostSlots(player); n > 0 {
				lg.Printf("%d emplacement(s) de fantôme inutilisable(s) libéré(s)", n)
			}
			loaded = map[uint16]bool{}
			for _, s := range sl {
				loaded[s.Model] = true
			}
			// Pokémon qui suit : le jeu l'a supprimé avec la carte ; un emplacement resté (revenu avec la
			// sauvegarde, garé et déguisé) est retiré, il sera recréé proprement.
			// Nouvelle carte : nouvel essai tout de suite (sans attendre 5 s depuis l'essai de l'ancienne
			// carte : derrière une porte franchie toutes les 3-5 s, il n'était presque jamais recréé).
			haveFol, folTrail, folAnim, folHidden, folTry = false, trail{}, 0, false, time.Time{}
			haveFFol, ffolTrail, ffolAnim, ffolHidden, ffolTry = false, trail{}, 0, false, time.Time{}
			if st0, err := rd.Zone(); err == nil && st0 != failZone {
				failZone, folFails, ffolFails, ghostLost, fullSet = st0, 0, 0, 0, false
			}
			railSaid = ""
			if o.FieldModels != nil {
				if err := wr.InstallGate(); err == nil {
					for _, s := range sl {
						if s.EventID == ids.Follower {
							wr.DestroyGhost(s)
						}
					}
				}
			}
			mode := o.GhostMode
			created, ghostAnim = false, 0
			if mode == "cree" {
				// La porte d'appel disparaît quand le jeu est relancé, alors que le fantôme peut
				// revenir avec la sauvegarde : on la (ré)installe avant toute chose.
				gateMissing = false
				// Toute erreur est réessayée (même un code inattendu : il peut être lu pendant un
				// redémarrage du jeu) ; une version 1.5 est refusée dès le lancement de coop.
				if err := wr.InstallGate(); err != nil {
					lg.Printf("porte d'appel pas encore posée (%v) : nouvel essai avant de créer le fantôme", err)
					gateMissing = true
				}
				for _, s := range sl { // déjà créé (pilote relancé, ou revenu avec la sauvegarde) ?
					if s.EventID == ids.Ghost || s.EventID == ids.GhostLook {
						// Revenu avec la sauvegarde : déguisé en double du joueur, donc « simple ».
						ghost, haveGhost, created, ghostReal = s, true, true, false
						ghostSpeed = 0
					}
				}
				// Sinon, il sera créé quand l'ami arrivera sur la carte, avec son apparence si possible.
			}
			// Jamais de PNJ de la carte emprunté à la place de l'ami (seulement si le mode « auto » est
			// demandé, pour des essais) : il le suivrait partout sous l'apparence d'un vendeur ou de Sannah.
			if n, err := strconv.Atoi(mode); err == nil {
				for _, s := range sl {
					if s.Index == n && s.EventID != 0xFF {
						ghost, haveGhost = s, true
						ghostSpeed = 0
					}
				}
			} else if mode == "auto" {
				for _, s := range sl { // 1er choix : un PNJ au modèle du héros
					if s.EventID != 0xFF && s.Model == 2 && !haveGhost {
						ghost, haveGhost = s, true
						ghostSpeed = 0
					}
				}
				for _, s := range sl { // sinon un passant
					if s.EventID != 0xFF && s.MoveCode == 0x2F && !haveGhost {
						ghost, haveGhost = s, true
						ghostSpeed = 0
					}
				}
			}
			if free, err := wr.MapHeapLargest(); err == nil {
				trace.Printf("carte chargée : zone %d, place libre de la carte %d Ko", z, free>>10)
			} else {
				trace.Printf("carte chargée : zone %d, place libre illisible (%v)", z, err)
			}
			switch {
			case haveGhost:
				lg.Printf("carte chargée : joueur en %d, fantôme = emplacement %d (modèle %d)", player.Index, ghost.Index, ghost.Model)
			case mode == "cree":
				lg.Printf("carte chargée : joueur en %d, le fantôme sera créé à l'arrivée de l'ami", player.Index)
			default:
				lg.Printf("carte chargée : joueur en %d, aucun personnage à emprunter ici", player.Index)
			}
		}

		st, err := rd.Player(player)
		if err != nil {
			failures++
			time.Sleep(100 * time.Millisecond)
			continue
		}
		failures = 0
		// Menu plein écran (équipe, sac…), dialogue, scène : le jeu peut démonter puis reconstruire la
		// carte sans changer de zone ni de héros. Rien n'est écrit ni appelé pour nos personnages pendant
		// ce temps, ni avant quietDelay de calme : créer le suiveur pendant la reconstruction, au retour
		// de l'écran d'équipe, figeait le jeu (Mac, 01/12, 4 fois sur 4).
		if rd.Calm(player) != nil {
			hold(0)
		}
		quiet := time.Since(notCalmAt) > quietDelay
		if !quiet && lastNear { // plus devant l'ami tant qu'un menu est ouvert (A irait au menu du plugin)
			lastNear = false
			send("NEAR 0")
		}
		if !quiet && !wasBusy {
			wasBusy = true
		} else if quiet && wasBusy {
			wasBusy = false
			// Retour au jeu : un personnage que le jeu a retiré entre-temps est recréé de zéro.
			if haveFol && !rd.Alive(fol) {
				haveFol, folAnim, folTrail, folTry = false, 0, trail{}, time.Time{}
			}
			if haveFFol && !rd.Alive(ffol) {
				haveFFol, ffolAnim, ffolTrail, ffolTry = false, 0, trail{}, time.Time{}
			}
		}
		if gateMissing && quiet && time.Since(gateTry) > 2*time.Second { // porte réessayée (erreur passagère)
			gateTry = time.Now()
			if err := wr.InstallGate(); err == nil {
				gateMissing = false
				lg.Printf("porte d'appel posée")
			}
		}
		if o.FieldModels != nil && !gateMissing && quiet && !friendOnly {
			want := followerModel(lastMons, o.FollowerForms)
			if why := followerWhy(lastMons, want, o.FieldModels); why != folWhy {
				folWhy = why
				lg.Printf("Pokémon qui suit : %s", why)
			}
			mu.Lock()
			off := folOff
			mu.Unlock()
			if off != folOffSaid {
				folOffSaid = off
				if off {
					lg.Printf("Pokémon qui suit : caché par le joueur")
				} else {
					lg.Printf("Pokémon qui suit : montré de nouveau par le joueur")
				}
			}
			if off {
				want = 0 // retiré tout de suite, plus recréé tant qu'il est caché
			}
			if haveFol && (want != folModel || !rd.Alive(fol)) {
				gone := true
				if rd.Alive(fol) {
					// Jeu en pause (menu Coop du plugin ouvert par Select) : l'appel n'est pas exécuté.
					// Le suiveur reste alors suivi et la destruction est retentée au tour suivant, sinon
					// « caché » le laissait affiché chez soi (relevé du Mac, 02/12, 6 fois sur 6).
					if err := wr.DestroyGhost(fol); err != nil && rd.Alive(fol) {
						gone = false
					}
				}
				if gone {
					haveFol, folAnim = false, 0
					if _, c := o.FollowerCost[folModel]; c && want != folModel && o.FollowerRelease {
						relPending, relSlot, relSince = true, fol, time.Now()
					}
				}
			}
			if relPending && time.Since(relSince) > releaseDelay && !battle.in && time.Since(battle.lastSeen) > releaseDelay {
				gone, err := rd.ActorGone(relSlot)
				busy, berr := rd.Busy()
				if err == nil && gone && berr == nil && !busy {
					relPending = false
					if err := releaseConverted(wr, o.FollowerCost, want, lg.Printf); err != nil {
						lg.Printf("Pokémon qui suit : %v", err)
					}
				}
			}
			if want != folWant {
				folWant, folFails, memWhy = want, 0, ""
			}
			if !haveFol && !relPending && want != 0 && o.FieldModels[want] != nil && folFails < 3 && !(fullSet && fullZone == st.Zone) &&
				time.Since(mapSince) > 200*time.Millisecond && time.Since(folTry) > 5*time.Second && time.Since(ffolTry) > time.Second && !hideAnims[st.Anim] && wr.Calm(player) == nil {
				folTry = time.Now()
				followerMu.Lock() // un seul chargement de modèle à la fois, tous pilotes confondus
				fits, at := true, -1
				if _, c := o.FollowerCost[want]; c {
					budget := o.FollowerBudget
					if budget <= 0 {
						budget = FollowerBudget
					}
					var used int
					var err error
					at, fits, used, err = prepareConverted(wr, o.FollowerCost, want, budget, o.FollowerRelease, lg.Printf)
					if err != nil {
						fits = false
						lg.Printf("Pokémon qui suit : table des modèles illisible : %v", err)
					} else if !fits {
						why := fmt.Sprintf("modèle %04X pas chargé : plus assez de mémoire sur cette carte (%d Ko déjà pris) ; il reviendra après un changement de zone", want, used>>10)
						if why != memWhy {
							memWhy = why
							lg.Printf("Pokémon qui suit : %s", why)
						}
					}
				}
				if _, conv := o.FollowerCost[want]; fits && conv && needsLoad(wr, want) {
					if ok, known, free := heapRoom(wr, o.FollowerCost[want]+followerSlack); known && !ok {
						fits, folFails = false, 3
						why := fmt.Sprintf("modèle %04X pas chargé : plus assez de place sur cette carte (%d Ko libres) ; il reviendra après un changement de zone", want, free>>10)
						if why != memWhy {
							memWhy = why
							lg.Printf("Pokémon qui suit : %s", why)
						}
					}
				}
				if fits { // sinon rien : pas de chargement qui risquerait de figer le jeu
					var f azrpc.Slot
					var err error
					keep := uint32(0)
					if haveFFol {
						keep = ffol.Addr
					}
					if n := wr.DropStrayFollowers(keep); n > 0 {
						lg.Printf("Pokémon qui suit : %d resté(s) en trop sur la carte, retiré(s)", n)
					}
					if at >= 0 {
						f, err = wr.SpawnFollowerAt(player, st.Zone, want, o.FieldModels[want], at)
					} else {
						f, err = wr.SpawnFollower(player, st.Zone, want, o.FieldModels[want])
					}
					switch {
					case errors.Is(err, azrpc.ErrNotCalm):
						// Le joueur a repris un menu, une porte ou un combat entre-temps : nouvel essai plus tard.
					case errors.Is(err, azrpc.ErrNotRun):
						// Le jeu n'a pas exécuté l'appel (chargement) : plus aucun appel tant que la carte
						// n'est pas de nouveau stable.
						havePlayer = false
						lg.Printf("Pokémon qui suit : le jeu n'était pas prêt, nouvel essai quand la carte sera stable")
					case errors.Is(err, azrpc.ErrNoRoom):
						fullZone, fullSet = st.Zone, true
						lg.Printf("%v : l'ami et les Pokémon qui suivent ne sont pas affichés sur cette carte", err)
					case err != nil:
						folFails++
						lg.Printf("Pokémon qui suit impossible ici : %v", err)
					default:
						fol, haveFol, folModel, folTrail, folHidden = f, true, want, trail{}, false
						folRail, folRails = st.Rail && useRailFiches, railTrail{}
						if at >= 0 {
							lg.Printf("Pokémon qui suit créé (modèle %04X, à la place %d de la table)", want, at)
						} else {
							lg.Printf("Pokémon qui suit créé (modèle %04X)", want)
						}
					}
				}
				followerMu.Unlock()
			}
			if k := fmt.Sprint(st.Zone, st.Rail); k != railSaid {
				// Rues d'Illumis (rail) : suiveur et ami placés par fiches de rail (essai S1 du Mac, 01/12).
				// Écrit à chaque zone, avec la valeur lue, pour le diagnostic.
				railSaid = k
				if st.Rail {
					lg.Printf("zone %d : héros sur rail (rail %08X, suiveur : %s, fiches de rail : %v)", st.Zone, st.RailID, railModeName(), useRailFiches)
				} else {
					lg.Printf("zone %d : pas de rail (+0xEC = %08X)", st.Zone, st.RailID)
				}
			}
			if haveFol && folRail != (st.Rail && useRailFiches) && wr.Calm(player) == nil {
				// Passage entre rue à rails et sol ordinaire sans changement de carte : recréé dans le
				// bon mode plutôt que de garder des fiches qui ne veulent plus rien dire.
				if err := wr.DestroyGhost(fol); err == nil {
					haveFol, folAnim = false, 0
				}
			}
			if !walkAnims[st.Anim] && !hideAnims[st.Anim] && !runAnims[st.Anim] && !animSeen[st.Anim] {
				animSeen[st.Anim] = true // pour le relevé des modes (Surf, vélo, montures…)
				lg.Printf("Pokémon qui suit : déplacement du joueur inconnu (anim %d, zone %d)", st.Anim, st.Zone)
			}
			if haveFol && st.Rail && folRail {
				// Sur un rail : le suiveur reçoit les fiches du héros d'un point passé, une case derrière.
				if st.RailData != nil {
					folRails.push(st.Pos, st.RailData)
					if r := folRails.place(st.RailData, railMode); r != nil {
						wr.PlaceOnRail(fol, r)
					}
				}
			} else if haveFol && hideAnims[st.Anim] {
				// Surf, vélo, monture : il rentre dans sa Ball (caché), sans bruit.
				if !folHidden {
					wr.PlaceGhost(fol, hiddenPos(st.Pos), st.Yaw)
					folHidden = true
				}
				folLand = time.Time{}
			} else if haveFol && folHidden {
				// De retour à pied : il ressort derrière le joueur une fois qu'il marche vraiment.
				if folLand.IsZero() {
					folLand = time.Now()
				} else if time.Since(folLand) > landDelay {
					folHidden, folTrail = false, trail{}
				}
			}
			if haveFol && (!folHidden || folRail) {
				if !folRail {
					folTrail.push(st.Pos, st.Yaw)
					mode := ""
					if st.Rail { // rues d'Illumis, caméra derrière le héros
						mode = railMode
					}
					if p, yaw, ok := folTrail.place(mode); ok {
						wr.PlaceGhost(fol, p, yaw)
					}
				}
				anim := uint16(2)
				if st.Anim == 4 || st.Anim == 5 {
					anim = st.Anim
				} else if runAnims[st.Anim] {
					anim = 5 // rollers : il suit en courant
				}
				if anim != folAnim && time.Since(folAnimTry) > time.Second {
					folAnimTry = time.Now()
					if err := wr.SetAnim(fol, anim); err == nil {
						folAnim = anim
					}
				}
			}
		}
		if (st.Anim == 4 || st.Anim == 5) && dist2(st.Pos, lastMovePos) > 1 {
			lastMove, lastMovePos = time.Now(), st.Pos
		}
		look := fmt.Sprintf("LOOK %d", player.Model)
		if lb, err := rd.ReadLook(player); err == nil {
			// Tenue, coiffure... telles que le jeu les décrit, en deux morceaux : les kits 0.9.x ne
			// comprennent que le premier et ignorent le second.
			h, e := azrpc.SplitLook(lb)
			look += " - " + hex.EncodeToString(h)
			if len(e) > 0 {
				look += " " + hex.EncodeToString(e)
			}
		}
		if !friendOnly && (look != lastLook || time.Since(lastLookSent) > 5*time.Second) { // court : le premier envoi part souvent avant la connexion
			lastLook, lastLookSent = look, time.Now()
			send(look)
		}
		// Fantôme créé : seulement quand l'ami est sur la même carte (son apparence est alors connue).
		// Un fantôme « simple » déjà là (revenu avec la sauvegarde, ou créé avant de connaître la tenue
		// de l'ami) est remplacé par le vrai personnage dès que son apparence est connue.
		mu.Lock()
		// Une seule tenue d'ami par carte : pas de remplacement quand l'ami change de tenue (la libération
		// de l'ancienne tenue n'est pas encore essayée dans le jeu).
		upgrade := haveGhost && created && !ghostReal && !lookRefused && azrpc.LookOK(friendLook)
		mu.Unlock()
		mu.Lock()
		friendRail := len(buf) > 0 && buf[len(buf)-1].rail != nil
		mu.Unlock()
		if quiet && (!haveGhost || upgrade) && ghostLost < 3 && !(fullSet && fullZone == st.Zone) && o.GhostMode == "cree" && (!(st.Rail && useRailFiches) || friendRail) && time.Since(mapSince) > 700*time.Millisecond && time.Since(lastSpawnTry) > 2*time.Second {
			mu.Lock()
			here := !hidden && len(buf) > 0 && buf[len(buf)-1].zone == st.Zone
			fm := friendModel
			fl := friendLook
			mu.Unlock()
			if !here {
				friendHereSince = time.Time{}
			} else if friendHereSince.IsZero() {
				friendHereSince = time.Now()
			}
			// On laisse 2 s à l'apparence de l'ami pour arriver (elle suit de peu la première position).
			if here && gateMissing {
				lastSpawnTry = time.Now()
				if err := wr.InstallGate(); err == nil {
					gateMissing = false
				}
			}
			if here && !gateMissing && (fm != 0 || time.Since(friendHereSince) > 2*time.Second) {
				lastSpawnTry = time.Now()
				// D'abord le vrai personnage de l'ami (garçon ou fille, tenue, coiffure).
				if (fm == 1 || fm == 2) && azrpc.LookOK(fl) && !lookRefused {
					spawnLook := wr.SpawnGhostLook
					outfit := fm != player.Model && o.OppositeSex
					if outfit {
						spawnLook = wr.SpawnGhostOutfit // garçon chez une joueuse ou l'inverse
					}
					var g azrpc.Slot
					var err error
					if outfit && !bothOK {
						if ok, known, free := heapRoom(wr, outfitHeapNeed); known && !ok {
							err = fmt.Errorf("pas assez de mémoire sur cette carte pour sa tenue (%d Ko libres)", free>>10)
						} else if !known && ffolLoadedHere {
							err = errors.New("pas assez de mémoire sur cette carte avec le Pokémon qui suit l'ami")
						}
					}
					if err == nil {
						g, err = spawnLook(player, st.Zone, fm, fl)
					}
					if err == nil && outfit {
						outfitHere = true
					}
					if err == nil {
						if upgrade { // l'ancien fantôme simple est retiré (rangé sous le sol si le jeu refuse)
							if err := wr.DestroyGhost(ghost); err != nil {
								wr.PlaceGhost(ghost, [3]float32{st.Pos[0], st.Pos[1] - 3000, st.Pos[2]}, 0)
							}
						}
						ghost, haveGhost, created, ghostReal = g, true, true, true
						ghostSpeed = 0
						ghostAnim = 0
						lg.Printf("fantôme créé avec la vraie apparence de l'ami (emplacement %d, modèle %d)", g.Index, fm)
						continue
					} else if errors.Is(err, azrpc.ErrNotCalm) {
						// Le jeu n'est pas encore prêt (porte du plugin : 2 s après une carte ou un menu) :
						// nouvel essai de la vraie apparence au tour suivant, pas de repli sur la nôtre.
						trace.Printf("vraie apparence de l'ami : %v, nouvel essai", err)
						continue
					} else {
						lookRefused = true // on n'insiste pas sur cette carte : repli sur l'apparence locale
						lg.Printf("vraie apparence de l'ami indisponible (%v) : repli sur la vôtre", err)
					}
				}
				if upgrade {
					continue // on garde le fantôme simple déjà en place
				}
				// Toujours le modèle du joueur local, même si celui de l'ami est présent sur la carte (PNJ) :
				// un fantôme d'un autre modèle partirait dans la sauvegarde et figerait le jeu au
				// rechargement sur une carte où ce modèle n'est pas chargé (vu sur le Mac).
				model := player.Model
				if g, err := wr.SpawnGhost(player, st.Zone, model); err != nil {
					if errors.Is(err, azrpc.ErrNoRoom) {
						fullZone, fullSet = st.Zone, true
						lg.Printf("%v : l'ami et les Pokémon qui suivent ne sont pas affichés sur cette carte", err)
					} else {
						lg.Printf("création du fantôme : %v", err)
					}
					if errors.Is(err, azrpc.ErrNotCreated) {
						// Appel fait sans personnage retrouvé : jamais d'essais à la chaîne qui rempliraient
						// la carte (03/12) ; arrêt sur cette carte au troisième.
						if ghostLost++; ghostLost >= 3 {
							lg.Printf("création du fantôme arrêtée sur cette carte (3 essais sans personnage)")
						}
					}
				} else {
					ghost, haveGhost, created, ghostReal = g, true, true, false
					ghostSpeed = 0
					lg.Printf("fantôme créé (emplacement %d, modèle %d)", g.Index, model)
				}
			}
		}
		if !friendOnly && time.Since(lastPos) >= time.Second/time.Duration(o.Hz) {
			lastPos = time.Now()
			line := fmt.Sprintf("POS %d %.2f %.2f %.2f %.4f %d", st.Zone, st.Pos[0], st.Pos[1], st.Pos[2], st.Yaw, st.Anim)
			if st.RailData != nil { // rues d'Illumis : l'ami y place notre personnage avec ces fiches
				line += " " + hex.EncodeToString(st.RailData)
			}
			send(line)
		}

		// Vitesse du jeu, mesurée toutes les 2 s (abandon après 3 échecs : Azahar sans GetPerfStats).
		if speedFails < 3 && time.Since(lastSpeedCheck) > 2*time.Second {
			lastSpeedCheck = time.Now()
			if v, err := rd.EmulationSpeed(); err == nil {
				speedFails, localSpeed = 0, v
				if math.Abs(v-lastSpeedSent) > 0.04 || time.Since(lastSpeedSend) > 15*time.Second {
					if friendOnly || sendOK(fmt.Sprintf("SPEED %.2f", v)) { // pas encore relié : réessai à la mesure suivante
						lastSpeedSent, lastSpeedSend = v, time.Now()
					}
				}
			} else {
				speedFails++
			}
		}

		// Fantôme : position de l'ami il y a « retard », interpolée entre deux messages.
		if haveGhost && quiet {
			mu.Lock()
			target := time.Now().Add(-o.Delay)
			var a, b *sample
			for i := range buf {
				if buf[i].t.After(target) {
					b = &buf[i]
					break
				}
				a = &buf[i]
			}
			show := !hidden && (a != nil || b != nil)
			var pos [3]float32
			var yaw float32
			var zone, anim uint16
			var rail []byte
			if show {
				switch {
				case a != nil && b != nil && a.zone == b.zone && b.t.Sub(a.t) < 500*time.Millisecond:
					w := float32(target.Sub(a.t)) / float32(b.t.Sub(a.t))
					for i := 0; i < 3; i++ {
						pos[i] = a.pos[i] + (b.pos[i]-a.pos[i])*w
					}
					yaw, zone, anim = a.yaw, a.zone, b.anim
				case a != nil:
					pos, yaw, zone, anim = a.pos, a.yaw, a.zone, a.anim
				default:
					pos, yaw, zone, anim = b.pos, b.yaw, b.zone, b.anim
				}
				if a != nil {
					rail = a.rail
				} else {
					rail = b.rail
				}
			}
			mu.Unlock()
			// L'ami n'apparaît que s'il est sur la même carte ; sinon on laisse le PNJ tranquille.
			visible := show && zone == st.Zone
			fpos, fyaw, fanim := pos, yaw, anim // pour son Pokémon qui suit (pos change s'il est rangé)
			// NEAR : le joueur est à l'arrêt, sur la case voisine de l'ami et tourné vers lui.
			// Sert au plugin pour ouvrir son menu sur A (on ne passe jamais par le dialogue du jeu).
			near := false
			if visible && st.Anim == 2 {
				dx, dz := float64(pos[0]-st.Pos[0]), float64(pos[2]-st.Pos[2])
				if math.Abs(dx)+math.Abs(dz) > 9 && math.Abs(dx) <= 27 && math.Abs(dz) <= 27 && (math.Abs(dx) < 9 || math.Abs(dz) < 9) {
					want := math.Atan2(dx, dz) // même convention que le lacet : 0 = bas (+z), pi/2 = droite (+x)
					d := math.Mod(want-float64(st.Yaw)+3*math.Pi, 2*math.Pi) - math.Pi
					near = math.Abs(d) < 0.4
				}
			}
			// Jamais pendant un dialogue, une scène, un combat ou un menu du jeu (octet « occupé »).
			if near {
				if busy, err := rd.Busy(); err == nil && busy {
					near = false
				}
			}
			if near != lastNear {
				lastNear = near
				if near {
					send("NEAR 1")
				} else {
					send("NEAR 0")
				}
			}
			if created && st.Rail && useRailFiches {
				// Rues d'Illumis : l'ami est posé avec ses propres fiches de rail (mêmes rails dans les deux
				// jeux). Absent, ou sans fiches (version plus ancienne) : retiré plutôt que rangé sous le
				// sol, ce qui écrirait des positions dans les fiches de rail.
				if visible && rail != nil {
					if err := wr.PlaceOnRail(ghost, rail); err == nil {
						ghostWrites++
					}
					if anim != ghostAnim && (anim == 2 || anim == 4 || anim == 5) && time.Since(lastAnimTry) > time.Second {
						lastAnimTry = time.Now()
						if err := wr.SetAnim(ghost, anim); err == nil {
							ghostAnim = anim
						}
					}
				} else if wr.Calm(player) == nil {
					if err := wr.DestroyGhost(ghost); err == nil {
						haveGhost, created, ghostReal = false, false, false
					}
				}
			} else if created {
				if !visible { // ami absent ou sur une autre carte : fantôme rangé sous le sol
					pos, yaw, anim = [3]float32{st.Pos[0], st.Pos[1] - 3000, st.Pos[2]}, 0, 2
				}
				if err := wr.PlaceGhost(ghost, pos, yaw); err == nil {
					ghostWrites++
				}
				mu.Lock()
				fs := friendSpeed
				mu.Unlock()
				want := azrpc.AnimSpeedFor(fs, localSpeed)
				if want != ghostSpeed || time.Since(lastGhostSpeed) > 10*time.Second {
					lastGhostSpeed = time.Now()
					if err := wr.SetAnimSpeed(ghost, want); err == nil {
						if want != ghostSpeed && fs > 0 { // vitesse de l'ami pas encore reçue : 1, rien à dire
							lg.Printf("animation du fantôme à %.2f (jeu de l'ami à %.0f %%, le vôtre à %.0f %%)", want, 100*fs, 100*localSpeed)
						}
						ghostSpeed = want
					}
				}
				// Un appel qui échoue (jeu en pause, chargement) attend 2 s : pas plus d'un essai par seconde.
				if anim != ghostAnim && (anim == 2 || anim == 4 || anim == 5) && time.Since(lastAnimTry) > time.Second {
					lastAnimTry = time.Now()
					if err := wr.SetAnim(ghost, anim); err == nil {
						ghostAnim = anim
					}
				}
			} else if visible && !(st.Rail && useRailFiches) {
				if err := wr.MoveGhost(ghost, pos, yaw); err == nil {
					ghostWrites++
				}
			}

			// Pokémon qui suit l'ami (l'organisateur, 01/12 : « il faut que si ») : derrière son
			// personnage, avec l'espèce et la forme de sa tête d'équipe, caché dans les mêmes cas que le
			// nôtre (Surf, vélo, montures) et quand l'ami a caché le sien. Mêmes garde-fous de mémoire :
			// un modèle qui ne tient plus sur la carte n'est pas chargé, et c'est écrit dans le journal.
			if o.FieldModels != nil && !gateMissing && friendFollowerOn {
				mu.Lock()
				fm := friendFol
				mu.Unlock()
				want := uint16(0)
				if fm.Species != 0 {
					want = followerModel([]azrpc.Mon{fm}, o.FollowerForms)
				}
				if want != ffolWant {
					ffolWant, ffolFails = want, 0
					switch {
					case fm.Species == 0:
						lg.Printf("Pokémon qui suit l'ami : aucun (pas de Pokémon valide, ou caché par l'ami)")
					case want == 0 || o.FieldModels[want] == nil:
						lg.Printf("Pokémon qui suit l'ami : espèce %d sans modèle dans votre jeu (préparez les modèles dans la fenêtre Coop)", fm.Species)
					default:
						lg.Printf("Pokémon qui suit l'ami : espèce %d (modèle %04X)", fm.Species, want)
					}
				}
				onFiches := st.Rail && useRailFiches // l'ami est alors posé par fiches de rail : pas de suiveur
				if haveFFol && (want != ffolModel || !rd.Alive(ffol)) {
					if rd.Alive(ffol) {
						wr.DestroyGhost(ffol)
					}
					haveFFol, ffolAnim = false, 0
				}
				_, converted := o.FollowerCost[want]
				if !haveFFol && created && visible && !onFiches && want != 0 && o.FieldModels[want] != nil && ffolFails < 3 && !(fullSet && fullZone == st.Zone) &&
					!hideAnims[fanim] && time.Since(mapSince) > 700*time.Millisecond && time.Since(ffolTry) > 5*time.Second &&
					time.Since(folTry) > time.Second && wr.Calm(player) == nil {
					// Jamais dans la même seconde que le nôtre (un chargement à la fois).
					ffolTry = time.Now()
					followerMu.Lock()
					fits, at := true, -1
					if _, c := o.FollowerCost[want]; c {
						budget := o.FollowerBudget
						if budget <= 0 {
							budget = FollowerBudget
						}
						var used int
						var err error
						at, fits, used, err = prepareConverted(wr, o.FollowerCost, want, budget, false, lg.Printf)
						if err != nil {
							fits = false
							lg.Printf("Pokémon qui suit l'ami : table des modèles illisible : %v", err)
						} else if !fits {
							ffolFails = 3                               // pas de nouvel essai sur cette carte
							send(fmt.Sprintf("FFOLMEM %d", fm.Species)) // le joueur est prévenu en jeu
							lg.Printf("Pokémon qui suit l'ami : modèle %04X pas chargé : plus assez de mémoire sur cette carte (%d Ko déjà pris par les modèles convertis, limite %d Ko) ; il reviendra après un changement de zone", want, used>>10, budget>>10)
						}
					}
					if fits && converted && !bothOK && needsLoad(wr, want) {
						ok, known, free := heapRoom(wr, o.FollowerCost[want]+followerSlack)
						if known && !ok || !known && outfitHere {
							fits, ffolFails = false, 3 // pas d'autre essai sur cette carte, sans bruit
							trace.Printf("suiveur de l'ami %04X pas chargé : place de la carte %d Ko (connue %v), tenue de l'autre sexe %v", want, free>>10, known, outfitHere)
						}
					}
					if fits && converted {
						ffolLoadedHere = true // reste en mémoire jusqu'au changement de carte
					}
					if fits {
						var f azrpc.Slot
						var err error
						keep := uint32(0)
						if haveFol {
							keep = fol.Addr
						}
						if n := wr.DropStrayFollowers(keep); n > 0 {
							lg.Printf("Pokémon qui suit l'ami : %d resté(s) en trop sur la carte, retiré(s)", n)
						}
						if at >= 0 {
							f, err = wr.SpawnFollowerAt(player, st.Zone, want, o.FieldModels[want], at)
						} else {
							f, err = wr.SpawnFollower(player, st.Zone, want, o.FieldModels[want])
						}
						switch {
						case errors.Is(err, azrpc.ErrNotCalm):
						case errors.Is(err, azrpc.ErrNotRun):
							havePlayer = false
						case errors.Is(err, azrpc.ErrNoRoom):
							fullZone, fullSet = st.Zone, true
							lg.Printf("%v : l'ami et les Pokémon qui suivent ne sont pas affichés sur cette carte", err)
						case err != nil:
							ffolFails++
							lg.Printf("Pokémon qui suit l'ami impossible ici : %v", err)
						default:
							ffol, haveFFol, ffolModel, ffolTrail, ffolHidden = f, true, want, trail{}, false
							lg.Printf("Pokémon qui suit l'ami créé (modèle %04X)", want)
						}
					}
					followerMu.Unlock()
				}
				if haveFFol {
					if !visible || onFiches || hideAnims[fanim] {
						// Ami parti, sur sa monture ou à la nage : rangé sous le sol, sans bruit.
						if !ffolHidden {
							wr.PlaceGhost(ffol, hiddenPos(st.Pos), 0)
							ffolHidden = true
						}
					} else {
						if ffolHidden {
							ffolHidden, ffolTrail = false, trail{}
						}
						ffolTrail.push(fpos, fyaw)
						if p, y, ok := ffolTrail.behind(); ok {
							wr.PlaceGhost(ffol, p, y)
						}
						a := uint16(2)
						if fanim == 4 || fanim == 5 {
							a = fanim
						} else if runAnims[fanim] {
							a = 5
						}
						if a != ffolAnim && time.Since(ffolAnimTry) > time.Second {
							ffolAnimTry = time.Now()
							if err := wr.SetAnim(ffol, a); err == nil {
								ffolAnim = a
							}
						}
					}
				}
			}
		}
		if time.Since(lastTrace) >= time.Second {
			lastTrace = time.Now()
			trace.Printf("pilote ami %d : zone %d pos (%.0f, %.0f, %.0f) anim %d, calme %v, combat %v, fantôme %v (créé %v, emplacement %d), suiveur %v, suiveur de l'ami %v",
				o.Friend+1, st.Zone, st.Pos[0], st.Pos[1], st.Pos[2], st.Anim, quiet, battle.in, haveGhost, created, ghost.Index, haveFol, haveFFol)
		}
		if time.Since(lastInfo) > 10*time.Second {
			lastInfo = time.Now()
			lg.Printf("zone %d pos (%.0f, %.0f, %.0f) anim %d, %d écritures du fantôme", st.Zone, st.Pos[0], st.Pos[1], st.Pos[2], st.Anim, ghostWrites)
		}
		time.Sleep(4 * time.Millisecond)
	}
	return nil
}

// followerMu : à 3 ou 4 joueurs, les pilotes (un par ami) chargent des modèles de suiveur dans la même
// table du jeu ; la place choisie et la mémoire vérifiée doivent rester vraies jusqu'à la création.
var followerMu sync.Mutex

func dist2(a, b [3]float32) float32 {
	dx, dz := a[0]-b[0], a[2]-b[2]
	return dx*dx + dz*dz
}

// applyBlock (Soul Link, expérimental, jamais essayé dans le vrai jeu) : remet à 0 les PV des Pokémon
// de la liste SLBLOCK. Seulement si le joueur marche dans le décor depuis moins de 1,5 s : jamais en
// combat (l'équipe y est une copie que le jeu réécrit à la fin), ni dans un menu ou pendant une
// sauvegarde (le joueur ne marche pas). Envoie SLAPPLIED <ec> après chaque écriture.
func applyBlock(rd *azrpc.Client, mons []azrpc.Mon, mu *sync.Mutex, block *map[uint32]bool, lastMove time.Time, lastWarned map[uint32]bool, lg *log.Logger, send func(string)) []azrpc.Mon {
	mu.Lock()
	b := *block
	mu.Unlock()
	if len(b) == 0 || time.Since(lastMove) > 1500*time.Millisecond {
		return mons
	}
	for i, m := range mons {
		if !b[m.EC] || m.HP == 0 {
			continue
		}
		// Jamais le dernier Pokémon valide : se promener sans aucun Pokémon en état de combattre est un
		// état que le jeu ne produit pas lui-même (rencontre dans les herbes non essayée).
		valid := 0
		for _, o := range mons {
			if o.HP > 0 && !o.Egg && !b[o.EC] {
				valid++
			}
		}
		if valid == 0 {
			if !lastWarned[m.EC] {
				lastWarned[m.EC] = true
				lg.Printf("Soul Link : %s n'est pas bloqué, c'est votre dernier Pokémon valide", m.Name)
				send(fmt.Sprintf("SLLAST %08X", m.EC))
			}
			continue
		}
		if old, ok, err := rd.ZeroHP(m.EC); err == nil && ok {
			lg.Printf("Soul Link : %s mis à 0 PV", m.Name)
			mons[i].HP = 0
			send(fmt.Sprintf("SLAPPLIED %08X %d", m.EC, old))
		}
	}
	return mons
}

// applyRestore (paires strictes) : rend ses PV à un Pokémon tenu à 0 PV dont le partenaire est revenu
// (liste SLRESTORE <ec>:<pv> ...), avec les mêmes précautions que applyBlock. Chaque Pokémon n'est
// soigné qu'une fois : il sort de la liste, le compagnon le note revenu en voyant ses PV.
func applyRestore(rd *azrpc.Client, mons []azrpc.Mon, mu *sync.Mutex, restore map[uint32]uint16, lastMove time.Time, lg *log.Logger) []azrpc.Mon {
	if time.Since(lastMove) > 1500*time.Millisecond {
		return mons
	}
	mu.Lock()
	defer mu.Unlock()
	for i, m := range mons {
		want, ok := restore[m.EC]
		if !ok {
			continue
		}
		delete(restore, m.EC)
		if hp, done, err := rd.RestoreHP(m.EC, want); err == nil && done {
			lg.Printf("Soul Link : %s retrouve ses PV (%d), son partenaire est revenu", m.Name, hp)
			mons[i].HP = hp
		}
	}
	return mons
}

// Place dans le tas de la carte (mesures du Mac du 02/12) : tenue d'un ami de l'autre sexe 2513 Ko ; un
// suiveur converti, son poids plus environ 30 Ko. Le jeu se fige si un modèle dépasse le plus grand bloc
// libre. Marges : la tenue a tenu avec 220 Ko restants (Neuvartault, essais du Mac) ; les suiveurs,
// chargés après, gardent 256 Ko pour ce que le jeu charge lui-même.
const (
	outfitHeapNeed = 2513<<10 + 128<<10
	followerSlack  = 30<<10 + 256<<10
)

// heapRoom : vrai si le tas de la carte a un bloc libre d'au moins need octets ; known faux si le tas
// est illisible (on garde alors la règle simple : jamais tenue de l'autre sexe et suiveur de l'ami).
func heapRoom(wr *azrpc.Client, need int) (ok, known bool, free int) {
	free, err := wr.MapHeapLargest()
	if err != nil {
		return false, false, 0
	}
	return free >= need, true, free
}

// needsLoad : le modèle devra être chargé (pas déjà en mémoire sur cette carte).
func needsLoad(wr *azrpc.Client, model uint16) bool {
	res, err := wr.ResidentModels()
	return err != nil || !res[model]
}
