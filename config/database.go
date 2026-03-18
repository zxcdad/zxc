package config

import (
	"os"
	"path/filepath"
	"sync"

	"autonovel-go/model"

	"github.com/glebarez/sqlite"
	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

var (
	dbOnce sync.Once
	db     *gorm.DB
	dbErr  error
)

// InitDB initializes SQLite connection and auto-migrates core models.
// It is safe to call multiple times; only the first call does the work.
func InitDB() (*gorm.DB, error) {
	dbOnce.Do(func() {
		_ = godotenv.Load()

		dbPath := os.Getenv("DB_PATH")
		if dbPath == "" {
			dbPath = "novel.db"
		}

		if err := ensureParentDir(dbPath); err != nil {
			dbErr = err
			return
		}

		db, dbErr = gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
		if dbErr != nil {
			return
		}

		dbErr = db.AutoMigrate(&model.Novel{}, &model.Character{}, &model.Chapter{})
	})

	return db, dbErr
}

func DB() (*gorm.DB, error) {
	if db == nil && dbErr == nil {
		return InitDB()
	}
	return db, dbErr
}

func ensureParentDir(dbPath string) error {
	dir := filepath.Dir(dbPath)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}
