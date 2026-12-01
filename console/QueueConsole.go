package console

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/queue"
)

type QueueWorkConsole struct{}
type QueueFailedConsole struct{}
type QueueRetryConsole struct{}

func init() {
	Register(&QueueWorkConsole{})
	Register(&QueueFailedConsole{})
	Register(&QueueRetryConsole{})
}

func (c *QueueWorkConsole) Name() string        { return "queue:work" }
func (c *QueueWorkConsole) Aliases() []string   { return nil }
func (c *QueueWorkConsole) Usage() string       { return "" }
func (c *QueueWorkConsole) Description() string { return "start processing jobs on the queue" }

func (c *QueueWorkConsole) Run(args []string) error {
	config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Printf("⚙️  Queue worker started (driver: %s). Press Ctrl+C to stop.\n", queue.Driver())
	return queue.Work(ctx)
}

func (c *QueueFailedConsole) Name() string        { return "queue:failed" }
func (c *QueueFailedConsole) Aliases() []string   { return nil }
func (c *QueueFailedConsole) Usage() string       { return "" }
func (c *QueueFailedConsole) Description() string { return "list all failed queue jobs" }

func (c *QueueFailedConsole) Run(args []string) error {
	config.Load()
	jobs, err := queue.FailedJobs(context.Background())
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		fmt.Println("No failed jobs.")
		return nil
	}
	for _, j := range jobs {
		fmt.Printf("- [%s] %s (attempts=%d) err=%s\n", j.ID, j.Name, j.Attempts, j.LastError)
	}
	return nil
}

func (c *QueueRetryConsole) Name() string        { return "queue:retry" }
func (c *QueueRetryConsole) Aliases() []string   { return nil }
func (c *QueueRetryConsole) Usage() string       { return "[job_id...]" }
func (c *QueueRetryConsole) Description() string { return "retry failed queue jobs" }

func (c *QueueRetryConsole) Run(args []string) error {
	config.Load()
	count, err := queue.RetryFailed(context.Background(), args...)
	if err != nil {
		return err
	}
	fmt.Printf("🔄 Re-queued %d failed job(s).\n", count)
	return nil
}
