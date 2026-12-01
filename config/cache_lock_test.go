package config

import (
	"errors"
	"testing"
	"time"
)

func TestCacheRememberAndFlush(t *testing.T) {
	mc := NewMemoryCache()
	defer mc.Close()
	Cache = mc

	calls := 0
	val1, err := CacheRemember("k1", time.Minute, func() (string, error) {
		calls++
		return "hello", nil
	})
	if err != nil || val1 != "hello" || calls != 1 {
		t.Fatalf("unexpected first CacheRemember: val=%q err=%v calls=%d", val1, err, calls)
	}

	val2, err := CacheRemember("k1", time.Minute, func() (string, error) {
		calls++
		return "world", nil
	})
	if err != nil || val2 != "hello" || calls != 1 {
		t.Fatalf("expected cached value without calling loader: val=%q err=%v calls=%d", val2, err, calls)
	}

	// Error from loader should not cache
	_, err = CacheRemember("k_err", time.Minute, func() (string, error) {
		return "", errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected error from loader")
	}
	if _, ok := Cache.Get("k_err"); ok {
		t.Fatal("error result should not be cached")
	}

	if err := CacheFlush(); err != nil {
		t.Fatalf("CacheFlush failed: %v", err)
	}
	if _, ok := Cache.Get("k1"); ok {
		t.Fatal("expected k1 to be cleared after CacheFlush")
	}
}

func TestAcquireLockAndRelease(t *testing.T) {
	RedisClient = nil

	lock1, ok, err := AcquireLock("job:1", 5*time.Second)
	if err != nil || !ok || lock1 == nil {
		t.Fatalf("expected lock1 acquired, got ok=%v err=%v", ok, err)
	}

	_, ok2, err := AcquireLock("job:1", 5*time.Second)
	if err != nil || ok2 {
		t.Fatalf("expected second lock acquisition to fail while held, got ok=%v err=%v", ok2, err)
	}

	lock1.Release()

	lock3, ok3, err := AcquireLock("job:1", 5*time.Second)
	if err != nil || !ok3 || lock3 == nil {
		t.Fatalf("expected lock3 acquired after release, got ok=%v err=%v", ok3, err)
	}
	lock3.Release()
}

func TestSQLiteDatabaseConnection(t *testing.T) {
	t.Setenv("DB_CONNECTIONS", "sqlite_test")
	t.Setenv("DB_DEFAULT", "sqlite_test")
	t.Setenv("DB_SQLITE_TEST_DRIVER", "sqlite")
	t.Setenv("DB_SQLITE_TEST_PATH", ":memory:")

	InitDatabases()
	db := DB("sqlite_test")
	if db == nil {
		t.Fatal("expected sqlite_test DB connection to be initialized")
	}
	var one int
	if err := db.Raw("SELECT 1").Scan(&one).Error; err != nil || one != 1 {
		t.Fatalf("expected SELECT 1 = 1, got %d err=%v", one, err)
	}
}
