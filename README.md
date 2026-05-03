# Go API Gateway
A production-style API Gateway built in Go, supporting load balancing, circuit breaking, rate limiting, retries, service discovery, and observability.
---
## Features
- Reverse Proxy using `httputil.ReverseProxy`
- Load Balancing
  - Round Robin (atomic counter)
  - Least Connections (mutex-protected state)
- Circuit Breaker
  - Closed / Open / Half-Open state machine
  - Failure tracking with cooldown and probe requests
- Rate Limiting
  - Distributed token bucket using Redis + Lua (atomic)
- Retry & Timeout
  - Exponential backoff with jitter
  - Context-based request timeout
- Service Discovery
  - Dynamic backend registration via etcd
  - Watch-based updates (no restart needed)
- Observability
  - Prometheus metrics (QPS, latency, limiter, breaker)
  - Grafana dashboards
- Containerized via Docker Compose
---
## Architecture
- client → Gateway → Load Balancer → Circuit Breaker → Rate Limiter → Retry → Backend Services  
                      ↓  
                   Prometheus → Grafana  
                      ↓  
                    Redis (rate limit)  
                      ↓  
                    etcd (service discovery)
---

## Quick Start

```bash
docker compose up --build
```

Services:

- Gateway: http://localhost:8080
- Grafana: http://localhost:3000 (admin / admin)

---

## Load Testing

```bash
brew install wrk
./scripts/benchmark.sh
```

Example result:

```text
Requests/sec: ~25,000+
p99 latency: ~45ms
```

---

## Key Design Decisions

- Round Robin uses `atomic` for a single shared counter.
- Least Connections uses `mutex` because it needs to read, compare, and update connection counts as one critical section.
- Redis Lua Script ensures atomic token bucket updates across Gateway instances.
- Buffered response writer enables safe retries without partially writing failed responses to the client.
- Circuit breaker prevents cascading failures when a backend becomes unhealthy.

---

## Project Structure

```text
cmd/gateway/          # Gateway entrypoint
cmd/mockservice/      # Mock backend service
internal/proxy/       # Reverse proxy, timeout, retry, and request handling
internal/balancer/    # Round Robin and Least Connections load balancing
internal/breaker/     # Circuit breaker state machine
internal/ratelimiter/ # Redis token bucket rate limiter
internal/retry/       # Exponential backoff and jitter
```

---

## What This Project Demonstrates

- High-concurrency request handling in Go using goroutines.
- Load balancing across multiple backend services.
- Resilience patterns including circuit breaking, timeout, retry, and fallback.
- Distributed rate limiting with Redis and Lua scripting.
- Dynamic service discovery using etcd.
- Observability with Prometheus metrics and Grafana dashboards.
- Performance benchmarking with wrk.

