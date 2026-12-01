package ws

import (
	"context"
	"testing"
	"time"
)

func TestHubRegisterSendAndBroadcast(t *testing.T) {
	hub := NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	c1 := &Client{UserID: 10, Room: "hris"}
	c2 := &Client{UserID: 20, Room: "hris"}
	hub.Register(c1)
	hub.Register(c2)

	// Wait briefly for hub goroutine to process registrations
	deadline := time.Now().Add(500 * time.Millisecond)
	for hub.Count() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if hub.Count() != 2 {
		t.Fatalf("expected 2 clients, got %d", hub.Count())
	}

	if sent := hub.SendToUser(10, map[string]string{"msg": "hi"}); sent != 1 {
		t.Fatalf("expected SendToUser=1, got %d", sent)
	}
	if sent := hub.BroadcastToRoom("hris", map[string]string{"msg": "all"}); sent != 2 {
		t.Fatalf("expected BroadcastToRoom=2, got %d", sent)
	}

	hub.Close()
}
