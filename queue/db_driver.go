package queue

import (
	"errors"
	"time"

	"github.com/mulyo-go/framework/config"
	"gorm.io/gorm"
)

const DriverDatabase = "database"

type dbJobRecord struct {
	ID          string    `gorm:"primaryKey;size:64"`
	Name        string    `gorm:"size:191;index"`
	Payload     []byte    `gorm:"type:blob"`
	Attempts    int       `gorm:"not null;default:0"`
	MaxAttempts int       `gorm:"not null;default:3"`
	LastError   string    `gorm:"type:text"`
	CreatedAt   time.Time `gorm:"index"`
}

func (dbJobRecord) TableName() string { return "jobs" }

type dbFailedJobRecord struct {
	ID          string    `gorm:"primaryKey;size:64"`
	Name        string    `gorm:"size:191;index"`
	Payload     []byte    `gorm:"type:blob"`
	Attempts    int       `gorm:"not null;default:0"`
	MaxAttempts int       `gorm:"not null;default:3"`
	LastError   string    `gorm:"type:text"`
	CreatedAt   time.Time `gorm:"index"`
	FailedAt    time.Time `gorm:"index"`
}

func (dbFailedJobRecord) TableName() string { return "failed_jobs" }

var (
	customQueueDB *gorm.DB
)

// SetDB sets a custom GORM DB for the "database" queue driver (falls back to config.DefaultDB()).
func SetDB(db *gorm.DB) {
	customQueueDB = db
}

func getQueueDB() (*gorm.DB, error) {
	db := customQueueDB
	if db == nil {
		db = config.DefaultDB()
	}
	if db == nil {
		return nil, errors.New("database queue driver requires an active DB connection")
	}
	if !db.Migrator().HasTable(&dbJobRecord{}) {
		if err := db.AutoMigrate(&dbJobRecord{}); err != nil {
			return nil, err
		}
	}
	if !db.Migrator().HasTable(&dbFailedJobRecord{}) {
		if err := db.AutoMigrate(&dbFailedJobRecord{}); err != nil {
			return nil, err
		}
	}
	return db, nil
}

func dbEnqueue(msg JobMessage) error {
	db, err := getQueueDB()
	if err != nil {
		return err
	}
	return db.Create(&dbJobRecord{
		ID:          msg.ID,
		Name:        msg.Name,
		Payload:     msg.Payload,
		Attempts:    msg.Attempts,
		MaxAttempts: msg.MaxAttempts,
		LastError:   msg.LastError,
		CreatedAt:   msg.CreatedAt,
	}).Error
}

func dbPop() (JobMessage, bool, error) {
	db, err := getQueueDB()
	if err != nil {
		return JobMessage{}, false, err
	}
	var rec dbJobRecord
	var found bool
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Order("created_at asc").Take(&rec).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		res := tx.Where("id = ?", rec.ID).Delete(&dbJobRecord{})
		if res.Error != nil {
			return res.Error
		}
		found = res.RowsAffected > 0
		return nil
	})
	if err != nil || !found {
		return JobMessage{}, false, err
	}
	return JobMessage{
		ID:          rec.ID,
		Name:        rec.Name,
		Payload:     rec.Payload,
		Attempts:    rec.Attempts,
		MaxAttempts: rec.MaxAttempts,
		LastError:   rec.LastError,
		CreatedAt:   rec.CreatedAt,
	}, true, nil
}

func dbRecordFailed(msg JobMessage) error {
	db, err := getQueueDB()
	if err != nil {
		return err
	}
	return db.Create(&dbFailedJobRecord{
		ID:          msg.ID,
		Name:        msg.Name,
		Payload:     msg.Payload,
		Attempts:    msg.Attempts,
		MaxAttempts: msg.MaxAttempts,
		LastError:   msg.LastError,
		CreatedAt:   msg.CreatedAt,
		FailedAt:    msg.FailedAt,
	}).Error
}

func dbFailedJobs() ([]JobMessage, error) {
	db, err := getQueueDB()
	if err != nil {
		return nil, err
	}
	var rows []dbFailedJobRecord
	if err := db.Order("failed_at desc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]JobMessage, 0, len(rows))
	for _, r := range rows {
		out = append(out, JobMessage(r))
	}
	return out, nil
}

func dbRetryFailed(ids ...string) (int, error) {
	db, err := getQueueDB()
	if err != nil {
		return 0, err
	}
	q := db.Model(&dbFailedJobRecord{})
	if len(ids) > 0 {
		q = q.Where("id IN ?", ids)
	}
	var rows []dbFailedJobRecord
	if err := q.Find(&rows).Error; err != nil {
		return 0, err
	}
	retried := 0
	for _, r := range rows {
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&dbJobRecord{
				ID:          r.ID,
				Name:        r.Name,
				Payload:     r.Payload,
				Attempts:    0,
				MaxAttempts: r.MaxAttempts,
				CreatedAt:   time.Now(),
			}).Error; err != nil {
				return err
			}
			return tx.Where("id = ?", r.ID).Delete(&dbFailedJobRecord{}).Error
		})
		if err == nil {
			retried++
		}
	}
	return retried, nil
}
