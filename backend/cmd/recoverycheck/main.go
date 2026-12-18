// Command recoverycheck verifies referenced uploads on a quiescent instance.
// Compare its aggregate output before backup and after isolated restoration.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	if err := run(ctx, os.Getenv("DATABASE_URL"), os.Getenv("UPLOAD_DIR")); err != nil {
		fmt.Fprintln(os.Stderr, "Recovery verification failed. Check configuration, clean schema, database access, file paths and sizes.")
		os.Exit(1)
	}
}

func run(ctx context.Context, url, dir string) error {
	if url == "" || dir == "" {
		return errors.New("configuration required")
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close(ctx)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return pgx.BeginTxFunc(ctx, db, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		var version, orgs, projects, events int64
		if err := tx.QueryRow(ctx, `SELECT version,(SELECT count(*) FROM organizations),(SELECT count(*) FROM ai_projects),(SELECT count(*) FROM project_reviews) FROM schema_migrations WHERE NOT dirty`).Scan(&version, &orgs, &projects, &events); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT organization_id,id,file_path,file_size_bytes FROM evidences WHERE file_path IS NOT NULL ORDER BY organization_id,id")
		if err != nil {
			return err
		}
		defer rows.Close()
		aggregate := sha256.New()
		count := 0
		for rows.Next() {
			var org, id uuid.UUID
			var path string
			var size int64
			if err := rows.Scan(&org, &id, &path, &size); err != nil {
				return err
			}
			digest, err := fileDigest(root, dir, org, id, path, size)
			if err != nil {
				return err
			}
			fmt.Fprintf(aggregate, "%s:%s:%d:%x\n", org, id, size, digest)
			count++
		}
		if err := rows.Err(); err != nil {
			return err
		}
		fmt.Printf("schema=%d organizations=%d projects=%d events=%d attachments=%d sha256=%x\n", version, orgs, projects, events, count, aggregate.Sum(nil))
		return nil
	})
}

func fileDigest(root *os.Root, dir string, org, id uuid.UUID, path string, size int64) ([]byte, error) {
	ext := filepath.Ext(path)
	rel := filepath.Join(org.String(), id.String()+ext)
	if len(ext) < 2 || len(ext) > 9 || strings.ContainsAny(ext, "/\\:") || filepath.Join(dir, rel) != path || size < 0 {
		return nil, errors.New("invalid metadata")
	}
	for _, part := range []string{org.String(), rel} {
		info, err := root.Lstat(part)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || (part == rel && (!info.Mode().IsRegular() || info.Size() != size)) {
			return nil, errors.New("invalid file")
		}
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil || n != size {
		return nil, errors.New("read failed")
	}
	return h.Sum(nil), nil
}
