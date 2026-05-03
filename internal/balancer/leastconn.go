package balancer

import (
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
)

type lcBackend struct {
	Backend
	activeConns atomic.Int64
}

// LeastConn routes each request to the backend with the fewest active connections.
type LeastConn struct {
	mu       sync.Mutex
	backends []*lcBackend
}

func NewLeastConn(addrs []string) (*LeastConn, error) {
	if len(addrs) == 0 {
		return nil, errors.New("leastconn: no backends provided")
	}
	lc := &LeastConn{}
	lc.SetBackends(addrs)
	return lc, nil
}

func (lc *LeastConn) Next(_ *http.Request) (*Backend, error) {
	lc.mu.Lock()
	defer lc.mu.Unlock()

	if len(lc.backends) == 0 {
		return nil, errors.New("leastconn: no backends available")
	}

	pick := lc.backends[0]
	for _, b := range lc.backends[1:] {
		if b.activeConns.Load() < pick.activeConns.Load() {
			pick = b
		}
	}
	pick.activeConns.Add(1)
	return &pick.Backend, nil
}

func (lc *LeastConn) Done(url string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	for _, b := range lc.backends {
		if b.URL == url {
			b.activeConns.Add(-1)
			return
		}
	}
}

// SetBackends replaces the backend list, preserving active connection counts for existing backends.
func (lc *LeastConn) SetBackends(addrs []string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()

	existing := make(map[string]*lcBackend, len(lc.backends))
	for _, b := range lc.backends {
		existing[b.URL] = b
	}

	newBackends := make([]*lcBackend, len(addrs))
	for i, addr := range addrs {
		if old, ok := existing[addr]; ok {
			newBackends[i] = old
		} else {
			newBackends[i] = &lcBackend{Backend: Backend{URL: addr}}
		}
	}
	lc.backends = newBackends
}
