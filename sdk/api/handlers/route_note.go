package handlers

import (
	"context"
	"sync"
)

// RouteNote records the provider and model chosen by a model router plugin so the
// HTTP handler can tell the client which model is answering.
type RouteNote struct {
	mu       sync.Mutex
	provider string
	model    string
}

type routeNoteKey struct{}

// WithRouteNote returns a context that collects the model router decision.
func WithRouteNote(ctx context.Context) (context.Context, *RouteNote) {
	if ctx == nil {
		ctx = context.Background()
	}
	note := &RouteNote{}
	return context.WithValue(ctx, routeNoteKey{}, note), note
}

// Get returns the routed provider and model, or empty strings when no router handled the request.
func (n *RouteNote) Get() (provider, model string) {
	if n == nil {
		return "", ""
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.provider, n.model
}

func recordRouteNote(ctx context.Context, provider, model string) {
	if ctx == nil {
		return
	}
	note, _ := ctx.Value(routeNoteKey{}).(*RouteNote)
	if note == nil {
		return
	}
	note.mu.Lock()
	defer note.mu.Unlock()
	if note.model == "" {
		note.provider, note.model = provider, model
	}
}
