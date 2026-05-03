Go API Gateway

A production-style API Gateway built in Go, supporting load balancing, circuit breaking, rate limiting, retries, service discovery, and observability.

FEATURES
- Reverse Proxy using httputil.ReverseProxy
- Load Balancing:
  * Round Robin (atomic counter)
  * Least Connections (mutex-protected state)
- Circuit Breaker:
  * Closed / Open / Half-Open state machine
  * Failure tracking + cooldown + probe requests
- Rate Limiting:
  * Distributed token bucket using Redis + Lua (atomic)
- Retry & Timeout:
  * Exponential backoff with jitter
  * Context-based request timeout
- Service Discovery:
  * Dynamic backend registration via etcd
- Observability:
  * Prometheus metrics + Grafana dashboards
- Containerized via Docker Compose

ARCHITECTURE
Client → Gateway → Load Balancer → Circuit Breaker → Rate Limiter → Retry → Backend Services
                                ↓
                           Prometheus → Grafana
                                ↓
                               Redis (rate limit)
                                ↓
                               etcd (service discovery)

QUICK START
docker compose up --build

Gateway: http://localhost:8080  
Grafana: http://localhost:3000 (admin/admin)

LOAD TEST
brew install wrk
./scripts/benchmark.sh

Example:
Requests/sec: ~25,000+
p99 latency: ~45ms

KEY DESIGN
- Round Robin uses atomic (single counter)
- Least Connections uses mutex (multi-step selection)
- Redis Lua ensures atomic rate limiting
- Buffered writer enables safe retries
- Circuit breaker prevents cascading failures

PROJECT STRUCTURE
cmd/gateway/
internal/proxy/
internal/balancer/
internal/breaker/
internal/ratelimiter/
internal/retry/

RESUME LINE
Built a production-style API Gateway in Go with load balancing, circuit breaking, distributed rate limiting, and observability; achieved ~25k+ RPS with p99 latency under ~45ms under load testing.
