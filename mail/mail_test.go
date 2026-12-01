package mail

import (
	"context"
	"testing"

	"github.com/mulyo-go/framework/queue"
)

func TestMailArrayDriverAndQueue(t *testing.T) {
	SetDriver(DriverArray)
	defer SetDriver("")
	ClearSent()

	queue.SetDriver(queue.DriverSync)
	defer queue.SetDriver("")

	err := Queue(context.Background(), Message{
		To:       []string{"user@example.com"},
		Subject:  "Welcome",
		HTMLBody: "<h1>Hello</h1>",
	})
	if err != nil {
		t.Fatalf("Mail.Queue failed: %v", err)
	}

	msgs := SentMessages()
	if len(msgs) != 1 || msgs[0].Subject != "Welcome" {
		t.Fatalf("expected 1 sent message, got %+v", msgs)
	}
}
