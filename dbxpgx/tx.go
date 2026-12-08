package dbxpgx

import (
	"context"
	"fmt"

	"github.com/cristalhq/dbx"
	"github.com/jackc/pgx/v5"
)

type wrapTx struct {
	tx pgx.Tx
}

func (t *wrapTx) BeginTx(ctx context.Context, opts dbx.TxOptions) (dbx.Tx, error) {
	if opts != (dbx.TxOptions{}) {
		return nil, fmt.Errorf("dbxpgx: nested transaction options are unsupported")
	}

	tx, err := t.tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &wrapTx{tx: tx}, nil
}

func (t *wrapTx) Commit(ctx context.Context) error {
	return t.tx.Commit(ctx)
}

func (t *wrapTx) Rollback(ctx context.Context) error {
	return t.tx.Rollback(ctx)
}

func (t *wrapTx) Exec(ctx context.Context, query string, args ...any) (dbx.Result, error) {
	_, err := t.tx.Exec(ctx, query, args...)
	return nil, err
}

func (t *wrapTx) Query(ctx context.Context, query string, args ...any) (dbx.Rows, error) {
	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &wrapRows{rows: rows}, nil
}

func (t *wrapTx) QueryRow(ctx context.Context, query string, args ...any) dbx.Row {
	return t.tx.QueryRow(ctx, query, args...)
}

func convTxOptions(opts dbx.TxOptions) (pgx.TxOptions, error) {
	switch opts.Isolation {
	case dbx.IsolationDefault,
		dbx.IsolationReadUncommitted,
		dbx.IsolationReadCommitted,
		dbx.IsolationRepeatableRead,
		dbx.IsolationSerializable:
	default:
		return pgx.TxOptions{}, fmt.Errorf(
			"dbxpgx: unsupported isolation level %q", opts.Isolation,
		)
	}

	switch opts.AccessMode {
	case dbx.AccessDefault, dbx.AccessReadOnly, dbx.AccessReadWrite:
	default:
		return pgx.TxOptions{}, fmt.Errorf(
			"dbxpgx: unsupported access mode %q", opts.AccessMode,
		)
	}

	switch opts.DeferrableMode {
	case dbx.DeferrableDefault, dbx.Deferrable, dbx.NotDeferrable:
	default:
		return pgx.TxOptions{}, fmt.Errorf(
			"dbxpgx: unsupported deferrable mode %q", opts.DeferrableMode,
		)
	}

	return pgx.TxOptions{
		IsoLevel:       pgx.TxIsoLevel(opts.Isolation),
		AccessMode:     pgx.TxAccessMode(opts.AccessMode),
		DeferrableMode: pgx.TxDeferrableMode(opts.DeferrableMode),
	}, nil
}
