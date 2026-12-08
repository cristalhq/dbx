package dbx

import (
	"context"
)

// Client is a database connection pool. It is safe for concurrent use.
type Client interface {
	Conn

	// Acquire reserves a connection until [Conn.Close] method is called.
	Acquire(ctx context.Context) (Conn, error)
}

// Conn represents a database connection executing queries.
type Conn interface {
	// Ping checks connectivity.
	Ping(ctx context.Context) error

	// BeginTx starts a transaction.
	// The caller must commit or roll back the returned transaction.
	// Unsupported nesting or options must return an error.
	BeginTx(ctx context.Context, opts TxOptions) (Tx, error)

	// Exec executes a statement without returning rows.
	Exec(ctx context.Context, query string, args ...any) (Result, error)

	// Query executes a statement returning rows.
	// The caller must close the returned [Rows].
	Query(ctx context.Context, query string, args ...any) (Rows, error)

	// QueryRow executes a statement returning at most one row.
	// Errors are reported by [Row.Scan].
	QueryRow(ctx context.Context, query string, args ...any) Row

	// Close releases the resource.
	// For an acquired connection, it returns it to the pool.
	// For a client, it shuts down the pool.
	Close() error
}

// Tx represents a database transaction.
// It must not be used concurrently by multiple goroutines.
type Tx interface {
	// BeginTx creates a nested transaction.
	// The caller must commit or roll back the returned transaction.
	// Zero options inherit the outer transaction's settings.
	// Unsupported nesting or options must return an error.
	BeginTx(ctx context.Context, opts TxOptions) (Tx, error)

	// Exec executes a statement without returning rows.
	Exec(ctx context.Context, query string, args ...any) (Result, error)

	// Query executes a statement returning rows.
	// The caller must close the returned [Rows].
	Query(ctx context.Context, query string, args ...any) (Rows, error)

	// QueryRow executes a statement returning at most one row.
	// Errors are reported by [Row.Scan].
	QueryRow(ctx context.Context, query string, args ...any) Row

	// Commit commits the transaction.
	// The transaction must not be used afterward.
	Commit(ctx context.Context) error

	// Rollback aborts the transaction.
	// Calling Rollback after completion is safe but may return an error.
	Rollback(ctx context.Context) error
}

// TxOptions configures a transaction.
// Zero-valued fields use the database defaults.
// Unsupported options must produce an error.
type TxOptions struct {
	Isolation      IsolationLevel
	AccessMode     AccessMode
	DeferrableMode DeferrableMode
}

// IsolationLevel controls visibility of concurrent changes.
type IsolationLevel string

const (
	IsolationDefault         IsolationLevel = ""
	IsolationReadUncommitted IsolationLevel = "read uncommitted"
	IsolationReadCommitted   IsolationLevel = "read committed"
	IsolationRepeatableRead  IsolationLevel = "repeatable read"
	IsolationSerializable    IsolationLevel = "serializable"
)

// AccessMode controls whether a transaction permits writes.
type AccessMode string

const (
	AccessDefault   AccessMode = ""
	AccessReadOnly  AccessMode = "read only"
	AccessReadWrite AccessMode = "read write"
)

// DeferrableMode controls PostgreSQL's deferrable transaction mode.
type DeferrableMode string

const (
	DeferrableDefault DeferrableMode = ""
	Deferrable        DeferrableMode = "deferrable"
	NotDeferrable     DeferrableMode = "not deferrable"
)

// Result describes the outcome of an executed statement.
type Result interface {
	// LastInsertID returns the generated identifier.
	// It returns an error if unsupported.
	LastInsertID() (int64, error)

	// RowsAffected returns the number of affected rows.
	RowsAffected() (int64, error)
}

// Rows iterates over result rows.
type Rows interface {
	Row

	// Next advances to the next row.
	// After Next returns false, call [Err] to check for an iteration error.
	Next() bool

	// Close releases the rows and associated resources.
	// Repeated calls are safe.
	Close() error

	// Err returns any error encountered during iteration.
	Err() error
}

// Row represents a single result row.
type Row interface {
	// Scan copies column values into dst.
	Scan(dst ...any) error
}
