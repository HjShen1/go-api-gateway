package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/huijiashen/apigateway/internal/discovery"
)

func main() {
	name         := flag.String("name", "A", "service name shown in response")
	port         := flag.String("port", "9001", "port to listen on")
	etcdAddr     := flag.String("etcd-addr", "", "etcd address for service registration (empty = skip)")
	advertiseAddr := flag.String("advertise-addr", "", "URL to register in etcd (defaults to http://localhost:{port})")
	flag.Parse()

	addr := ":" + *port
	backendURL := "http://localhost:" + *port
	if *advertiseAddr != "" {
		backendURL = *advertiseAddr
	}
	serviceName := "service-" + *name

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if *etcdAddr != "" {
		registry, err := discovery.NewRegistry(*etcdAddr)
		if err != nil {
			log.Fatalf("[%s] connect etcd failed: %v", serviceName, err)
		}
		defer registry.Close()

		if err := registry.Register(ctx, backendURL); err != nil {
			log.Fatalf("[%s] register failed: %v", serviceName, err)
		}

		go func() {
			quit := make(chan os.Signal, 1)
			signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
			<-quit
			log.Printf("[%s] shutting down, deregistering...", serviceName)
			cancel()
			if err := registry.Deregister(context.Background()); err != nil {
				log.Printf("[%s] deregister error: %v", serviceName, err)
			}
			os.Exit(0)
		}()
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[%s] %s %s", serviceName, r.Method, r.URL.Path)
		fmt.Fprintf(w, "hello from %s\n", serviceName)
	})

	log.Printf("%s listening on %s", serviceName, addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("%s exited: %v", serviceName, err)
	}
}
