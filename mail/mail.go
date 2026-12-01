package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/smtp"
	"strings"
	"sync"

	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/logger"
	"github.com/mulyo-go/framework/queue"
)

const (
	DriverSMTP  = "smtp"
	DriverLog   = "log"
	DriverArray = "array"

	MailQueueJob = "mulyo:mail:send"
)

// Message represents an outgoing email.
type Message struct {
	From     string   `json:"from,omitempty"`
	FromName string   `json:"from_name,omitempty"`
	To       []string `json:"to"`
	Subject  string   `json:"subject"`
	HTMLBody string   `json:"html_body,omitempty"`
	TextBody string   `json:"text_body,omitempty"`
}

var (
	drvMu  sync.RWMutex
	driver = ""

	sentMu sync.Mutex
	sent   []Message
)

func init() {
	queue.Register(MailQueueJob, func(ctx context.Context, payload []byte) error {
		var msg Message
		if err := json.Unmarshal(payload, &msg); err != nil {
			return err
		}
		return Send(msg)
	})
}

// SetDriver overrides the mail driver ("smtp", "log", or "array").
func SetDriver(d string) {
	drvMu.Lock()
	driver = strings.ToLower(strings.TrimSpace(d))
	drvMu.Unlock()
}

// Driver returns the active mail driver.
func Driver() string {
	drvMu.RLock()
	d := driver
	drvMu.RUnlock()
	if d != "" {
		return d
	}
	if envDrv := strings.ToLower(strings.TrimSpace(config.Env("MAIL_DRIVER", ""))); envDrv != "" {
		return envDrv
	}
	if config.Env("SMTP_HOST", "") != "" {
		return DriverSMTP
	}
	return DriverLog
}

// Send delivers an email using the configured mail driver.
func Send(msg Message) error {
	if len(msg.To) == 0 {
		return errors.New("mail recipient (To) is required")
	}
	if msg.From == "" {
		msg.From = config.Env("SMTP_FROM_EMAIL", "noreply@localhost")
	}
	if msg.FromName == "" {
		msg.FromName = config.Env("SMTP_FROM_NAME", config.Env("APP_NAME", "Mulyo Go"))
	}

	switch Driver() {
	case DriverArray:
		sentMu.Lock()
		sent = append(sent, msg)
		sentMu.Unlock()
		return nil
	case DriverLog:
		logger.Infof("MAIL_LOG to=%s subject=%q", strings.Join(msg.To, ","), msg.Subject)
		return nil
	case DriverSMTP:
		return sendSMTP(msg)
	default:
		logger.Infof("MAIL_LOG to=%s subject=%q", strings.Join(msg.To, ","), msg.Subject)
		return nil
	}
}

// Queue dispatches an email to be sent asynchronously via the queue package.
func Queue(ctx context.Context, msg Message) error {
	return queue.Dispatch(ctx, MailQueueJob, msg)
}

// SentMessages returns emails captured by the "array" driver (for testing).
func SentMessages() []Message {
	sentMu.Lock()
	defer sentMu.Unlock()
	out := make([]Message, len(sent))
	copy(out, sent)
	return out
}

// ClearSent clears emails captured by the "array" driver.
func ClearSent() {
	sentMu.Lock()
	sent = nil
	sentMu.Unlock()
}

func sendSMTP(msg Message) error {
	host := strings.TrimSpace(config.Env("SMTP_HOST", ""))
	port := strings.TrimSpace(config.Env("SMTP_PORT", "587"))
	user := config.Env("SMTP_USER", "")
	pass := config.Env("SMTP_PASS", "")
	if host == "" {
		return errors.New("SMTP_HOST is not configured")
	}

	contentType := "text/plain; charset=UTF-8"
	body := msg.TextBody
	if msg.HTMLBody != "" {
		contentType = "text/html; charset=UTF-8"
		body = msg.HTMLBody
	}

	fromHeader := msg.From
	if msg.FromName != "" {
		fromHeader = fmt.Sprintf("%s <%s>", msg.FromName, msg.From)
	}

	raw := strings.Join([]string{
		"From: " + fromHeader,
		"To: " + strings.Join(msg.To, ", "),
		"Subject: " + msg.Subject,
		"MIME-Version: 1.0",
		"Content-Type: " + contentType,
		"",
		body,
	}, "\r\n")

	addr := host + ":" + port
	var auth smtp.Auth
	if user != "" {
		auth = smtp.PlainAuth("", user, pass, host)
	}
	return smtp.SendMail(addr, auth, msg.From, msg.To, []byte(raw))
}
