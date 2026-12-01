package schedule

import (
	"context"
	"testing"
	"time"
)

func TestScheduleRunDueAndDailyAt(t *testing.T) {
	Clear()
	defer Clear()

	ran := 0
	Call("heartbeat", func(ctx context.Context) error {
		ran++
		return nil
	}).EveryMinute().WithoutOverlapping()

	Call("nightly", func(ctx context.Context) error {
		ran += 10
		return nil
	}).DailyAt("02:30")

	t1 := time.Date(2026, 12, 1, 2, 30, 0, 0, time.Local)
	if count := RunDue(context.Background(), t1); count != 2 || ran != 11 {
		t.Fatalf("expected 2 tasks (ran=11) at 02:30, got count=%d ran=%d", count, ran)
	}

	// Running again at same minute should not re-trigger either task
	if count := RunDue(context.Background(), t1.Add(10*time.Second)); count != 0 {
		t.Fatalf("expected 0 tasks within same minute, got %d", count)
	}

	// 1 minute later, heartbeat runs again but nightly does not
	if count := RunDue(context.Background(), t1.Add(time.Minute)); count != 1 || ran != 12 {
		t.Fatalf("expected 1 task (ran=12) at 02:31, got count=%d ran=%d", count, ran)
	}
}
