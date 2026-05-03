package proxy

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/huijiashen/apigateway/internal/balancer"
	"github.com/huijiashen/apigateway/internal/circuitbreaker"
	"github.com/huijiashen/apigateway/internal/metrics"
	"github.com/huijiashen/apigateway/internal/ratelimiter"
	"github.com/huijiashen/apigateway/internal/retry"
)

// Handler is the gateway's core HTTP handler.
// Request flow: rate limit → load balance → circuit break → forward (with retry).
type Handler struct {
	balancer       balancer.Balancer
	limiter        ratelimiter.Limiter
	mode           string
	retryCfg       retry.Config
	requestTimeout time.Duration

	breakers sync.Map // map[string]*circuitbreaker.Breaker, one per backend
	mu       sync.Mutex
	proxies  map[string]*httputil.ReverseProxy
}

func NewHandler(
	b balancer.Balancer,
	backends []string,
	limiter ratelimiter.Limiter,
	mode string,
	retryCfg retry.Config,
	requestTimeout time.Duration,
) *Handler {
	h := &Handler{
		balancer:       b,
		limiter:        limiter,
		mode:           mode,
		retryCfg:       retryCfg,
		requestTimeout: requestTimeout,
		proxies:        make(map[string]*httputil.ReverseProxy),
	}
	for _, addr := range backends {
		h.breakers.Store(addr, circuitbreaker.New(circuitbreaker.DefaultConfig))
	}
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	// Rate limiting
	if h.limiter != nil {
		key := h.rateLimitKey(r)
		allowed, err := h.limiter.Allow(key)
		if err != nil {
			log.Printf("[rate limiter] error: %v", err)
		} else if !allowed {
			log.Printf("[rate limiter] rejected key=%s", key)
			metrics.RateLimitedTotal.Inc()
			metrics.RequestsTotal.WithLabelValues("limited").Inc()
			metrics.RequestDuration.WithLabelValues("limited").Observe(time.Since(start).Seconds())
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
	}

	// Retry loop
	var lastBuf *bufWriter

	for attempt := 0; attempt < h.retryCfg.MaxAttempts; attempt++ {
		if attempt > 0 {
			wait := retry.Backoff(attempt-1, h.retryCfg)
			log.Printf("[retry] attempt %d, waiting %v", attempt+1, wait)
			time.Sleep(wait)
		}

		backend, err := h.balancer.Next(r)
		if err != nil {
			metrics.RequestsTotal.WithLabelValues("error").Inc()
			metrics.RequestDuration.WithLabelValues("error").Observe(time.Since(start).Seconds())
			http.Error(w, "no backends available", http.StatusBadGateway)
			return
		}

		breaker := h.getBreaker(backend.URL)
		if !breaker.Allow() {
			log.Printf("[circuit breaker] OPEN → fallback for %s", backend.URL)
			metrics.CircuitBreakerOpenTotal.WithLabelValues(backend.URL).Inc()
			metrics.RequestsTotal.WithLabelValues("fallback").Inc()
			metrics.RequestDuration.WithLabelValues("fallback").Observe(time.Since(start).Seconds())
			http.Error(w, "service unavailable (circuit open)", http.StatusServiceUnavailable)
			return
		}

		// Per-attempt timeout via context
		attemptCtx, cancel := context.WithTimeout(r.Context(), h.requestTimeout)
		rp, err := h.getReverseProxy(backend.URL)
		if err != nil {
			cancel()
			breaker.RecordFailure()
			continue
		}

		// Buffer the response so we can discard it on failure and retry
		buf := newBufWriter()
		rp.ServeHTTP(buf, r.WithContext(attemptCtx))
		cancel()

		if buf.statusCode < 500 {
			breaker.RecordSuccess()
			metrics.RequestsTotal.WithLabelValues("success").Inc()
			metrics.RequestDuration.WithLabelValues("success").Observe(time.Since(start).Seconds())
			buf.flush(w)
			return
		}

		breaker.RecordFailure()
		lastBuf = buf
		log.Printf("[retry] attempt %d failed (status %d) for %s (breaker: %s)",
			attempt+1, buf.statusCode, backend.URL, breaker.State())
	}

	metrics.RequestsTotal.WithLabelValues("error").Inc()
	metrics.RequestDuration.WithLabelValues("error").Observe(time.Since(start).Seconds())

	if lastBuf != nil {
		lastBuf.flush(w)
	} else {
		http.Error(w, "service unavailable after retries", http.StatusServiceUnavailable)
	}
}

// UpdateBackends is called by the etcd watcher when the backend list changes.
func (h *Handler) UpdateBackends(addrs []string) {
	if u, ok := h.balancer.(balancer.Updatable); ok {
		u.SetBackends(addrs)
	}
	for _, addr := range addrs {
		h.breakers.LoadOrStore(addr, circuitbreaker.New(circuitbreaker.DefaultConfig))
	}
}

func (h *Handler) rateLimitKey(r *http.Request) string {
	if h.mode == "ip" {
		return "ip:" + clientIP(r)
	}
	return "global"
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.SplitN(xff, ",", 2)[0])
	}
	ip := r.RemoteAddr
	if idx := strings.LastIndex(ip, ":"); idx != -1 {
		ip = ip[:idx]
	}
	return ip
}

func (h *Handler) getBreaker(backendURL string) *circuitbreaker.Breaker {
	v, _ := h.breakers.Load(backendURL)
	return v.(*circuitbreaker.Breaker)
}

func (h *Handler) getReverseProxy(rawURL string) (*httputil.ReverseProxy, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rp, ok := h.proxies[rawURL]; ok {
		return rp, nil
	}
	target, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse backend URL: %w", err)
	}
	rp := httputil.NewSingleHostReverseProxy(target)
	h.proxies[rawURL] = rp
	return rp, nil
}

// bufWriter buffers the response in memory so failed attempts can be discarded before retrying.
type bufWriter struct {
	header     http.Header
	body       bytes.Buffer
	statusCode int
}

func newBufWriter() *bufWriter {
	return &bufWriter{header: make(http.Header), statusCode: http.StatusOK}
}

func (b *bufWriter) Header() http.Header         { return b.header }
func (b *bufWriter) WriteHeader(code int)         { b.statusCode = code }
func (b *bufWriter) Write(p []byte) (int, error) { return b.body.Write(p) }

func (b *bufWriter) flush(w http.ResponseWriter) {
	for k, vals := range b.header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(b.statusCode)
	b.body.WriteTo(w)
}
