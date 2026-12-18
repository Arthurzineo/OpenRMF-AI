package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
)

// Versions 19/20 of the unpublished preview used different SQL. Never
// force a version: complete the missing canonical DDL atomically instead.
func BridgePreview(ctx context.Context, databaseURL, migrationsDir string) error {
	db, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return errors.New("cannot connect to preview database")
	}
	defer db.Close(ctx)
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE schema_migrations IN ACCESS EXCLUSIVE MODE"); err != nil {
			return err
		}
		var version int
		var dirty, limit, session, cleanup, benefits bool
		err := tx.QueryRow(ctx, `SELECT version,dirty,
     EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='governance_items'::regclass AND attname='severity_limit' AND atttypid='integer'::regtype AND attnotnull AND NOT attisdropped),
     (SELECT count(*)=4 FROM pg_attribute WHERE attrelid='users'::regclass AND NOT attisdropped AND
       ((attname='session_version' AND atttypid='bigint'::regtype AND attnotnull) OR (attname='verification_digest' AND atttypid='bytea'::regtype) OR (attname IN ('email_verified_at','verification_sent_at') AND atttypid='timestamptz'::regtype))),
     to_regclass('evidence_file_cleanup_jobs') IS NOT NULL,
     EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid='map_assessments'::regclass AND attname IN ('expected_benefits','non_ai_alternatives') AND NOT attisdropped)
     FROM schema_migrations`).Scan(&version, &dirty, &limit, &session, &cleanup, &benefits)
		if err != nil {
			return err
		}
		if dirty || (version != 19 && version != 20) || !limit || session != (version == 20) || cleanup || benefits {
			return errors.New("not a clean 0019/0020 preview database; no changes applied")
		}
		files := []string{"0019_evidence_file_cleanup_jobs.up.sql"}
		if version == 20 {
			files = append(files, "0020_map_benefits_alternatives.up.sql")
		}
		for _, file := range files {
			script, err := os.ReadFile(filepath.Join(migrationsDir, file))
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, string(script)); err != nil {
				return err
			}
		}
		return nil
	})
}

func checkLineage(ctx context.Context, url string, version uint) error {
	if version < 19 {
		return nil
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		return errors.New("cannot check migration lineage")
	}
	defer db.Close(ctx)
	var cleanup, benefits bool
	err = db.QueryRow(ctx, `SELECT to_regclass('evidence_file_cleanup_jobs') IS NOT NULL,
 (SELECT count(*)=2 FROM pg_attribute WHERE attrelid='map_assessments'::regclass AND attname IN ('expected_benefits','non_ai_alternatives') AND NOT attisdropped)`).Scan(&cleanup, &benefits)
	if err != nil {
		return err
	}
	if !cleanup || (version >= 20 && !benefits) {
		return errors.New("incompatible schema: back up first and check preview migration instructions; do not force version")
	}
	return nil
}
