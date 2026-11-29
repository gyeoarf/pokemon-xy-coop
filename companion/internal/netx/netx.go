// Package netx : connexion réseau robuste aux noms DNS tout neufs.
//
// Un lien trycloudflare est créé à la volée : son nom DNS existe quelques secondes après.
// Constaté sur macOS (test CI du 2026-11-29) : si le système interroge le nom trop tôt, il garde
// en cache la réponse « n'existe pas » et continue d'échouer (« no such host ») pendant plus
// de 90 s. Parade : si la résolution du système échoue, on interroge directement des
// résolveurs publics (Cloudflare 1.1.1.1, puis Google 8.8.8.8), sans passer par ce cache.
package netx

import (
	"context"
	"net"
	"net/http"
	"time"
)

var publicResolvers = []string{"1.1.1.1:53", "8.8.8.8:53", "1.0.0.1:53"}

func resolverFor(server string) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 3 * time.Second}
			return d.DialContext(ctx, network, server)
		},
	}
}

// LookupHost : résolution système, puis résolveurs publics en secours.
func LookupHost(ctx context.Context, host string) ([]string, error) {
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	if err == nil && len(addrs) > 0 {
		return addrs, nil
	}
	firstErr := err
	for _, s := range publicResolvers {
		lctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		addrs, err = resolverFor(s).LookupHost(lctx, host)
		cancel()
		if err == nil && len(addrs) > 0 {
			return addrs, nil
		}
	}
	return nil, firstErr
}

// DialContext : comme net.Dialer.DialContext, avec la résolution de secours.
func DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || net.ParseIP(host) != nil {
		return d.DialContext(ctx, network, addr)
	}
	ips, err := LookupHost(ctx, host)
	if err != nil {
		return nil, err
	}
	var last error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip, port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}

// HTTPClient : client HTTP qui utilise DialContext (le TLS garde le vrai nom d'hôte).
func HTTPClient(timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = DialContext
	return &http.Client{Timeout: timeout, Transport: tr}
}
