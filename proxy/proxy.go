// Package proxy implements a minimal HTTP/HTTPS forward proxy.
//
// It supports two modes:
//
//   - Plain HTTP: requests arrive with an absolute URI (e.g.
//     "GET http://example.com/ HTTP/1.1"). The proxy forwards the request
//     upstream and streams the response back to the client.
//   - HTTPS / arbitrary TCP: the client issues a CONNECT request. The proxy
//     opens a TCP connection to the target, replies "200 Connection
//     Established", then tunnels bytes in both directions without inspecting
//     the (encrypted) payload.
//
// The implementation depends only on the Go standard library.
package proxy

import (
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

// hopHeaders are per-connection headers that must not be forwarded to the
// upstream server or back to the client (RFC 7230 §6.1).
var hopHeaders = []string{
	"Connection",
	"Proxy-Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

// Proxy is an http.Handler that forwards HTTP requests and tunnels CONNECT
// requests. The zero value is not usable; construct one with New.
type Proxy struct {
	transport http.RoundTripper
	dialer    *net.Dialer
	logger    *log.Logger
}

// Option configures a Proxy.
type Option func(*Proxy)

// WithLogger sets the logger used for proxy-level diagnostics.
func WithLogger(l *log.Logger) Option {
	return func(p *Proxy) {
		if l != nil {
			p.logger = l
		}
	}
}

// WithDialTimeout sets the timeout used when dialing upstream targets.
func WithDialTimeout(d time.Duration) Option {
	return func(p *Proxy) {
		if d > 0 {
			p.dialer.Timeout = d
		}
	}
}

// New constructs a Proxy with sensible defaults.
func New(opts ...Option) *Proxy {
	p := &Proxy{
		dialer: &net.Dialer{Timeout: 10 * time.Second},
		logger: log.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	p.transport = &http.Transport{
		DialContext:           p.dialer.DialContext,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return p
}

// ServeHTTP dispatches to the CONNECT tunnel handler or the HTTP forwarder.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleConnect(w, r)
		return
	}
	p.handleHTTP(w, r)
}

// handleHTTP forwards a plain HTTP request to its upstream target and copies
// the response back to the client.
func (p *Proxy) handleHTTP(w http.ResponseWriter, r *http.Request) {
	if !r.URL.IsAbs() || r.URL.Host == "" {
		http.Error(w,
			"this is a forward proxy; configure your client to use it as a proxy",
			http.StatusBadRequest)
		return
	}

	outReq := r.Clone(r.Context())
	// RequestURI must be empty on client requests sent via RoundTrip.
	outReq.RequestURI = ""
	removeHopHeaders(outReq.Header)
	appendForwardedFor(outReq, r)

	resp, err := p.transport.RoundTrip(outReq)
	if err != nil {
		p.logger.Printf("upstream error for %s: %v", r.URL, err)
		http.Error(w, "proxy: upstream error: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	removeHopHeaders(resp.Header)
	copyHeader(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		p.logger.Printf("error copying response body for %s: %v", r.URL, err)
	}
}

// handleConnect establishes a bidirectional TCP tunnel for HTTPS (and any
// other CONNECT-based) traffic.
func (p *Proxy) handleConnect(w http.ResponseWriter, r *http.Request) {
	upstream, err := p.dialer.Dial("tcp", r.Host)
	if err != nil {
		p.logger.Printf("cannot reach %s: %v", r.Host, err)
		http.Error(w, "proxy: cannot reach destination: "+err.Error(), http.StatusBadGateway)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		upstream.Close()
		http.Error(w, "proxy: hijacking not supported", http.StatusInternalServerError)
		return
	}

	client, _, err := hijacker.Hijack()
	if err != nil {
		upstream.Close()
		p.logger.Printf("hijack failed for %s: %v", r.Host, err)
		return
	}

	// The connection is now ours; clear any deadlines inherited from the
	// http.Server so the tunnel is not torn down by header/idle timeouts.
	_ = client.SetDeadline(time.Time{})

	if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		client.Close()
		upstream.Close()
		return
	}

	go tunnel(client, upstream)
}

// tunnel copies data in both directions until either side closes, then closes
// both connections.
func tunnel(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		// Unblock the peer copy by signalling EOF on the other half.
		if c, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = c.CloseWrite()
		}
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	<-done
	a.Close()
	b.Close()
}

func removeHopHeaders(h http.Header) {
	// Headers named in the Connection header are also hop-by-hop.
	for _, f := range h.Values("Connection") {
		for _, name := range strings.Split(f, ",") {
			if name = strings.TrimSpace(name); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range hopHeaders {
		h.Del(name)
	}
}

func appendForwardedFor(out, in *http.Request) {
	if host, _, err := net.SplitHostPort(in.RemoteAddr); err == nil {
		prior := out.Header.Values("X-Forwarded-For")
		if len(prior) > 0 {
			host = prior[len(prior)-1] + ", " + host
		}
		out.Header.Set("X-Forwarded-For", host)
	}
}

func copyHeader(dst, src http.Header) {
	for k, vv := range src {
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}
