// Package tunnel : lance un « quick tunnel » Cloudflare (sans compte) vers le serveur local.
//
// cloudflared est un logiciel libre (Apache-2.0) de Cloudflare. S'il n'est pas déjà installé,
// le compagnon télécharge la version officielle depuis GitHub, une seule fois, dans le
// dossier cache de l'utilisateur. Limites connues des quick tunnels (doc Cloudflare) :
// lien différent à chaque lancement, 200 requêtes simultanées max, pas d'UDP,
// prévu pour « test et développement ».
package tunnel

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/netx"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proc"
)

var urlRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

type Tunnel struct {
	URL string // https://xxxx.trycloudflare.com
	cmd *exec.Cmd
}

func (t *Tunnel) Close() {
	if t.cmd != nil && t.cmd.Process != nil {
		t.cmd.Process.Kill()
		t.cmd.Wait()
	}
}

func exeName() string {
	if runtime.GOOS == "windows" {
		return "cloudflared.exe"
	}
	return "cloudflared"
}

func cacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "pokemon-xy-coop")
}

// Find cherche cloudflared : à côté du compagnon, dans le PATH, puis dans le cache.
func Find() string {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), exeName())
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p
	}
	p := filepath.Join(cacheDir(), exeName())
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func downloadURL() (string, bool, error) {
	base := "https://github.com/cloudflare/cloudflared/releases/latest/download/"
	arch := runtime.GOARCH
	switch runtime.GOOS {
	case "windows":
		if arch != "amd64" && arch != "386" && arch != "arm64" {
			break
		}
		if arch == "arm64" {
			arch = "amd64" // tourne en émulation sous Windows ARM
		}
		return base + "cloudflared-windows-" + arch + ".exe", false, nil
	case "darwin":
		return base + "cloudflared-darwin-" + arch + ".tgz", true, nil
	case "linux":
		return base + "cloudflared-linux-" + arch, false, nil
	}
	return "", false, fmt.Errorf("plateforme non prise en charge : %s/%s", runtime.GOOS, runtime.GOARCH)
}

// Ensure renvoie le chemin de cloudflared, en le téléchargeant si besoin.
func Ensure(logger *log.Logger) (string, error) {
	if p := Find(); p != "" {
		return p, nil
	}
	u, isTgz, err := downloadURL()
	if err != nil {
		return "", err
	}
	logger.Printf("téléchargement de cloudflared (une seule fois) : %s", u)
	resp, err := http.Get(u)
	if err != nil {
		return "", fmt.Errorf("téléchargement de cloudflared impossible : %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("téléchargement de cloudflared : HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(cacheDir(), 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(cacheDir(), exeName())
	tmp := dst + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", err
	}
	var src io.Reader = resp.Body
	if isTgz {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			f.Close()
			return "", err
		}
		tr := tar.NewReader(gz)
		found := false
		for {
			h, err := tr.Next()
			if err != nil {
				break
			}
			if filepath.Base(h.Name) == "cloudflared" {
				found = true
				src = tr
				break
			}
		}
		if !found {
			f.Close()
			return "", fmt.Errorf("archive cloudflared inattendue")
		}
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// Start lance le tunnel vers localURL (ex. http://127.0.0.1:47800) et attend le lien public.
func Start(ctx context.Context, logger *log.Logger, localURL string) (*Tunnel, error) {
	bin, err := Ensure(logger)
	if err != nil {
		return nil, err
	}
	// --config vide : un ~/.cloudflared/config.yml existant empêcherait le quick tunnel.
	cmd := proc.CommandContext(ctx, bin, "tunnel", "--no-autoupdate", "--config", nullConfig(), "--url", localURL)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	t := &Tunnel{cmd: cmd}
	found := make(chan string, 1)
	registered := make(chan struct{}, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			// « api.trycloudflare.com » apparaît dans les messages d'erreur : ce n'est pas un lien.
			if m := urlRe.FindString(line); m != "" && m != "https://api.trycloudflare.com" {
				select {
				case found <- m:
				default:
				}
			}
			if strings.Contains(line, "Registered tunnel connection") {
				select {
				case registered <- struct{}{}:
				default:
				}
			}
			if os.Getenv("COOP_DEBUG_TUNNEL") != "" {
				logger.Printf("[cloudflared] %s", line)
			}
		}
	}()
	select {
	case t.URL = <-found:
	case <-time.After(45 * time.Second):
		t.Close()
		return nil, fmt.Errorf("cloudflared n'a pas donné de lien en 45 s (réseau bloqué ?)")
	case <-ctx.Done():
		t.Close()
		return nil, ctx.Err()
	}
	select {
	case <-registered:
	case <-time.After(30 * time.Second):
		logger.Printf("attention : connexion du tunnel non confirmée, on continue")
	}
	return t, nil
}

// WaitReachable attend que le lien public réponde (le nom DNS met parfois quelques secondes).
func WaitReachable(ctx context.Context, publicURL string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := netx.HTTPClient(5 * time.Second)
	// Laisser le temps au nom DNS d'exister avant la première question (cache négatif).
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(3 * time.Second):
	}
	var last error
	for time.Now().Before(deadline) {
		resp, err := client.Get(publicURL + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return nil
			}
			last = fmt.Errorf("HTTP %d", resp.StatusCode)
		} else {
			last = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("lien public injoignable après %s : %v", timeout, last)
}

func nullConfig() string {
	p := filepath.Join(cacheDir(), "cloudflared-empty.yml")
	os.MkdirAll(cacheDir(), 0o755)
	if _, err := os.Stat(p); err != nil {
		os.WriteFile(p, []byte("# vide : quick tunnel\n"), 0o644)
	}
	return p
}
