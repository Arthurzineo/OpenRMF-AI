package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

// Bootstrap may be run once by a trusted operator with direct DB access. It
// cannot grant a second account; subsequent grants need an audited workflow.
func main() {
	userIDFlag := flag.String("user-id", "", "existing active user UUID")
	ticket := flag.String("ticket", "", "approved change ticket/reference")
	confirm := flag.Bool("confirm", false, "confirm first platform owner bootstrap")
	flag.Parse()
	userID, err := uuid.Parse(*userIDFlag)
	if err != nil || !*confirm || len(strings.TrimSpace(*ticket)) < 3 || len(*ticket) > 100 {
		fmt.Fprintln(os.Stderr, "usage: platform_bootstrap -user-id UUID -ticket REFERENCE -confirm")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration invalid")
		os.Exit(1)
	}
	ctx := context.Background()
	pool, err := database.New(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "database unavailable")
		os.Exit(1)
	}
	defer pool.Close()
	if err := bootstrap(ctx, pool, userID, strings.TrimSpace(*ticket)); err != nil {
		fmt.Fprintln(os.Stderr, "bootstrap failed:", err)
		os.Exit(1)
	}
	fmt.Println("initial platform owner granted and audited")
}

type beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

func bootstrap(ctx context.Context, pool beginner, userID uuid.UUID, ticket string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(5030050)`); err != nil {
		return err
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM platform_operators`).Scan(&existing); err != nil {
		return err
	}
	if existing != 0 {
		return errors.New("platform owner already bootstrapped")
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT is_active FROM users WHERE id=$1`, userID).Scan(&active); err != nil {
		return errors.New("active user not found")
	}
	if !active {
		return errors.New("active user not found")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform_operators(user_id,role) VALUES($1,'owner')`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform_audit_events(actor_user_id,action,entity_type,entity_id,changed_fields,metadata)
		VALUES (NULL,'bootstrap_granted','platform_operator',$1,ARRAY['role'],jsonb_build_object('source','cli','ticket',$2::text))`, userID, ticket); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
