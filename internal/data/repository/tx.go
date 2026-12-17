package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoTxTarget reports queries bound to neither a pool nor a transaction.
var ErrNoTxTarget = errors.New("repository: queries are not bound to a pool or transaction")

// WithinTx runs fn in a transaction. When these queries are already transaction-bound the
// caller's transaction is reused, so a nested call joins it instead of opening a second one.
func (q *Queries) WithinTx(ctx context.Context, fn func(*Queries) error) error {
	if _, isTx := q.db.(pgx.Tx); isTx {
		return fn(q)
	}
	pool, ok := q.db.(*pgxpool.Pool)
	if !ok {
		return ErrNoTxTarget
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
