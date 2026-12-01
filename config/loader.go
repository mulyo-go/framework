package config

import (
	"sync"

	"github.com/joho/godotenv"
)

var loadOnce sync.Once

func Load() {
	loadOnce.Do(func() {
		_ = godotenv.Load()
		InitDatabases()
		InitRedis()
		InitCache()
		InitSession()
	})
}
