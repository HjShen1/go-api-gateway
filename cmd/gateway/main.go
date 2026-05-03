package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/huijiashen/apigateway/internal/balancer"
	"github.com/huijiashen/apigateway/internal/discovery"
	"github.com/huijiashen/apigateway/internal/metrics"
	"github.com/huijiashen/apigateway/internal/proxy"
	"github.com/huijiashen/apigateway/internal/ratelimiter"
	"github.com/huijiashen/apigateway/internal/retry"
)

func main() {
	listenAddr  := flag.String("addr", ":8080", "gateway listen address")
	metricsAddr := flag.String("metrics-addr", ":9090", "prometheus metrics listen address")
	backendsFlag := flag.String("backends", "", "comma-separated backend addresses")
	strategy    := flag.String("strategy", "roundrobin", "roundrobin | leastconn")
	etcdAddr    := flag.String("etcd-addr", "", "etcd address for service discovery")

	rateCapacity := flag.Float64("rate-capacity", 10, "token bucket capacity")
	ratePerSec   := flag.Float64("rate-per-sec", 5, "token refill rate per second")
	rateMode     := flag.String("rate-mode", "global", "global | ip")
	redisAddr    := flag.String("redis-addr", "", "redis address (empty = local in-memory)")

	timeout       := flag.Duration("timeout", 3*time.Second, "per-attempt request timeout")
	retryAttempts := flag.Int("retry-attempts", 3, "max attempts including first try")
	retryBase     := flag.Duration("retry-base", 100*time.Millisecond, "base backoff delay")
	retryMax      := flag.Duration("retry-max", 2*time.Second, "max backoff delay")

	flag.Parse()

	metrics.Register()

	// Expose /metrics on a separate port so benchmark traffic doesn't skew metrics
	go func() {
		mux := http.NewServeMux()
		mux.Handle("/metrics", promhttp.Handler())
		log.Printf("Metrics listening on %s/metrics", *metricsAddr)
		if err := http.ListenAndServe(*metricsAddr, mux); err != nil {
			log.Fatalf("metrics server exited: %v", err)
		}
	}()

	// Resolve initial backend list
	var initialAddrs []string
	if *etcdAddr != "" {
		w, err := discovery.NewWatcher(*etcdAddr)
		if err != nil {
			log.Fatalf("connect etcd: %v", err)
		}
		addrs, err := w.List(context.Background())
		if err != nil {
			log.Fatalf("list backends from etcd: %v", err)
		}
		w.Close()
		initialAddrs = addrs
		log.Printf("[discovery] initial backends: %v", initialAddrs)
	} else {
		if *backendsFlag == "" {
			*backendsFlag = "http://localhost:9001,http://localhost:9002,http://localhost:9003"
		}
		initialAddrs = strings.Split(*backendsFlag, ",")
	}

	var b balancer.Balancer
	var err error
	switch *strategy {
	case "leastconn":
		b, err = balancer.NewLeastConn(initialAddrs)
	default:
		b, err = balancer.NewRoundRobin(initialAddrs)
	}
	if err != nil {
		log.Fatalf("create balancer: %v", err)
	}

	var limiter ratelimiter.Limiter
	if *redisAddr != "" {
		limiter, err = ratelimiter.NewRedisLimiter(*redisAddr, *rateCapacity, *ratePerSec)
		if err != nil {
			log.Fatalf("connect redis: %v", err)
		}
		log.Printf("Rate limiter: Redis @ %s", *redisAddr)
	} else {
		limiter = ratelimiter.NewLocalLimiter(*rateCapacity, *ratePerSec)
		log.Printf("Rate limiter: local | capacity=%.0f | rate=%.0f/s", *rateCapacity, *ratePerSec)
	}

	retryCfg := retry.Config{
		MaxAttempts: *retryAttempts,
		BaseDelay:   *retryBase,
		MaxDelay:    *retryMax,
	}
	handler := proxy.NewHandler(b, initialAddrs, limiter, *rateMode, retryCfg, *timeout)

	if *etcdAddr != "" {
		w, err := discovery.NewWatcher(*etcdAddr)
		if err != nil {
			log.Fatalf("connect etcd for watch: %v", err)
		}
		go func() {
			defer w.Close()
			w.Watch(context.Background(), func(addrs []string) {
				handler.UpdateBackends(addrs)
				log.Printf("[discovery] updated to %d backends", len(addrs))
			})
		}()
	}

	log.Printf("Gateway listening on %s | strategy=%s | timeout=%v", *listenAddr, *strategy, *timeout)
	if err := http.ListenAndServe(*listenAddr, handler); err != nil {
		log.Fatalf("gateway exited: %v", err)
	}
}
