package seeder

import (
	"sync"
	"testing"
)

func TestGetRegisteredSeedersNoDeadlock(t *testing.T) {
	Register("AlphaSeeder", nil)
	Register("BetaSeeder", nil)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = GetRegisteredSeeders()
		}()
		go func() {
			defer wg.Done()
			Register("ConcurrentSeeder", nil)
		}()
	}
	wg.Wait()

	// Ensure RunSeeders returns error cleanly for missing seeder without deadlock
	if err := RunSeeders(nil, "DoesNotExistSeeder"); err == nil {
		t.Fatal("expected error for unknown seeder")
	}
}
