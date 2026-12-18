package database

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func Up(ctx context.Context, databaseURL, migrationsDir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m, err := newMigrate(databaseURL, migrationsDir)
	if err != nil {
		return err
	}

	if version, dirty, versionErr := m.Version(); versionErr == nil && !dirty {
		if err := checkLineage(ctx, databaseURL, version); err != nil {
			return errors.Join(err, closeMigrate(m))
		}
	} else if versionErr != nil && !errors.Is(versionErr, migrate.ErrNilVersion) {
		return errors.Join(versionErr, closeMigrate(m))
	}
	err = m.Up()
	closeErr := closeMigrate(m)
	if errors.Is(err, migrate.ErrNoChange) {
		err = nil
	}
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}

	return ctx.Err()
}

func Down(ctx context.Context, databaseURL, migrationsDir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m, err := newMigrate(databaseURL, migrationsDir)
	if err != nil {
		return err
	}

	if version, dirty, versionErr := m.Version(); versionErr == nil && !dirty {
		if err := checkLineage(ctx, databaseURL, version); err != nil {
			return errors.Join(err, closeMigrate(m))
		}
	} else if versionErr != nil && !errors.Is(versionErr, migrate.ErrNilVersion) {
		return errors.Join(versionErr, closeMigrate(m))
	}
	err = m.Steps(-1)
	closeErr := closeMigrate(m)
	if errors.Is(err, migrate.ErrNoChange) {
		err = nil
	}
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}

	return ctx.Err()
}

func Version(ctx context.Context, databaseURL, migrationsDir string) (uint, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}

	m, err := newMigrate(databaseURL, migrationsDir)
	if err != nil {
		return 0, false, err
	}

	version, dirty, err := m.Version()
	closeErr := closeMigrate(m)
	if errors.Is(err, migrate.ErrNilVersion) {
		err = nil
	}
	if err != nil {
		return 0, false, err
	}
	if closeErr != nil {
		return 0, false, closeErr
	}

	return version, dirty, ctx.Err()
}

func newMigrate(databaseURL, migrationsDir string) (*migrate.Migrate, error) {
	sourceURL := "file://" + filepath.ToSlash(migrationsDir)
	return migrate.New(sourceURL, databaseURL)
}

func closeMigrate(m *migrate.Migrate) error {
	sourceErr, databaseErr := m.Close()
	return errors.Join(sourceErr, databaseErr)
}
