package evidences

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FileCleanup consumes deletion jobs committed alongside evidence metadata.
// Removing a file before marking its job complete is safe because removal is
// idempotent; a crash or transaction rollback simply causes another attempt.
type FileCleanup struct {
	pool    *pgxpool.Pool
	storage *Storage
}

func NewFileCleanup(pool *pgxpool.Pool, storage *Storage) *FileCleanup {
	return &FileCleanup{pool: pool, storage: storage}
}

func (c *FileCleanup) ProcessPending(ctx context.Context, limit int) (processed, failed int, err error) {
	if limit < 1 || limit > 100 {
		return 0, 0, fmt.Errorf("evidence cleanup limit must be between 1 and 100")
	}
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)

	type job struct {
		id         int64
		evidenceID uuid.UUID
		orgID      uuid.UUID
		path       string
	}
	rows, err := tx.Query(ctx, `SELECT id, evidence_id, organization_id, file_path
		FROM evidence_file_cleanup_jobs
		WHERE processed_at IS NULL AND next_attempt_at <= now()
		ORDER BY next_attempt_at, enqueued_at
		LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, 0, err
	}
	var jobs []job
	for rows.Next() {
		var item job
		if err := rows.Scan(&item.id, &item.evidenceID, &item.orgID, &item.path); err != nil {
			rows.Close()
			return 0, 0, err
		}
		jobs = append(jobs, item)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return 0, 0, rowsErr
	}

	for _, item := range jobs {
		removeErr := c.storage.RemoveFile(item.orgID, item.evidenceID, item.path)
		if removeErr == nil {
			if _, err := tx.Exec(ctx, `UPDATE evidence_file_cleanup_jobs
				SET processed_at = now(), attempt_count = attempt_count + 1, last_failure_code = NULL
				WHERE id = $1`, item.id); err != nil {
				return 0, 0, err
			}
			processed++
			continue
		}
		code := "filesystem_error"
		if errors.Is(removeErr, ErrInvalidFilename) {
			code = "invalid_path"
		}
		if _, err := tx.Exec(ctx, `UPDATE evidence_file_cleanup_jobs
			SET attempt_count = attempt_count + 1, next_attempt_at = now() + interval '5 minutes', last_failure_code = $2
			WHERE id = $1`, item.id, code); err != nil {
			return 0, 0, err
		}
		failed++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return processed, failed, nil
}
