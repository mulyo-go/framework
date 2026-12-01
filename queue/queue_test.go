package queue

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestQueueMemoryRetryFailedAndRetryFailed(t *testing.T) {
	SetDriver(DriverMemory)
	defer SetDriver("")

	attempts := 0
	Register("test:job", func(ctx context.Context, payload []byte) error {
		attempts++
		var data map[string]bool
		_ = json.Unmarshal(payload, &data)
		if data["should_fail"] && attempts <= 2 {
			return errors.New("temporary failure")
		}
		return nil
	})

	ctx := context.Background()
	if err := Dispatch(ctx, "test:job", map[string]bool{"should_fail": true}, 2); err != nil {
		t.Fatalf("Dispatch failed: %v", err)
	}

	// Attempt 1 -> fails & requeues
	ok, err := ProcessNext(ctx)
	if !ok || err == nil {
		t.Fatalf("expected 1st attempt to fail and requeue, ok=%v err=%v", ok, err)
	}
	// Attempt 2 -> fails & moves to failed
	ok, err = ProcessNext(ctx)
	if !ok || err == nil {
		t.Fatalf("expected 2nd attempt to fail permanently, ok=%v err=%v", ok, err)
	}

	failed, err := FailedJobs(ctx)
	if err != nil || len(failed) != 1 {
		t.Fatalf("expected 1 failed job, got %d err=%v", len(failed), err)
	}

	// Retry failed -> now attempts=3 so handler succeeds
	retried, err := RetryFailed(ctx, failed[0].ID)
	if err != nil || retried != 1 {
		t.Fatalf("expected 1 retried job, got %d err=%v", retried, err)
	}

	ok, err = ProcessNext(ctx)
	if !ok || err != nil {
		t.Fatalf("expected retried job to succeed, ok=%v err=%v", ok, err)
	}
}
