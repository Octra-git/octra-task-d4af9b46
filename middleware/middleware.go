// Package middleware provides small, composable HTTP middlewares for the proxy.
//
// The middlewares intentionally do not wrap http.ResponseWriter so that the
// underlying connection keeps satisfying http.Hijacker, which the CONNECT
// tunnel handler relies on.
package middleware

import (
	"log"
	"net/http"
	"time"
)

// Middleware is the standard decorator signature for http.Handler.
type Middleware func(http.Handler) http.Handler

// Chain applies middlewares to h. The first middleware in the list is the
// outermost (it runs first on the way in, last on the way out).
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// Logging records the method, target and duration of every request.
func Logging(l *log.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			next.ServeHTTP(w, r)
			target := r.Host
			if r.Method != http.MethodConnect {
				target = r.URL.String()
			}
			l.Printf("%s %s (%s)", r.Method, target, time.Since(start).Round(time.Millisecond))
		})
	}
}

// Recover turns a panic in a downstream handler into a 500 response instead of
// crashing the server.
func Recover(l *log.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					l.Printf("panic recovered: %v", rec)
					// A hijacked CONNECT connection can no longer write a
					// status; guard against a double-write panic.
					defer func() { _ = recover() }()
					http.Error(w, "proxy: internal error", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
