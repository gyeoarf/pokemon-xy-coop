// Package bench : mesure réelle de la latence à travers le tunnel (ou en direct).
package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/hub"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/journal"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/peer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/tunnel"
)

type Stats struct {
	Count int     `json:"count"`
	P50   float64 `json:"p50_ms"`
	P95   float64 `json:"p95_ms"`
	P99   float64 `json:"p99_ms"`
	Max   float64 `json:"max_ms"`
	Mean  float64 `json:"mean_ms"`
}

func summarize(samples []time.Duration) Stats {
	if len(samples) == 0 {
		return Stats{}
	}
	ms := make([]float64, len(samples))
	var sum float64
	for i, d := range samples {
		ms[i] = float64(d.Microseconds()) / 1000
		sum += ms[i]
	}
	sort.Float64s(ms)
	q := func(p float64) float64 { return ms[int(math.Min(float64(len(ms)-1), p*float64(len(ms))))] }
	return Stats{Count: len(ms), P50: q(0.50), P95: q(0.95), P99: q(0.99), Max: ms[len(ms)-1], Mean: sum / float64(len(ms))}
}

type Report struct {
	Mode           string    `json:"mode"` // "local", "tunnel", "join"
	OS             string    `json:"os"`
	URL            string    `json:"url,omitempty"`
	Start          time.Time `json:"start"`
	DurationS      float64   `json:"duration_s"`
	TunnelSetupS   float64   `json:"tunnel_setup_s,omitempty"`
	RTT            Stats     `json:"rtt_client_host"`                    // ping client -> hôte -> client
	OneWay         *Stats    `json:"one_way_player_to_player,omitempty"` // état A -> hôte -> B (même horloge)
	StatesSent     int       `json:"states_sent,omitempty"`
	StatesReceived int       `json:"states_received,omitempty"`
	EventsSent     int       `json:"events_sent"`
	EventsReceived int       `json:"events_received"`
	Reconnects     int64     `json:"reconnects"`
	Errors         []string  `json:"errors,omitempty"`
}

type Options struct {
	Tunnel   bool
	JoinURL  string // si non vide : on mesure seulement vers un hôte distant
	Duration time.Duration
	Rate     int // états par seconde
	OS       string
	Progress io.Writer
}

func newClient(url, name string, logger *log.Logger) *peer.Client {
	j, _ := journal.Open("")
	return &peer.Client{URL: url, Journal: j, Log: logger,
		Hello: proto.Hello{App: "coop-bench", PeerID: fmt.Sprintf("bench-%s-%d", name, time.Now().UnixNano()), Name: name}}
}

