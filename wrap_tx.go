package dbx

import (
	"context"
	"database/sql"
	"fmt"
)

// WrapTx ...
func WrapTx(tx *sql.Tx) Tx {
	return &wrapTx{tx: tx}
}

type wrapTx struct {
	tx *sql.Tx
}

func (tx *wrapTx) BeginTx(ctx context.Context, opts TxOptions) (Tx, error) {
	return nil, nil
}

func (tx *wrapTx) Commit(context.Context) error {
	return tx.tx.Commit()
}

func (tx *wrapTx) Rollback(context.Context) error {
	return tx.tx.Rollback()
}

func (tx *wrapTx) Exec(ctx context.Context, query string, args ...any) (Result, error) {
	res, err := tx.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return wrapRes(res), nil
}

func (tx *wrapTx) Query(ctx context.Context, query string, args ...any) (Rows, error) {
	rows, err := tx.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (tx *wrapTx) QueryRow(ctx context.Context, query string, args ...any) Row {
	return tx.tx.QueryRowContext(ctx, query, args...)
}

func convTxOptions(opts TxOptions) (*sql.TxOptions, error) {
	var result sql.TxOptions

	switch opts.Isolation {
	case IsolationDefault:
		result.Isolation = sql.LevelDefault
	case IsolationReadUncommitted:
		result.Isolation = sql.LevelReadUncommitted
	case IsolationReadCommitted:
		result.Isolation = sql.LevelReadCommitted
	case IsolationRepeatableRead:
		result.Isolation = sql.LevelRepeatableRead
	case IsolationSerializable:
		result.Isolation = sql.LevelSerializable
	default:
		return nil, fmt.Errorf(
			"dbx: unsupported isolation level %q", opts.Isolation,
		)
	}

	switch opts.AccessMode {
	case AccessDefault, AccessReadWrite:
		result.ReadOnly = false
	case AccessReadOnly:
		result.ReadOnly = true
	default:
		return nil, fmt.Errorf(
			"dbx: unsupported access mode %q", opts.AccessMode,
		)
	}

	if opts.DeferrableMode != DeferrableDefault {
		return nil, fmt.Errorf(
			"dbx: database/sql does not support deferrable mode %q",
			opts.DeferrableMode,
		)
	}

	return &result, nil
}
