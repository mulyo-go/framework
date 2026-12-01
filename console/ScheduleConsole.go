package console

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/schedule"
)

type ScheduleRunConsole struct{}
type ScheduleWorkConsole struct{}

func init() {
	Register(&ScheduleRunConsole{})
	Register(&ScheduleWorkConsole{})
}

func (c *ScheduleRunConsole) Name() string        { return "schedule:run" }
func (c *ScheduleRunConsole) Aliases() []string   { return nil }
func (c *ScheduleRunConsole) Usage() string       { return "" }
func (c *ScheduleRunConsole) Description() string { return "run all due scheduled tasks once" }

func (c *ScheduleRunConsole) Run(args []string) error {
	config.Load()
	ran := schedule.RunDue(context.Background())
	fmt.Printf("✅ Executed %d scheduled task(s).\n", ran)
	return nil
}

func (c *ScheduleWorkConsole) Name() string        { return "schedule:work" }
func (c *ScheduleWorkConsole) Aliases() []string   { return nil }
func (c *ScheduleWorkConsole) Usage() string       { return "" }
func (c *ScheduleWorkConsole) Description() string { return "start the schedule worker daemon" }

func (c *ScheduleWorkConsole) Run(args []string) error {
	config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Println("⏱️  Schedule worker started. Press Ctrl+C to stop.")
	return schedule.Work(ctx)
}
