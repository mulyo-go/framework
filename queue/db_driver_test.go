package queue

import (
	"context"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestDatabaseQueueDriver(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	SetDB(db)
	SetDriver(DriverDatabase)
	defer func() {
		SetDB(nil)
		SetDriver("")
	}()

	attempts := 0
	Register("db:task", func(ctx context.Context, payload []byte) error {
		attempts++
		if attempts == 1 {
			return errors.New("fail first")
		}
		return nil
	})

	ctx := context.Background()
	if err := Dispatch(ctx, "db:task", map[string]int{"n": 1}, 1); err != nil {
		t.Fatalf("Dispatch failed: %v", err)
	}

	// 1st run fails -> moves to failed_jobs
	if ok, err := ProcessNext(ctx); !ok || err == nil {
		t.Fatalf("expected failure on 1st attempt, ok=%v err=%v", ok, err)
	}
	failed, err := FailedJobs(ctx)
	if err != nil || len(failed) != 1 {
		t.Fatalf("expected 1 failed job in DB, got %d err=%v", len(failed), err)
	}

	// Retry -> succeeds
	retried, err := RetryFailed(ctx, failed[0].ID)
	if err != nil || retried != 1 {
		t.Fatalf("RetryFailed got %d err=%v", retried, err)
	}
	if ok, err := ProcessNext(ctx); !ok || err != nil {
		t.Fatalf("expected retry to succeed, ok=%v err=%v", ok, err)
	}
}
