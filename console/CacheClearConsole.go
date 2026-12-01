package console

import (
	"fmt"

	"github.com/mulyo-go/framework/config"
)

type CacheClearConsole struct{}

func init() {
	Register(&CacheClearConsole{})
}

func (c *CacheClearConsole) Name() string        { return "cache:clear" }
func (c *CacheClearConsole) Aliases() []string   { return []string{"cache-clear"} }
func (c *CacheClearConsole) Usage() string       { return "" }
func (c *CacheClearConsole) Description() string { return "flush the application cache" }

func (c *CacheClearConsole) Run(args []string) error {
	config.Load()
	if err := config.CacheFlush(); err != nil {
		return fmt.Errorf("failed to flush cache: %w", err)
	}
	fmt.Println("✅ Application cache cleared successfully.")
	return nil
}
