package schedule

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/logger"
)

// TaskFunc is the callback executed by a scheduled task.
type TaskFunc func(ctx context.Context) error

// Task represents a fluent scheduled job definition.
type Task struct {
	Name               string
	Fn                 TaskFunc
	interval           time.Duration
	dailyAt            string // "HH:MM"
	withoutOverlapping bool
	lastRun            time.Time
}

var (
	mu    sync.Mutex
	tasks []*Task
)

// Call registers a new scheduled task and returns it for fluent configuration.
func Call(name string, fn TaskFunc) *Task {
	t := &Task{
		Name:     name,
		Fn:       fn,
		interval: time.Minute,
	}
	mu.Lock()
	tasks = append(tasks, t)
	mu.Unlock()
	return t
}

func (t *Task) Every(d time.Duration) *Task {
	if d > 0 {
		t.interval = d
	}
	return t
}

func (t *Task) EveryMinute() *Task      { return t.Every(time.Minute) }
func (t *Task) EveryFiveMinutes() *Task { return t.Every(5 * time.Minute) }
func (t *Task) Hourly() *Task           { return t.Every(time.Hour) }

func (t *Task) DailyAt(hhmm string) *Task {
	t.dailyAt = hhmm
	t.interval = 24 * time.Hour
	return t
}

func (t *Task) WithoutOverlapping() *Task {
	t.withoutOverlapping = true
	return t
}

// Clear removes all registered tasks (useful in tests).
func Clear() {
	mu.Lock()
	tasks = nil
	mu.Unlock()
}

// Tasks returns a snapshot of registered tasks.
func Tasks() []*Task {
	mu.Lock()
	defer mu.Unlock()
	out := make([]*Task, len(tasks))
	copy(out, tasks)
	return out
}

// RunDue executes all tasks that are due at the given timestamp (or time.Now() if omitted).
func RunDue(ctx context.Context, nowOpt ...time.Time) int {
	now := time.Now()
	if len(nowOpt) > 0 {
		now = nowOpt[0]
	}

	mu.Lock()
	list := append([]*Task(nil), tasks...)
	mu.Unlock()

	ran := 0
	for _, t := range list {
		if !t.isDue(now) {
			continue
		}
		if t.withoutOverlapping {
			lock, ok, err := config.AcquireLock("schedule:"+t.Name, 5*time.Minute)
			if err != nil || !ok {
				continue
			}
			defer lock.Release()
		}

		t.lastRun = now
		ran++
		if t.Fn != nil {
			if err := t.Fn(ctx); err != nil {
				logger.Errorf("scheduled task %q failed: %v", t.Name, err)
			}
		}
	}
	return ran
}

func (t *Task) isDue(now time.Time) bool {
	if t.dailyAt != "" {
		if now.Format("15:04") != t.dailyAt {
			return false
		}
		if !t.lastRun.IsZero() && t.lastRun.Format("2006-01-02 15:04") == now.Format("2006-01-02 15:04") {
			return false
		}
		return true
	}
	if t.lastRun.IsZero() {
		return true
	}
	return now.Sub(t.lastRun) >= t.interval
}

// Work runs the scheduler loop until ctx is canceled.
func Work(ctx context.Context, tick ...time.Duration) error {
	interval := 30 * time.Second
	if len(tick) > 0 && tick[0] > 0 {
		interval = tick[0]
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	RunDue(ctx)
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-ticker.C:
			RunDue(ctx, now)
		}
	}
}

// ListFormatted returns a human-readable summary of scheduled tasks.
func ListFormatted() []string {
	list := Tasks()
	out := make([]string, 0, len(list))
	for _, t := range list {
		sched := fmt.Sprintf("every %s", t.interval)
		if t.dailyAt != "" {
			sched = "daily at " + t.dailyAt
		}
		out = append(out, fmt.Sprintf("%s (%s)", t.Name, sched))
	}
	return out
}
