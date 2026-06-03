package proxy

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// newClient returns an http.Client that routes all traffic through the given
// proxy server.
func newClient(t *testing.T, proxyURL string) *http.Client {
	t.Helper()
	u, err := url.Parse(proxyURL)
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(u),
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
}

// TestHTTPForward verifies plain HTTP requests are forwarded upstream and the
// response is streamed back to the client.
func TestHTTPForward(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "hello %s", r.URL.Path)
	}))
	defer backend.Close()

	proxySrv := httptest.NewServer(New())
	defer proxySrv.Close()

	resp, err := newClient(t, proxySrv.URL).Get(backend.URL + "/world")
	if err != nil {
		t.Fatalf("request through proxy failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if got, want := string(body), "hello /world"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

// TestConnectTunnel verifies HTTPS traffic is tunneled via the CONNECT method.
func TestConnectTunnel(t *testing.T) {
	backend := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "secure hello")
	}))
	defer backend.Close()

	proxySrv := httptest.NewServer(New())
	defer proxySrv.Close()

	resp, err := newClient(t, proxySrv.URL).Get(backend.URL) // https:// -> CONNECT
	if err != nil {
		t.Fatalf("CONNECT request through proxy failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if got, want := string(body), "secure hello"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

// TestRejectsNonProxyRequest ensures a direct (non-absolute-URI) request is
// rejected with a helpful 400 rather than being mishandled.
func TestRejectsNonProxyRequest(t *testing.T) {
	proxySrv := httptest.NewServer(New())
	defer proxySrv.Close()

	resp, err := http.Get(proxySrv.URL + "/") // direct request, not via proxy
	if err != nil {
		t.Fatalf("direct request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

// TestHopHeadersStripped ensures hop-by-hop headers are not leaked upstream.
func TestHopHeadersStripped(t *testing.T) {
	var gotConnHeader, gotCustomHop string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotConnHeader = r.Header.Get("Proxy-Connection")
		gotCustomHop = r.Header.Get("X-Hop")
	}))
	defer backend.Close()

	proxySrv := httptest.NewServer(New())
	defer proxySrv.Close()

	req, _ := http.NewRequest(http.MethodGet, backend.URL, nil)
	req.Header.Set("Proxy-Connection", "keep-alive")
	// Mark X-Hop as hop-by-hop via the Connection header.
	req.Header.Set("Connection", "X-Hop")
	req.Header.Set("X-Hop", "secret")

	resp, err := newClient(t, proxySrv.URL).Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp.Body.Close()

	if gotConnHeader != "" {
		t.Errorf("Proxy-Connection leaked upstream: %q", gotConnHeader)
	}
	if gotCustomHop != "" {
		t.Errorf("connection-listed hop header X-Hop leaked upstream: %q", gotCustomHop)
	}
}

// TestXForwardedFor ensures the client IP is recorded for forwarded requests.
func TestXForwardedFor(t *testing.T) {
	var xff string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		xff = r.Header.Get("X-Forwarded-For")
	}))
	defer backend.Close()

	proxySrv := httptest.NewServer(New())
	defer proxySrv.Close()

	resp, err := newClient(t, proxySrv.URL).Get(backend.URL)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	resp.Body.Close()

	if !strings.HasPrefix(xff, "127.0.0.1") {
		t.Errorf("X-Forwarded-For = %q, want it to start with client IP", xff)
	}
}
