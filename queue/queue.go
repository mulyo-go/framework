package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/logger"
)

// Handler processes a queued job payload.
type Handler func(ctx context.Context, payload []byte) error

// JobMessage represents a serialized queued job.
type JobMessage struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Payload     []byte    `json:"payload"`
	Attempts    int       `json:"attempts"`
	MaxAttempts int       `json:"max_attempts"`
	LastError   string    `json:"last_error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	FailedAt    time.Time `json:"failed_at,omitempty"`
}

const (
	DriverSync   = "sync"
	DriverMemory = "memory"
	DriverRedis  = "redis"

	redisQueueKey  = "mulyo:queue:default"
	redisFailedKey = "mulyo:queue:failed"
)

var (
	regMu    sync.RWMutex
	handlers = make(map[string]Handler)

	drvMu  sync.RWMutex
	driver = ""

	memMu     sync.Mutex
	memQueue  []JobMessage
	memFailed []JobMessage
)

// Register binds a job name to its handler function.
func Register(name string, fn Handler) {
	if name == "" || fn == nil {
		return
	}
	regMu.Lock()
	handlers[name] = fn
	regMu.Unlock()
}

// SetDriver overrides the queue driver ("sync", "memory", or "redis").
func SetDriver(d string) {
	drvMu.Lock()
	driver = strings.ToLower(strings.TrimSpace(d))
	drvMu.Unlock()
}

// Driver returns the active queue driver.
func Driver() string {
	drvMu.RLock()
	d := driver
	drvMu.RUnlock()
	if d != "" {
		return d
	}
	envDrv := strings.ToLower(strings.TrimSpace(config.Env("QUEUE_DRIVER", "")))
	if envDrv != "" {
		return envDrv
	}
	if config.RedisClient != nil {
		return DriverRedis
	}
	return DriverMemory
}

// Dispatch enqueues (or immediately executes if sync) a job.
func Dispatch(ctx context.Context, name string, payload interface{}, maxAttempts ...int) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	attempts := 3
	if len(maxAttempts) > 0 && maxAttempts[0] > 0 {
		attempts = maxAttempts[0]
	}

	msg := JobMessage{
		ID:          newJobID(),
		Name:        name,
		Payload:     raw,
		MaxAttempts: attempts,
		CreatedAt:   time.Now(),
	}

	switch Driver() {
	case DriverSync:
		return executeJob(ctx, msg)
	case DriverDatabase:
		return dbEnqueue(msg)
	case DriverRedis:
		if config.RedisClient == nil {
			return errors.New("redis client is not initialized")
		}
		b, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		return config.RedisClient.RPush(ctx, redisQueueKey, string(b)).Err()
	default:
		memMu.Lock()
		memQueue = append(memQueue, msg)
		memMu.Unlock()
		return nil
	}
}

// ProcessNext pops and executes a single job if available. Returns true if a job was processed.
func ProcessNext(ctx context.Context) (bool, error) {
	msg, ok, err := popJob(ctx)
	if err != nil || !ok {
		return false, err
	}

	msg.Attempts++
	if err := executeJob(ctx, msg); err != nil {
		msg.LastError = err.Error()
		if msg.Attempts < msg.MaxAttempts {
			_ = requeueJob(ctx, msg)
			return true, err
		}
		msg.FailedAt = time.Now()
		_ = recordFailed(ctx, msg)
		logger.Errorf("queue job failed permanently: %s (%s): %v", msg.Name, msg.ID, err)
		return true, err
	}
	return true, nil
}

// Work continuously polls and processes queued jobs until ctx is canceled.
func Work(ctx context.Context, pollInterval ...time.Duration) error {
	interval := 500 * time.Millisecond
	if len(pollInterval) > 0 && pollInterval[0] > 0 {
		interval = pollInterval[0]
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
			processed, _ := ProcessNext(ctx)
			if !processed {
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(interval):
				}
			}
		}
	}
}

// FailedJobs returns all jobs currently in the failed queue.
func FailedJobs(ctx context.Context) ([]JobMessage, error) {
	if Driver() == DriverDatabase {
		return dbFailedJobs()
	}

	if Driver() == DriverRedis && config.RedisClient != nil {
		vals, err := config.RedisClient.LRange(ctx, redisFailedKey, 0, -1).Result()
		if err != nil {
			return nil, err
		}
		out := make([]JobMessage, 0, len(vals))
		for _, v := range vals {
			var m JobMessage
			if json.Unmarshal([]byte(v), &m) == nil {
				out = append(out, m)
			}
		}
		return out, nil
	}
	memMu.Lock()
	defer memMu.Unlock()
	out := make([]JobMessage, len(memFailed))
	copy(out, memFailed)
	return out, nil
}

// RetryFailed moves failed jobs back onto the active queue.
func RetryFailed(ctx context.Context, ids ...string) (int, error) {
	idFilter := make(map[string]bool, len(ids))
	for _, id := range ids {
		idFilter[id] = true
	}

	if Driver() == DriverDatabase {
		return dbRetryFailed(ids...)
	}

	if Driver() == DriverRedis && config.RedisClient != nil {
		vals, err := config.RedisClient.LRange(ctx, redisFailedKey, 0, -1).Result()
		if err != nil {
			return 0, err
		}
		_ = config.RedisClient.Del(ctx, redisFailedKey).Err()
		retried := 0
		for _, v := range vals {
			var m JobMessage
			if json.Unmarshal([]byte(v), &m) != nil {
				continue
			}
			if len(idFilter) == 0 || idFilter[m.ID] {
				m.Attempts = 0
				m.LastError = ""
				m.FailedAt = time.Time{}
				_ = requeueJob(ctx, m)
				retried++
			} else {
				_ = recordFailed(ctx, m)
			}
		}
		return retried, nil
	}

	memMu.Lock()
	defer memMu.Unlock()
	var remaining []JobMessage
	retried := 0
	for _, m := range memFailed {
		if len(idFilter) == 0 || idFilter[m.ID] {
			m.Attempts = 0
			m.LastError = ""
			m.FailedAt = time.Time{}
			memQueue = append(memQueue, m)
			retried++
		} else {
			remaining = append(remaining, m)
		}
	}
	memFailed = remaining
	return retried, nil
}

func executeJob(ctx context.Context, msg JobMessage) error {
	regMu.RLock()
	fn, ok := handlers[msg.Name]
	regMu.RUnlock()
	if !ok {
		return fmt.Errorf("no handler registered for job %q", msg.Name)
	}
	return fn(ctx, msg.Payload)
}

func popJob(ctx context.Context) (JobMessage, bool, error) {
	if Driver() == DriverDatabase {
		return dbPop()
	}

	if Driver() == DriverRedis && config.RedisClient != nil {
		raw, err := config.RedisClient.LPop(ctx, redisQueueKey).Result()
		if err != nil {
			return JobMessage{}, false, nil
		}
		var m JobMessage
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			return JobMessage{}, false, err
		}
		return m, true, nil
	}
	memMu.Lock()
	defer memMu.Unlock()
	if len(memQueue) == 0 {
		return JobMessage{}, false, nil
	}
	m := memQueue[0]
	memQueue = memQueue[1:]
	return m, true, nil
}

func requeueJob(ctx context.Context, msg JobMessage) error {
	if Driver() == DriverDatabase {
		return dbEnqueue(msg)
	}

	if Driver() == DriverRedis && config.RedisClient != nil {
		b, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		return config.RedisClient.RPush(ctx, redisQueueKey, string(b)).Err()
	}
	memMu.Lock()
	memQueue = append(memQueue, msg)
	memMu.Unlock()
	return nil
}

func recordFailed(ctx context.Context, msg JobMessage) error {
	if Driver() == DriverDatabase {
		return dbRecordFailed(msg)
	}

	if Driver() == DriverRedis && config.RedisClient != nil {
		b, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		return config.RedisClient.RPush(ctx, redisFailedKey, string(b)).Err()
	}
	memMu.Lock()
	memFailed = append(memFailed, msg)
	memMu.Unlock()
	return nil
}

func newJobID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
