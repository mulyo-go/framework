package events

import (
	"context"
	"sync/atomic"
	"testing"
)

func TestEventsDispatch(t *testing.T) {
	Clear()
	defer Clear()

	var count int32
	Listen("order.paid", func(ctx context.Context, payload interface{}) error {
		atomic.AddInt32(&count, 1)
		return nil
	})
	Listen("order.paid", func(ctx context.Context, payload interface{}) error {
		atomic.AddInt32(&count, 2)
		return nil
	})

	if err := Dispatch(context.Background(), "order.paid", map[string]int{"id": 99}); err != nil {
		t.Fatalf("Dispatch failed: %v", err)
	}
	if atomic.LoadInt32(&count) != 3 {
		t.Fatalf("expected count 3, got %d", count)
	}
}
