package notification

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/mail"
	"github.com/mulyo-go/framework/ws"
	"gorm.io/gorm"
)

// Notifiable describes the recipient of a notification.
type Notifiable struct {
	UserID int64
	Email  string
}

// Message defines a multi-channel notification payload.
type Message struct {
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	URL      string   `json:"url,omitempty"`
	Channels []string `json:"channels,omitempty"` // "database", "mail", "ws"
}

type dbNotification struct {
	ID        int64     `gorm:"primaryKey;autoIncrement"`
	UserID    int64     `gorm:"index;not null"`
	Title     string    `gorm:"size:255;not null"`
	Body      string    `gorm:"type:text"`
	URL       string    `gorm:"size:500"`
	IsRead    bool      `gorm:"default:false;index"`
	CreatedAt time.Time `gorm:"index"`
}

func (dbNotification) TableName() string { return "notifications" }

var (
	hubMu     sync.RWMutex
	activeHub *ws.Hub
	customDB  *gorm.DB
)

// SetHub binds a WebSocket Hub for real-time "ws" channel delivery.
func SetHub(hub *ws.Hub) {
	hubMu.Lock()
	activeHub = hub
	hubMu.Unlock()
}

// SetDB overrides the GORM DB used by the "database" notification channel.
func SetDB(db *gorm.DB) {
	hubMu.Lock()
	customDB = db
	hubMu.Unlock()
}

// Send dispatches a notification across all configured channels.
func Send(ctx context.Context, target Notifiable, msg Message) error {
	channels := msg.Channels
	if len(channels) == 0 {
		channels = []string{"database"}
	}

	var firstErr error
	for _, ch := range channels {
		var err error
		switch ch {
		case "database":
			err = sendDatabase(target, msg)
		case "mail":
			err = sendMail(ctx, target, msg)
		case "ws":
			sendWebSocket(target, msg)
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func sendDatabase(target Notifiable, msg Message) error {
	if target.UserID <= 0 {
		return nil
	}
	hubMu.RLock()
	db := customDB
	hubMu.RUnlock()
	if db == nil {
		db = config.DefaultDB()
	}
	if db == nil {
		return errors.New("notification database channel requires an active DB connection")
	}
	if !db.Migrator().HasTable(&dbNotification{}) {
		if err := db.AutoMigrate(&dbNotification{}); err != nil {
			return err
		}
	}
	return db.Create(&dbNotification{
		UserID:    target.UserID,
		Title:     msg.Title,
		Body:      msg.Body,
		URL:       msg.URL,
		CreatedAt: time.Now(),
	}).Error
}

func sendMail(ctx context.Context, target Notifiable, msg Message) error {
	if target.Email == "" {
		return nil
	}
	return mail.Queue(ctx, mail.Message{
		To:       []string{target.Email},
		Subject:  msg.Title,
		TextBody: msg.Body,
	})
}

func sendWebSocket(target Notifiable, msg Message) {
	if target.UserID <= 0 {
		return
	}
	hubMu.RLock()
	hub := activeHub
	hubMu.RUnlock()
	if hub != nil {
		hub.SendToUser(target.UserID, msg)
	}
}
