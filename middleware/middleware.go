package middleware

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"backend/utils"
)

type ctxKey string

func Chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type,Authorization")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				utils.WriteError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			utils.WriteError(w, http.StatusUnauthorized, "missing or invalid auth header")
			return
		}
		tokenStr := strings.TrimPrefix(auth, "Bearer ")
		claims, err := utils.ParseToken(tokenStr)
		if err != nil {
			utils.WriteError(w, http.StatusUnauthorized, "invalid token")
			return
		}
		if claims.Type != "access" {
			utils.WriteError(w, http.StatusUnauthorized, "wrong token type")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey("user_id"), claims.UserID)
		ctx = context.WithValue(ctx, ctxKey("email"), claims.Email)
		// Re-add as plain strings for retrieval simplicity
		ctx = context.WithValue(ctx, interface{}("user_id"), claims.UserID)
		ctx = context.WithValue(ctx, interface{}("email"), claims.Email)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Simple in-memory rate limiter
type rateLimiter struct {
	mu       sync.Mutex
	visitors map[string][]time.Time
	limit    int
	window   time.Duration
}

var defaultLimiter = &rateLimiter{
	visitors: make(map[string][]time.Time),
	limit:    100,
	window:   time.Minute,
}

func RateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := r.RemoteAddr
		defaultLimiter.mu.Lock()
		now := time.Now()
		times := defaultLimiter.visitors[ip]
		valid := times[:0]
		for _, t := range times {
			if now.Sub(t) < defaultLimiter.window {
				valid = append(valid, t)
			}
		}
		if len(valid) >= defaultLimiter.limit {
			defaultLimiter.mu.Unlock()
			utils.WriteError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		valid = append(valid, now)
		defaultLimiter.visitors[ip] = valid
		defaultLimiter.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}