package discovery

import (
	"context"
	"fmt"
	"log"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// Watcher reads and watches the backend list from etcd.
type Watcher struct {
	client *clientv3.Client
}

func NewWatcher(etcdAddr string) (*Watcher, error) {
	client, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{etcdAddr},
		DialTimeout: 5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("connect etcd: %w", err)
	}
	return &Watcher{client: client}, nil
}

// List returns all currently registered backend URLs.
func (w *Watcher) List(ctx context.Context) ([]string, error) {
	resp, err := w.client.Get(ctx, keyPrefix, clientv3.WithPrefix())
	if err != nil {
		return nil, fmt.Errorf("etcd get: %w", err)
	}
	urls := make([]string, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		urls = append(urls, string(kv.Value))
	}
	return urls, nil
}

// Watch blocks and calls onChange with the full backend list on every change.
// Run in a goroutine; stops when ctx is cancelled.
func (w *Watcher) Watch(ctx context.Context, onChange func([]string)) {
	watchCh := w.client.Watch(ctx, keyPrefix, clientv3.WithPrefix())

	for {
		select {
		case <-ctx.Done():
			return
		case resp, ok := <-watchCh:
			if !ok {
				log.Printf("[watcher] watch channel closed")
				return
			}
			if resp.Err() != nil {
				log.Printf("[watcher] watch error: %v", resp.Err())
				continue
			}
			backends, err := w.List(ctx)
			if err != nil {
				log.Printf("[watcher] list failed: %v", err)
				continue
			}
			log.Printf("[watcher] backends updated: %v", backends)
			onChange(backends)
		}
	}
}

func (w *Watcher) Close() error {
	return w.client.Close()
}
