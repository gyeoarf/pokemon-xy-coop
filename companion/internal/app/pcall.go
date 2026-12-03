package app

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/azrpc"
)

// Étape 3b du plan « ami dans le plugin » (par défaut ; COOP_CREATION_PLUGIN=0 pour la couper) : les
// créations sont faites par le plugin avec ses données (ligne PCALL), recopiées dans sa mémoire juste
// avant l'appel, dans le fil du jeu. Le RPC d'Azahar ne peut pas écrire dans la mémoire du plugin.

type pcallReply struct {
	status, result, why uint32
}

type pcalls struct {
	mu   sync.Mutex
	seq  uint32
	wait map[uint32]chan pcallReply
}

// pluginCall : azrpc.PluginCall par le lien local.
func (p *Player) pluginCall(flag byte, fn uint32, args [4]uint32, buf []byte, rel []uint32) (uint32, error) {
	pc := &p.pcalls
	pc.mu.Lock()
	pc.seq++
	seq := pc.seq
	if pc.wait == nil {
		pc.wait = map[uint32]chan pcallReply{}
	}
	ch := make(chan pcallReply, 1)
	pc.wait[seq] = ch
	pc.mu.Unlock()
	defer func() {
		pc.mu.Lock()
		delete(pc.wait, seq)
		pc.mu.Unlock()
	}()
	data := "-"
	if len(buf) > 0 {
		data = hex.EncodeToString(buf)
	}
	offs := "-"
	if len(rel) > 0 {
		s := make([]string, len(rel))
		for i, r := range rel {
			s[i] = strconv.Itoa(int(r))
		}
		offs = strings.Join(s, ",")
	}
	p.br.SendRaw(fmt.Sprintf("PCALL %d %d %08X %08X %08X %08X %08X %s %s", seq, flag, fn, args[0], args[1], args[2], args[3], data, offs))
	select {
	case r := <-ch:
		switch r.status {
		case 0:
			return r.result, nil
		case 4:
			return 0, azrpc.ErrNotCalm
		}
		return 0, fmt.Errorf("%w (plugin : rejet %d)", azrpc.ErrNotRun, r.why)
	case <-time.After(3 * time.Second):
		return 0, fmt.Errorf("%w (plugin : pas de réponse)", azrpc.ErrNotRun)
	}
}

// pcallDone : ligne PCALLED <n°> <état> <résultat hex> <raison> du plugin.
func (p *Player) pcallDone(args []string) {
	if len(args) < 4 {
		return
	}
	seq, _ := strconv.ParseUint(args[0], 10, 32)
	st, _ := strconv.ParseUint(args[1], 10, 32)
	res, _ := strconv.ParseUint(args[2], 16, 32)
	why, _ := strconv.ParseUint(args[3], 10, 32)
	pc := &p.pcalls
	pc.mu.Lock()
	ch := pc.wait[uint32(seq)]
	pc.mu.Unlock()
	if ch != nil {
		select {
		case ch <- pcallReply{uint32(st), uint32(res), uint32(why)}:
		default:
		}
	}
}
