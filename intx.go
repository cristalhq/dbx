package dbx

import (
	"context"
	"fmt"
	"time"
)

// Txer starts a transaction or a nested transaction using a savepoint.
// Txer is implemented by [Client], [Conn] and [Tx].
type Txer interface {
	BeginTx(ctx context.Context, opts TxOptions) (Tx, error)
}

// InTx executes fn in a transaction using default options.
func InTx(ctx context.Context, txer Txer, fn func(Tx) error) error {
	return InTxOpts(ctx, txer, TxOptions{}, fn)
}

// InTxOpts commits if fn succeeds and rolls back otherwise.
// Panics from fn propagate after rollback is attempted.
// The callback must not commit or roll back the transaction itself.
func InTxOpts(
	ctx context.Context,
	txer Txer,
	opts TxOptions,
	fn func(Tx) error,
) error {
	if client, ok := txer.(Client); ok {
		conn, err := client.Acquire(ctx)
		if err != nil {
			return fmt.Errorf("acquire connection: %w", err)
		}
		defer conn.Close()

		txer = conn
	}

	tx, err := txer.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			5*time.Second,
		)
		defer cancel()

		// Cleanup only: preserve callback errors, commit errors, and panics.
		_ = tx.Rollback(cleanupCtx)
	}()

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
