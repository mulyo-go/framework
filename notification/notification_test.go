package notification

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/mulyo-go/framework/mail"
	"github.com/mulyo-go/framework/queue"
	"github.com/mulyo-go/framework/ws"
	"gorm.io/gorm"
)

func TestMultiChannelNotification(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	SetDB(db)
	defer SetDB(nil)

	mail.SetDriver(mail.DriverArray)
	defer mail.SetDriver("")
	mail.ClearSent()

	queue.SetDriver(queue.DriverSync)
	defer queue.SetDriver("")

	hub := ws.NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)
	SetHub(hub)
	defer SetHub(nil)

	client := &ws.Client{UserID: 55}
	hub.Register(client)
	deadline := time.Now().Add(500 * time.Millisecond)
	for hub.Count() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	err = Send(ctx, Notifiable{UserID: 55, Email: "u55@example.com"}, Message{
		Title:    "Invoice Paid",
		Body:     "Your invoice #101 is paid.",
		Channels: []string{"database", "mail", "ws"},
	})
	if err != nil {
		t.Fatalf("notification.Send failed: %v", err)
	}

	var count int64
	db.Table("notifications").Where("user_id = ?", 55).Count(&count)
	if count != 1 {
		t.Fatalf("expected 1 DB notification, got %d", count)
	}
	if len(mail.SentMessages()) != 1 {
		t.Fatalf("expected 1 mail message, got %d", len(mail.SentMessages()))
	}
	select {
	case raw := <-client.Send:
		if len(raw) == 0 {
			t.Fatal("expected non-empty ws payload")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for ws notification")
	}
}
