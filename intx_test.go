package dbx

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestInTxOpts(t *testing.T) {
	errBegin := errors.New("begin failed")
	errCallback := errors.New("callback failed")
	errCommit := errors.New("commit failed")
	errCleanup := errors.New("cleanup failed")
	panicValue := new(int)
	opts := TxOptions{
		Isolation:      IsolationSerializable,
		AccessMode:     AccessReadOnly,
		DeferrableMode: Deferrable,
	}

	for _, kind := range []string{"txer", "conn", "client", "nested"} {
		for _, tc := range []struct {
			name        string
			beginErr    error
			callbackErr error
			commitErr   error
			panics      bool
			wantErr     error
			wantPrefix  string
			wantCalls   []string
		}{
			{
				name: "success", wantCalls: []string{"begin", "callback", "commit", "rollback"},
			},
			{
				name: "begin error", beginErr: errBegin,
				wantErr: errBegin, wantPrefix: "begin tx: ", wantCalls: []string{"begin"},
			},
			{
				name: "callback error", callbackErr: errCallback,
				wantErr: errCallback, wantCalls: []string{"begin", "callback", "rollback"},
			},
			{
				name: "commit error", commitErr: errCommit,
				wantErr: errCommit, wantPrefix: "commit tx: ",
				wantCalls: []string{"begin", "callback", "commit", "rollback"},
			},
			{
				name: "panic", panics: true, wantCalls: []string{"begin", "callback", "rollback"},
			},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				type contextKey struct{}
				ctx, cancel := context.WithCancel(context.WithValue(t.Context(), contextKey{}, "value"))
				defer cancel()

				var calls []string
				var cleanupCtx context.Context

				tx := &inTxTestTx{
					commit: func(got context.Context) error {
						calls = append(calls, "commit")
						if got != ctx {
							t.Error("Commit did not receive the original context")
						}
						return tc.commitErr
					},
					rollback: func(got context.Context) error {
						calls = append(calls, "rollback")
						cleanupCtx = got
						if got.Err() != nil {
							t.Errorf("rollback context already canceled: %v", got.Err())
						}
						if got.Value(contextKey{}) != "value" {
							t.Error("rollback context lost parent values")
						}
						deadline, ok := got.Deadline()
						if remaining := time.Until(deadline); !ok || remaining <= 0 || remaining > 5*time.Second {
							t.Errorf("rollback deadline: %v, present: %v", deadline, ok)
						}
						return errCleanup
					},
				}

				begin := func(got context.Context, gotOpts TxOptions) (Tx, error) {
					calls = append(calls, "begin")
					if got != ctx || gotOpts != opts {
						t.Errorf("BeginTx arguments: context=%v, options=%+v", got == ctx, gotOpts)
					}
					if tc.beginErr != nil {
						return nil, tc.beginErr
					}
					return tx, nil
				}

				conn := &inTxTestConn{
					begin: begin,
					close: func() error {
						calls = append(calls, "close")
						return errCleanup
					},
				}

				var txer Txer
				wantCalls := append([]string(nil), tc.wantCalls...)

				switch kind {
				case "txer":
					txer = inTxTestTxer{begin: begin}
				case "conn":
					txer = conn
				case "client":
					txer = &inTxTestClient{
						acquire: func(got context.Context) (Conn, error) {
							calls = append(calls, "acquire")
							if got != ctx {
								t.Error("Acquire did not receive the original context")
							}
							return conn, nil
						},
					}
					wantCalls = append([]string{"acquire"}, wantCalls...)
					wantCalls = append(wantCalls, "close")
				case "nested":
					txer = &inTxTestTx{begin: begin}
				}

				var gotErr error
				var recovered any
				returned := false

				func() {
					defer func() { recovered = recover() }()
					gotErr = InTxOpts(ctx, txer, opts, func(got Tx) error {
						calls = append(calls, "callback")
						if got != tx {
							t.Error("callback received a different transaction")
						}
						cancel() // Cleanup must work even when the caller cancels.
						if tc.panics {
							panic(panicValue)
						}
						return tc.callbackErr
					})
					returned = true
				}()

				if tc.panics {
					if returned || recovered != panicValue {
						t.Errorf("panic: returned=%v, recovered=%v; want original panic", returned, recovered)
					}
				} else {
					if !returned {
						t.Fatalf("unexpected panic: %v", recovered)
					}
					if !errors.Is(gotErr, tc.wantErr) {
						t.Errorf("error: %v; want %v", gotErr, tc.wantErr)
					}
					if tc.wantPrefix != "" && (gotErr == nil || !strings.HasPrefix(gotErr.Error(), tc.wantPrefix)) {
						t.Errorf("error: %v; want prefix %q", gotErr, tc.wantPrefix)
					}
					if tc.callbackErr != nil && gotErr != tc.callbackErr {
						t.Error("callback error was not returned unchanged")
					}
				}
				if !reflect.DeepEqual(calls, wantCalls) {
					t.Errorf("calls: %v; want %v", calls, wantCalls)
				}
				if cleanupCtx != nil && cleanupCtx.Err() != context.Canceled {
					t.Error("cleanup context was not canceled after rollback")
				}
			})
		}
	}
}

