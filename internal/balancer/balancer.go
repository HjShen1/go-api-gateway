package balancer

import "net/http"

// Backend represents a single downstream service instance.
type Backend struct {
	URL string
}

// Balancer selects a backend for each incoming request.
type Balancer interface {
	Next(r *http.Request) (*Backend, error)
}

// Updatable is implemented by balancers that support dynamic backend updates.
type Updatable interface {
	SetBackends(addrs []string)
}
