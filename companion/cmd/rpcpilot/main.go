// rpcpilot : tient le rôle du plugin sur le lien local, en passant par le serveur RPC d'Azahar.
//
//   - lit zone, position, orientation et animation du joueur et les envoie au compagnon (POS) ;
//   - reçoit la position de l'ami (GHOST) et la fait jouer par un personnage de la carte.
//
// Prototype de l'étape 1. Limites connues : le fantôme glisse (pas d'animation de marche) et
// emprunte un PNJ de la carte (de préférence un PNJ au modèle du héros, sinon un passant).
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

type sample struct {
	t    time.Time
	zone uint16
	pos  [3]float32
	yaw  float32
}

func main() {
	rpcAddr := flag.String("rpc", azrpc.DefaultAddr, "serveur RPC d'Azahar")
	link := flag.String("compagnon", "127.0.0.1:47810", "lien local du compagnon")
	hz := flag.Int("hz", 20, "positions envoyées par seconde")
	delay := flag.Duration("retard", 150*time.Millisecond, "retard d'affichage du fantôme (interpolation)")
	ghostMode := flag.String("fantome", "auto", "auto, aucun, ou numéro d'emplacement du PNJ à emprunter")
	flag.Parse()
	lg := log.New(os.Stderr, "[rpcpilot] ", log.Ltime)

	rd, err := azrpc.Dial(*rpcAddr) // lectures
	if err != nil {
		lg.Fatal(err)
	}
	wr, _ := azrpc.Dial(*rpcAddr) // écritures du fantôme
	tid, err := rd.SelectGame()
	if err != nil {
		lg.Fatal(err)
	}
	wr.SelectGame()
	lg.Printf("jeu %016X trouvé dans Azahar", tid)

	var mu sync.Mutex
	var buf []sample
	hidden := true
	var conn net.Conn
	send := func(s string) {
		mu.Lock()
		c := conn
		mu.Unlock()
		if c != nil {
			c.Write([]byte(s + "\n"))
		}
	}

	// Lien local : connexion (et reconnexion) au compagnon, réception des lignes.
	go func() {
		for {
			c, err := net.Dial("tcp", *link)
			if err != nil {
				time.Sleep(2 * time.Second)
				continue
			}
			mu.Lock()
			conn = c
			mu.Unlock()
			fmt.Fprintf(c, "HELLO 1 %016X 0\n", tid)
			lg.Printf("relié au compagnon %s", *link)
			sc := bufio.NewScanner(c)
			for sc.Scan() {
				f := strings.Fields(sc.Text())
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
			mu.Lock()
			conn = nil
			hidden = true
			buf = nil
			mu.Unlock()
			lg.Printf("compagnon déconnecté, nouvelle tentative...")
			time.Sleep(2 * time.Second)
		}
	}()

	var player, ghost azrpc.Slot
	havePlayer, haveGhost := false, false
	var ghostWrites int
	lastPos := time.Time{}
	lastInfo := time.Now()
	for {
		// (Re)trouver le joueur et le fantôme après un changement de carte.
		if !havePlayer || !rd.Alive(player) || (haveGhost && !rd.Alive(ghost)) {
			havePlayer, haveGhost = false, false
			sl, err := rd.Slots()
			if err != nil {
				lg.Printf("%v", err)
				time.Sleep(time.Second)
				continue
			}
			for _, s := range sl {
				if s.EventID == 0xFF {
					player, havePlayer = s, true
				}
			}
			if !havePlayer {
				time.Sleep(50 * time.Millisecond) // carte en cours de chargement
				continue
			}
			if n, err := strconv.Atoi(*ghostMode); err == nil {
				for _, s := range sl {
					if s.Index == n && s.EventID != 0xFF {
						ghost, haveGhost = s, true
					}
				}
			} else if *ghostMode == "auto" {
				for _, s := range sl { // 1er choix : un PNJ au modèle du héros
					if s.EventID != 0xFF && s.Model == 2 && !haveGhost {
						ghost, haveGhost = s, true
					}
				}
				for _, s := range sl { // sinon un passant
					if s.EventID != 0xFF && s.MoveCode == 0x2F && !haveGhost {
						ghost, haveGhost = s, true
					}
				}
			}
			if haveGhost {
				lg.Printf("carte chargée : joueur en %d, fantôme = emplacement %d (modèle %d)", player.Index, ghost.Index, ghost.Model)
			} else {
				lg.Printf("carte chargée : joueur en %d, aucun personnage à emprunter ici", player.Index)
			}
		}

		st, err := rd.Player(player)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if time.Since(lastPos) >= time.Second/time.Duration(*hz) {
			lastPos = time.Now()
			send(fmt.Sprintf("POS %d %.2f %.2f %.2f %.4f %d", st.Zone, st.Pos[0], st.Pos[1], st.Pos[2], st.Yaw, st.Anim))
		}

		// Fantôme : position de l'ami il y a « retard », interpolée entre deux messages.
		if haveGhost {
			mu.Lock()
			target := time.Now().Add(-*delay)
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
			var zone uint16
			if show {
				switch {
				case a != nil && b != nil && a.zone == b.zone && b.t.Sub(a.t) < 500*time.Millisecond:
					w := float32(target.Sub(a.t)) / float32(b.t.Sub(a.t))
					for i := 0; i < 3; i++ {
						pos[i] = a.pos[i] + (b.pos[i]-a.pos[i])*w
					}
					yaw, zone = a.yaw, a.zone
				case a != nil:
					pos, yaw, zone = a.pos, a.yaw, a.zone
				default:
					pos, yaw, zone = b.pos, b.yaw, b.zone
				}
			}
			mu.Unlock()
			// L'ami n'apparaît que s'il est sur la même carte ; sinon on laisse le PNJ tranquille.
			if show && zone == st.Zone {
				if err := wr.MoveGhost(ghost, pos, yaw); err == nil {
					ghostWrites++
				}
			}
		}
		if time.Since(lastInfo) > 10*time.Second {
			lastInfo = time.Now()
			lg.Printf("zone %d pos (%.0f, %.0f, %.0f) anim %d, %d écritures du fantôme", st.Zone, st.Pos[0], st.Pos[1], st.Pos[2], st.Anim, ghostWrites)
		}
		time.Sleep(4 * time.Millisecond)
	}
}
