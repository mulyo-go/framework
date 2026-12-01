package console

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type MakeJobConsole struct{}
type MakeMailConsole struct{}
type MakeEventConsole struct{}
type MakePolicyConsole struct{}
type MakeFactoryConsole struct{}

func init() {
	Register(&MakeJobConsole{})
	Register(&MakeMailConsole{})
	Register(&MakeEventConsole{})
	Register(&MakePolicyConsole{})
	Register(&MakeFactoryConsole{})
}

func parseNameAndForce(args []string) (name string, force bool) {
	for _, a := range args {
		a = strings.TrimSpace(a)
		if a == "--force" || a == "-f" {
			force = true
		} else if !strings.HasPrefix(a, "-") && name == "" {
			name = a
		}
	}
	return name, force
}

func runSimpleScaffold(cmdName, dir, suffix string, args []string, render func(structName string) string) error {
	rawName, force := parseNameAndForce(args)
	if rawName == "" {
		PrintCommandHelp(cmdName)
		return fmt.Errorf("name is required for %s", cmdName)
	}
	structName := rawName
	if suffix != "" && !strings.HasSuffix(structName, suffix) {
		structName += suffix
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	filePath := filepath.Join(dir, structName+".go")
	if !force {
		if _, err := os.Stat(filePath); err == nil {
			return fmt.Errorf("file already exists: %s (use --force to overwrite)", filePath)
		}
	}
	if err := os.WriteFile(filePath, []byte(render(structName)), 0644); err != nil {
		return err
	}
	fmt.Printf("✅ Created %s: %s\n", cmdName, filePath)
	return nil
}

// --- make:job ---

func (c *MakeJobConsole) Name() string        { return "make:job" }
func (c *MakeJobConsole) Aliases() []string   { return []string{"make-job"} }
func (c *MakeJobConsole) Usage() string       { return "<JobName> [--force]" }
func (c *MakeJobConsole) Description() string { return "create a new queue job in app/Jobs" }

func (c *MakeJobConsole) Run(args []string) error {
	return runSimpleScaffold(c.Name(), filepath.Join("app", "Jobs"), "Job", args, func(name string) string {
		jobKey := strings.ToLower(strings.TrimSuffix(name, "Job"))
		return fmt.Sprintf(`package jobs

import (
	"context"
	"encoding/json"

	"github.com/mulyo-go/framework/queue"
)

const %sName = "%s"

type %sPayload struct {
	ID int64 `+"`json:\"id\"`"+`
}

func init() {
	queue.Register(%sName, func(ctx context.Context, raw []byte) error {
		var p %sPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		// TODO: implement job logic
		return nil
	})
}
`, name, jobKey, name, name, name)
	})
}

// --- make:mail ---

func (c *MakeMailConsole) Name() string        { return "make:mail" }
func (c *MakeMailConsole) Aliases() []string   { return []string{"make-mail"} }
func (c *MakeMailConsole) Usage() string       { return "<MailName> [--force]" }
func (c *MakeMailConsole) Description() string { return "create a new mailable builder in app/Mail" }

func (c *MakeMailConsole) Run(args []string) error {
	return runSimpleScaffold(c.Name(), filepath.Join("app", "Mail"), "Mail", args, func(name string) string {
		return fmt.Sprintf(`package mail

import (
	"context"

	fwmail "github.com/mulyo-go/framework/mail"
)

func New%s(to []string, subject string) fwmail.Message {
	return fwmail.Message{
		To:       to,
		Subject:  subject,
		HTMLBody: "<p>Hello from %s!</p>",
	}
}

func Send%s(ctx context.Context, to []string, subject string) error {
	return fwmail.Queue(ctx, New%s(to, subject))
}
`, name, name, name, name)
	})
}

// --- make:event ---

func (c *MakeEventConsole) Name() string        { return "make:event" }
func (c *MakeEventConsole) Aliases() []string   { return []string{"make-event"} }
func (c *MakeEventConsole) Usage() string       { return "<EventName> [--force]" }
func (c *MakeEventConsole) Description() string { return "create a new event listener in app/Events" }

func (c *MakeEventConsole) Run(args []string) error {
	return runSimpleScaffold(c.Name(), filepath.Join("app", "Events"), "Event", args, func(name string) string {
		eventKey := strings.ToLower(strings.TrimSuffix(name, "Event"))
		return fmt.Sprintf(`package events

import (
	"context"

	fwevents "github.com/mulyo-go/framework/events"
)

const %sName = "%s"

func init() {
	fwevents.Listen(%sName, func(ctx context.Context, payload interface{}) error {
		// TODO: handle event payload
		return nil
	})
}
`, name, eventKey, name)
	})
}

// --- make:policy ---

func (c *MakePolicyConsole) Name() string        { return "make:policy" }
func (c *MakePolicyConsole) Aliases() []string   { return []string{"make-policy"} }
func (c *MakePolicyConsole) Usage() string       { return "<PolicyName> [--force]" }
func (c *MakePolicyConsole) Description() string { return "create a new authorization policy in app/Policies" }

func (c *MakePolicyConsole) Run(args []string) error {
	return runSimpleScaffold(c.Name(), filepath.Join("app", "Policies"), "Policy", args, func(name string) string {
		resource := strings.ToLower(strings.TrimSuffix(name, "Policy"))
		return fmt.Sprintf(`package policies

import (
	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/auth"
)

func Register%s() {
	auth.DefineGate("manage-%s", func(c *gin.Context, u *auth.UserInfo, args ...interface{}) bool {
		return u != nil && u.Role == "admin"
	})
}
`, name, resource)
	})
}

// --- make:factory ---

func (c *MakeFactoryConsole) Name() string        { return "make:factory" }
func (c *MakeFactoryConsole) Aliases() []string   { return []string{"make-factory"} }
func (c *MakeFactoryConsole) Usage() string       { return "<FactoryName> [--force]" }
func (c *MakeFactoryConsole) Description() string { return "create a new model factory in database/factories" }

func (c *MakeFactoryConsole) Run(args []string) error {
	return runSimpleScaffold(c.Name(), filepath.Join("database", "factories"), "Factory", args, func(name string) string {
		return fmt.Sprintf(`package factories

import (
	"github.com/mulyo-go/framework/helper"
)

func Make%s(overrides ...map[string]interface{}) map[string]interface{} {
	data := map[string]interface{}{
		"name": "Sample " + helper.StrRandom(6),
	}
	if len(overrides) > 0 {
		for k, v := range overrides[0] {
			data[k] = v
		}
	}
	return data
}
`, name)
	})
}
