// Package discovery handles service registration and discovery via etcd.
package discovery

import (
	"context"
	"fmt"
	"log"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

const (
	keyPrefix = "/apigateway/backends/"
	leaseTTL  = 10 // seconds
)

// Registry registers a service instance in etcd with a TTL lease.
// If the process crashes, the lease expires and the key is automatically removed.
type Registry struct {
	client  *clientv3.Client
	leaseID clientv3.LeaseID
}

func NewRegistry(etcdAddr string) (*Registry, error) {
	client, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{etcdAddr},
		DialTimeout: 5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("connect etcd: %w", err)
	}
	return &Registry{client: client}, nil
}

// Register writes the backend URL to etcd under a TTL lease and starts background keepalive.
func (r *Registry) Register(ctx context.Context, backendURL string) error {
	resp, err := r.client.Grant(ctx, leaseTTL)
	if err != nil {
		return fmt.Errorf("grant lease: %w", err)
	}
	r.leaseID = resp.ID

	key := keyPrefix + stripScheme(backendURL)
	_, err = r.client.Put(ctx, key, backendURL, clientv3.WithLease(r.leaseID))
	if err != nil {
		return fmt.Errorf("put key: %w", err)
	}

	log.Printf("[registry] registered %s (lease: %x)", backendURL, r.leaseID)

	keepAliveCh, err := r.client.KeepAlive(ctx, r.leaseID)
	if err != nil {
		return fmt.Errorf("keepalive: %w", err)
	}

	go func() {
		for range keepAliveCh {
		}
		log.Printf("[registry] keepalive stopped for %s", backendURL)
	}()

	return nil
}

// Deregister revokes the lease immediately, removing the key from etcd.
func (r *Registry) Deregister(ctx context.Context) error {
	if r.leaseID == 0 {
		return nil
	}
	_, err := r.client.Revoke(ctx, r.leaseID)
	return err
}

func (r *Registry) Close() error {
	return r.client.Close()
}

func stripScheme(url string) string {
	for _, prefix := range []string{"http://", "https://"} {
		if len(url) > len(prefix) && url[:len(prefix)] == prefix {
			return url[len(prefix):]
		}
	}
	return url
}
