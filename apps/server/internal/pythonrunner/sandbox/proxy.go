package sandbox

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/openpost/backend/internal/netguard"
)

const (
	proxyPort = "3128"
	// ProxyURL is the only way out of the runner's network.
	ProxyURL = "http://python-proxy:" + proxyPort

	maxTunnels        = 128
	maxTunnelDuration = 10 * time.Minute
)

// proxy opens HTTPS tunnels to public addresses and nothing else.
type proxy struct {
	dial    func(ctx context.Context, network, address string) (net.Conn, error)
	tunnels chan struct{}
}

func newProxy(resolver netguard.Resolver) *proxy {
	policy := netguard.URLPolicy{Label: "script", Resolver: resolver}
	return &proxy{dial: netguard.NewTransport(policy).DialContext, tunnels: make(chan struct{}, maxTunnels)}
}

// ServeProxy runs in its own container, between the runner and the internet.
func ServeProxy() error {
	server := &http.Server{Addr: ":" + proxyPort, Handler: newProxy(nil), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Python proxy is ready")
	return server.ListenAndServe()
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, port, err := net.SplitHostPort(r.Host)
	if r.Method != http.MethodConnect || err != nil || port != "443" {
		http.Error(w, "only HTTPS addresses are allowed", http.StatusForbidden)
		return
	}
	select {
	case p.tunnels <- struct{}{}:
		defer func() { <-p.tunnels }()
	default:
		http.Error(w, "too many open connections", http.StatusServiceUnavailable)
		return
	}
	remote, err := p.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		http.Error(w, "this address is private or cannot be reached", http.StatusBadGateway)
		return
	}
	defer remote.Close()
	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "the connection cannot be tunneled", http.StatusInternalServerError)
		return
	}
	defer client.Close()
	deadline := time.Now().Add(maxTunnelDuration)
	_ = client.SetDeadline(deadline)
	_ = remote.SetDeadline(deadline)
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	pipe := func(to io.Writer, from io.Reader) {
		_, _ = io.Copy(to, from)
		done <- struct{}{}
	}
	go pipe(remote, buffered)
	go pipe(client, remote)
	<-done
}
