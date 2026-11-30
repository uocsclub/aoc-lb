package database

import (
	"sync"
	"time"

	"database/sql"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/mattn/go-sqlite3"
)

type YearModifiers = map[string]int

type YearConfig struct {
	Modifiers YearModifiers
	SubmissionStart time.Time
	SubmissionEnd time.Time

}

type DatabaseInst struct {
	db     *sql.DB
	dbLock sync.Mutex
	yearConfig  map[int]YearConfig
}

func InitDatabase(filePath string, migrationDir string, yearConfigs map[int]YearConfig) (*DatabaseInst, error) {
	db, err := sql.Open("sqlite3", filePath)

	if err != nil {
		return nil, err
	}

	driver, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	if err != nil {
		return nil, err
	}

	migrator, err := migrate.NewWithDatabaseInstance(
		"file://"+migrationDir,
		"aoclb",
		driver,
	)

	if err != nil {
		return nil, err
	}

	err = migrator.Up()
	if err != nil && err != migrate.ErrNoChange {
		return nil, err
	}

	return &DatabaseInst{
		db:     db,
		dbLock: sync.Mutex{},
		yearConfig: yearConfigs,
	}, nil
}
