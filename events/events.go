package events

import (
	"context"
	"sync"
)

// Listener handles a dispatched event payload.
type Listener func(ctx context.Context, payload interface{}) error

var (
	mu        sync.RWMutex
	listeners = make(map[string][]Listener)
)

// Listen registers a listener for the named event.
func Listen(event string, fn Listener) {
	if event == "" || fn == nil {
		return
	}
	mu.Lock()
	listeners[event] = append(listeners[event], fn)
	mu.Unlock()
}

// Dispatch invokes all registered listeners synchronously in registration order.
func Dispatch(ctx context.Context, event string, payload interface{}) error {
	mu.RLock()
	list := append([]Listener(nil), listeners[event]...)
	mu.RUnlock()

	for _, fn := range list {
		if err := fn(ctx, payload); err != nil {
			return err
		}
	}
	return nil
}

// DispatchAsync invokes all registered listeners in background goroutines.
func DispatchAsync(ctx context.Context, event string, payload interface{}) {
	mu.RLock()
	list := append([]Listener(nil), listeners[event]...)
	mu.RUnlock()

	for _, fn := range list {
		listener := fn
		go func() {
			_ = listener(ctx, payload)
		}()
	}
}

// Clear removes listeners for the specified events, or all listeners if no names are given.
func Clear(events ...string) {
	mu.Lock()
	defer mu.Unlock()
	if len(events) == 0 {
		listeners = make(map[string][]Listener)
		return
	}
	for _, e := range events {
		delete(listeners, e)
	}
}
