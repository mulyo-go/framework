package console

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mulyo-go/framework/middleware"
)

type DownConsole struct{}
type UpConsole struct{}

func init() {
	Register(&DownConsole{})
	Register(&UpConsole{})
}

func (c *DownConsole) Name() string        { return "down" }
func (c *DownConsole) Aliases() []string   { return []string{"maintenance:down"} }
func (c *DownConsole) Usage() string       { return "[-message <text>] [-secret <token>]" }
func (c *DownConsole) Description() string { return "put the application into maintenance mode" }

func (c *DownConsole) Run(args []string) error {
	fs := flag.NewFlagSet(c.Name(), flag.ContinueOnError)
	msg := fs.String("message", "Service Unavailable — Application is in maintenance mode.", "Maintenance message")
	secret := fs.String("secret", "", "Bypass secret token (?secret=... or X-Maintenance-Secret)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	downPath := filepath.FromSlash(middleware.MaintenanceFile)
	if err := os.MkdirAll(filepath.Dir(downPath), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(middleware.MaintenancePayload{
		Message: *msg,
		Secret:  *secret,
	}, "", "  ")
	if err != nil {
		return err
	}

	if err := os.WriteFile(downPath, data, 0644); err != nil {
		return err
	}

	fmt.Println("🔒 Application is now in maintenance mode.")
	if *secret != "" {
		fmt.Printf("   Bypass URL: /?secret=%s\n", *secret)
	}
	return nil
}

func (c *UpConsole) Name() string        { return "up" }
func (c *UpConsole) Aliases() []string   { return []string{"maintenance:up"} }
func (c *UpConsole) Usage() string       { return "" }
func (c *UpConsole) Description() string { return "bring the application out of maintenance mode" }

func (c *UpConsole) Run(args []string) error {
	downPath := filepath.FromSlash(middleware.MaintenanceFile)
	if err := os.Remove(downPath); err != nil {
		if os.IsNotExist(err) {
			fmt.Println("ℹ️  Application is already live.")
			return nil
		}
		return err
	}
	fmt.Println("✅ Application is now live.")
	return nil
}
