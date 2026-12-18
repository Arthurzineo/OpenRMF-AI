package users

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func (r *Repository) CreateInTx(ctx context.Context, tx pgx.Tx, name, email, hash string) (*User, error) {
	const query = `
		INSERT INTO users (name, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING ` + userColumns

	user, err := scanUser(tx.QueryRow(ctx, query, name, normalizeEmail(email), hash))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return user, nil
}