func TestInTxAcquireError(t *testing.T) {
	ctx := t.Context()
	wantErr := errors.New("pool closed")

	client := &inTxTestClient{
		acquire: func(got context.Context) (Conn, error) {
			if got != ctx {
				t.Error("Acquire did not receive the original context")
			}
			return nil, wantErr
		},
	}

	err := InTx(ctx, client, func(Tx) error {
		t.Fatal("callback called after Acquire failed")
		return nil
	})
	if !errors.Is(err, wantErr) || err.Error() != "acquire connection: "+wantErr.Error() {
		t.Fatalf("error: %v; want wrapped acquire error", err)
	}
}

func TestInTxDefaultOptions(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Hour))
	defer cancel()

	var calls []string
	tx := &inTxTestTx{
		commit: func(context.Context) error {
			calls = append(calls, "commit")
			return nil
		},
		rollback: func(ctx context.Context) error {
			calls = append(calls, "rollback")
			if ctx.Err() != nil {
				t.Errorf("cleanup inherited expired deadline: %v", ctx.Err())
			}
			return nil
		},
	}

	txer := inTxTestTxer{begin: func(got context.Context, opts TxOptions) (Tx, error) {
		calls = append(calls, "begin")
		if got != ctx || opts != (TxOptions{}) {
			t.Errorf("BeginTx arguments: context=%v, options=%+v", got == ctx, opts)
		}
		return tx, nil
	}}

	err := InTx(ctx, txer, func(got Tx) error {
		calls = append(calls, "callback")
		if got != tx {
			t.Error("callback received a different transaction")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"begin", "callback", "commit", "rollback"}; !reflect.DeepEqual(calls, want) {
		t.Errorf("calls: %v; want %v", calls, want)
	}
}

// Embedded interfaces satisfy unrelated methods; accidental calls panic.
type inTxTestTxer struct {
	begin func(context.Context, TxOptions) (Tx, error)
}

func (s inTxTestTxer) BeginTx(ctx context.Context, opts TxOptions) (Tx, error) {
	return s.begin(ctx, opts)
}

type inTxTestClient struct {
	Client
	acquire func(context.Context) (Conn, error)
}

func (s *inTxTestClient) Acquire(ctx context.Context) (Conn, error) {
	return s.acquire(ctx)
}

type inTxTestConn struct {
	Conn
	begin func(context.Context, TxOptions) (Tx, error)
	close func() error
}

func (s *inTxTestConn) BeginTx(ctx context.Context, opts TxOptions) (Tx, error) {
	return s.begin(ctx, opts)
}

func (s *inTxTestConn) Close() error { return s.close() }

type inTxTestTx struct {
	Tx
	begin    func(context.Context, TxOptions) (Tx, error)
	commit   func(context.Context) error
	rollback func(context.Context) error
}

func (s *inTxTestTx) BeginTx(ctx context.Context, opts TxOptions) (Tx, error) {
	return s.begin(ctx, opts)
}

func (s *inTxTestTx) Commit(ctx context.Context) error { return s.commit(ctx) }

func (s *inTxTestTx) Rollback(ctx context.Context) error { return s.rollback(ctx) }
