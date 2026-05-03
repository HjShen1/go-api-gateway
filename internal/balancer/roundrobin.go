package balancer

import (
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
)

// RoundRobin distributes requests evenly across backends in order.
type RoundRobin struct {
	mu       sync.RWMutex
	backends []Backend
	counter  atomic.Uint64
}

func NewRoundRobin(addrs []string) (*RoundRobin, error) {
	if len(addrs) == 0 {
		return nil, errors.New("roundrobin: no backends provided")
	}
	rr := &RoundRobin{}
	rr.SetBackends(addrs)
	return rr, nil
}

func (rr *RoundRobin) Next(_ *http.Request) (*Backend, error) {
	rr.mu.RLock()
	defer rr.mu.RUnlock()

	if len(rr.backends) == 0 {
		return nil, errors.New("roundrobin: no backends available")
	}

	idx := rr.counter.Add(1) - 1
	b := rr.backends[idx%uint64(len(rr.backends))]
	return &b, nil
}

func (rr *RoundRobin) SetBackends(addrs []string) {
	backends := make([]Backend, len(addrs))
	for i, addr := range addrs {
		backends[i] = Backend{URL: addr}
	}
	rr.mu.Lock()
	defer rr.mu.Unlock()
	rr.backends = backends
}
