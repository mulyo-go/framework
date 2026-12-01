package config

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type CacheStore interface {
	Set(key string, value interface{}, ttl time.Duration) error
	Get(key string) (interface{}, bool)
	Delete(key string) error
}

type memoryItem struct {
	value      interface{}
	expiration time.Time
}

type MemoryCache struct {
	mu       sync.RWMutex
	items    map[string]memoryItem
	stop     chan struct{}
	stopOnce sync.Once
}

var Cache CacheStore
var SessionCache CacheStore

func NewMemoryCache() *MemoryCache {
	mc := &MemoryCache{
		items: make(map[string]memoryItem),
		stop:  make(chan struct{}),
	}
	// Jalankan cleanup goroutine tiap 1 menit
	go mc.cleanup()
	return mc
}

// Close menghentikan background cleanup goroutine pada MemoryCache.
func (m *MemoryCache) Close() {
	m.stopOnce.Do(func() {
		close(m.stop)
	})
}

func (m *MemoryCache) cleanup() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-ticker.C:
			m.mu.Lock()
			now := time.Now()
			for key, item := range m.items {
				if now.After(item.expiration) {
					delete(m.items, key)
				}
			}
			m.mu.Unlock()
		}
	}
}

func (m *MemoryCache) Set(key string, value interface{}, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[key] = memoryItem{
		value:      value,
		expiration: time.Now().Add(ttl),
	}
	return nil
}

func (m *MemoryCache) Get(key string) (interface{}, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	item, ok := m.items[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(item.expiration) {
		return nil, false
	}
	return item.value, true
}

func (m *MemoryCache) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, key)
	return nil
}

type RedisCache struct {
	client *redis.Client
}

func (r *RedisCache) Set(key string, value interface{}, ttl time.Duration) error {
	if RedisClient == nil {
		return nil
	}
	ctx := context.Background()
	return r.client.Set(ctx, key, value, ttl).Err()
}

func (r *RedisCache) Get(key string) (interface{}, bool) {
	if RedisClient == nil {
		return nil, false
	}
	ctx := context.Background()
	val, err := r.client.Get(ctx, key).Result()
	if err != nil {
		return nil, false
	}
	return val, true
}

func (r *RedisCache) Delete(key string) error {
	if RedisClient == nil {
		return nil
	}
	ctx := context.Background()
	return r.client.Del(ctx, key).Err()
}

func InitCache() {
	if RedisClient != nil {
		Cache = &RedisCache{client: RedisClient}
	} else {
		Cache = NewMemoryCache()
	}

	// Session cache terpisah
	if RedisSessionClient != nil {
		SessionCache = &RedisCache{client: RedisSessionClient}
	} else if Cache != nil {
		SessionCache = Cache // fallback ke cache utama
	} else {
		SessionCache = NewMemoryCache()
	}
}

// Clear removes all items from MemoryCache (no-op on nil).
func (m *MemoryCache) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items = make(map[string]memoryItem)
}

// CacheRemember retrieves a cached value by key, or computes, caches, and returns it via loader.
func CacheRemember[T any](key string, ttl time.Duration, loader func() (T, error)) (T, error) {
	if Cache != nil {
		if raw, ok := Cache.Get(key); ok {
			if typed, ok := raw.(T); ok {
				return typed, nil
			}
		}
	}
	val, err := loader()
	if err != nil {
		return val, err
	}
	if Cache != nil {
		_ = Cache.Set(key, val, ttl)
	}
	return val, nil
}

// CacheRememberForever caches a computed value with a long-lived TTL (365 days).
func CacheRememberForever[T any](key string, loader func() (T, error)) (T, error) {
	return CacheRemember(key, 365*24*time.Hour, loader)
}

// CacheFlush clears the active cache store (MemoryCache or Redis FlushDB).
func CacheFlush() error {
	switch c := Cache.(type) {
	case *MemoryCache:
		c.Clear()
	case *RedisCache:
		if c.client != nil {
			return c.client.FlushDB(context.Background()).Err()
		}
	}
	return nil
}

// CacheLock represents an acquired atomic lock (Redis SET NX or in-memory fallback).
type CacheLock struct {
	key   string
	token string
	redis *redis.Client
}

var (
	memLocksMu sync.Mutex
	memLocks   = make(map[string]time.Time)
)

// AcquireLock attempts to acquire a named distributed/local lock for the given TTL.
// Returns (lock, true, nil) on success or (nil, false, nil) if already locked.
func AcquireLock(key string, ttl time.Duration) (*CacheLock, bool, error) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	lockKey := "lock:" + key

	if RedisClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		ok, err := RedisClient.SetNX(ctx, lockKey, token, ttl).Result()
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return nil, false, nil
		}
		return &CacheLock{key: lockKey, token: token, redis: RedisClient}, true, nil
	}

	now := time.Now()
	memLocksMu.Lock()
	defer memLocksMu.Unlock()
	if exp, exists := memLocks[lockKey]; exists && now.Before(exp) {
		return nil, false, nil
	}
	memLocks[lockKey] = now.Add(ttl)
	return &CacheLock{key: lockKey, token: token}, true, nil
}

// Release frees the acquired lock safely.
func (l *CacheLock) Release() {
	if l == nil {
		return
	}
	if l.redis != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		const luaRelease = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`
		_ = l.redis.Eval(ctx, luaRelease, []string{l.key}, l.token).Err()
		return
	}
	memLocksMu.Lock()
	delete(memLocks, l.key)
	memLocksMu.Unlock()
}