func Run(ctx context.Context, o Options, logger *log.Logger) (*Report, error) {
	rep := &Report{OS: o.OS, Start: time.Now()}
	var mu sync.Mutex
	var rtts, oneway []time.Duration
	addErr := func(s string) {
		mu.Lock()
		if len(rep.Errors) < 50 {
			rep.Errors = append(rep.Errors, time.Now().Format("15:04:05")+" "+s)
		}
		mu.Unlock()
	}

	url := o.JoinURL
	if url == "" {
		hj, _ := journal.Open("")
		h := hub.New("bench-host", hj, log.New(io.Discard, "", 0))
		addr, err := h.Listen(ctx, "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		url = "ws://" + addr + "/ws"
		rep.Mode = "local"
		if o.Tunnel {
			rep.Mode = "tunnel"
			t0 := time.Now()
			tun, err := tunnel.Start(ctx, logger, "http://"+addr)
			if err != nil {
				return nil, err
			}
			defer tun.Close()
			if err := tunnel.WaitReachable(ctx, tun.URL, 90*time.Second); err != nil {
				return nil, err
			}
			rep.TunnelSetupS = time.Since(t0).Seconds()
			url, _ = peer.NormalizeURL(tun.URL)
			logger.Printf("tunnel prêt en %.1f s : %s", rep.TunnelSetupS, tun.URL)
		}
	} else {
		rep.Mode = "join"
		var err error
		url, err = peer.NormalizeURL(url)
		if err != nil {
			return nil, err
		}
	}
	rep.URL = url

	a := newClient(url, "A", logger)
	a.CB.OnRTT = func(d time.Duration) { mu.Lock(); rtts = append(rtts, d); mu.Unlock() }
	a.CB.OnDisconnected = func(err error) { addErr(fmt.Sprintf("A déconnecté : %v", err)) }
	var b *peer.Client
	if rep.Mode != "join" {
		b = newClient(url, "B", logger)
		b.CB.OnState = func(from string, s proto.State) {
			if s.SentNs != 0 {
				mu.Lock()
				oneway = append(oneway, time.Duration(time.Now().UnixNano()-s.SentNs))
				rep.StatesReceived++
				mu.Unlock()
			}
		}
		b.CB.OnEvent = func(ev proto.Event) { mu.Lock(); rep.EventsReceived++; mu.Unlock() }
		b.CB.OnDisconnected = func(err error) { addErr(fmt.Sprintf("B déconnecté : %v", err)) }
	}

	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go a.Run(cctx)
	if b != nil {
		go b.Run(cctx)
	}
	// attendre la connexion
	deadline := time.Now().Add(30 * time.Second)
	for !(a.Connected() && (b == nil || b.Connected())) {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("connexion impossible à %s en 30 s", url)
		}
		time.Sleep(100 * time.Millisecond)
	}

	rate := o.Rate
	if rate <= 0 {
		rate = 20
	}
	tick := time.NewTicker(time.Second / time.Duration(rate))
	defer tick.Stop()
	progress := time.NewTicker(30 * time.Second)
	defer progress.Stop()
	end := time.After(o.Duration)
	start := time.Now()
	i := 0
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-end:
			break loop
		case <-progress.C:
			mu.Lock()
			s := summarize(rtts)
			mu.Unlock()
			if o.Progress != nil {
				fmt.Fprintf(o.Progress, "  %3.0f s : RTT p50 %.0f ms, p95 %.0f ms, max %.0f ms, reconnexions %d\n",
					time.Since(start).Seconds(), s.P50, s.P95, s.Max, a.Reconnects.Load())
			}
		case <-tick.C:
			i++
			z := uint16(i % 500)
			a.SendState(proto.State{Zone: &z, SentNs: time.Now().UnixNano()})
			rep.StatesSent++
			if i%rate == 0 { // un événement fiable par seconde
				a.Emit("bench", map[string]int{"i": i})
				rep.EventsSent++
			}
		}
	}
	time.Sleep(2 * time.Second) // laisser arriver les derniers messages
	rep.DurationS = time.Since(start).Seconds()
	mu.Lock()
	rep.RTT = summarize(rtts)
	if b != nil {
		s := summarize(oneway)
		rep.OneWay = &s
	}
	mu.Unlock()
	rep.Reconnects = a.Reconnects.Load()
	if b != nil {
		rep.Reconnects += b.Reconnects.Load()
	}
	return rep, nil
}

func (r *Report) Print(w io.Writer) {
	fmt.Fprintf(w, "\n=== Résultat (%s, %s) ===\n", r.Mode, r.OS)
	if r.TunnelSetupS > 0 {
		fmt.Fprintf(w, "Mise en place du tunnel : %.1f s\n", r.TunnelSetupS)
	}
	fmt.Fprintf(w, "Durée : %.0f s\n", r.DurationS)
	fmt.Fprintf(w, "Aller-retour joueur <-> hôte : p50 %.1f ms | p95 %.1f ms | p99 %.1f ms | max %.1f ms (%d mesures)\n",
		r.RTT.P50, r.RTT.P95, r.RTT.P99, r.RTT.Max, r.RTT.Count)
	if r.OneWay != nil {
		loss := 0.0
		if r.StatesSent > 0 {
			loss = 100 * (1 - float64(r.StatesReceived)/float64(r.StatesSent))
		}
		fmt.Fprintf(w, "Aller simple joueur A -> joueur B : p50 %.1f ms | p95 %.1f ms | p99 %.1f ms | max %.1f ms\n",
			r.OneWay.P50, r.OneWay.P95, r.OneWay.P99, r.OneWay.Max)
		fmt.Fprintf(w, "États : %d envoyés, %d reçus (%.2f %% perdus)\n", r.StatesSent, r.StatesReceived, loss)
		fmt.Fprintf(w, "Événements fiables : %d envoyés, %d reçus\n", r.EventsSent, r.EventsReceived)
	}
	fmt.Fprintf(w, "Reconnexions : %d\n", r.Reconnects)
	for _, e := range r.Errors {
		fmt.Fprintf(w, "  ! %s\n", e)
	}
}

func (r *Report) WriteJSON(path string) error {
	b, _ := json.MarshalIndent(r, "", "  ")
	return os.WriteFile(path, b, 0o644)
}
