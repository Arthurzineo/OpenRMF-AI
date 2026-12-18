package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var organizationIDValue string
	flag.StringVar(&organizationIDValue, "organization-id", "", "target organization UUID")
	flag.Parse()

	if flag.NArg() != 0 {
		return errors.New("usage: seed --organization-id <uuid>")
	}
	if organizationIDValue == "" {
		return errors.New("--organization-id is required")
	}

	organizationID, err := uuid.Parse(organizationIDValue)
	if err != nil {
		return fmt.Errorf("--organization-id must be a valid UUID: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}

	ctx := context.Background()
	pool, err := database.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("database error: %w", err)
	}
	defer pool.Close()

	created, skipped, err := seedProfileItems(ctx, pool, organizationID)
	if err != nil {
		return err
	}

	fmt.Printf("created: %d, skipped: %d\n", created, skipped)
	return nil
}

type dbPool interface {
	Begin(context.Context) (pgx.Tx, error)
}

func seedProfileItems(ctx context.Context, pool dbPool, organizationID uuid.UUID) (int, int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := verifyOrganizationExists(ctx, tx, organizationID); err != nil {
		return 0, 0, err
	}

	created := 0
	skipped := 0
	for _, seed := range initialProfileItemSeeds {
		exists, err := profileItemExists(ctx, tx, organizationID, seed.Code)
		if err != nil {
			return 0, 0, fmt.Errorf("check profile item %s: %w", seed.Code, err)
		}
		if exists {
			skipped++
			continue
		}

		if err := insertProfileItem(ctx, tx, organizationID, seed); err != nil {
			return 0, 0, fmt.Errorf("insert profile item %s: %w", seed.Code, err)
		}
		created++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, fmt.Errorf("commit transaction: %w", err)
	}

	return created, skipped, nil
}

func verifyOrganizationExists(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID) error {
	var exists bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM organizations WHERE id = $1)", organizationID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("verify organization: %w", err)
	}
	if !exists {
		return fmt.Errorf("organization %s not found", organizationID)
	}
	return nil
}

func profileItemExists(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, code string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM profile_items WHERE organization_id = $1 AND code = $2)", organizationID, code).Scan(&exists)
	return exists, err
}

func insertProfileItem(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, seed ItemSeed) error {
	const query = `
		INSERT INTO profile_items (
			organization_id, function, category, code, title,
			current_level, target_level, status, priority, evidence_required
		)
		VALUES ($1, $2, $3, $4, $5, 0, 3, 'not_started', 'medium', false)`

	_, err := tx.Exec(ctx, query, organizationID, seed.Function, seed.Category, seed.Code, seed.Title)
	return err
}
