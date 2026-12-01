package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

type transactionProbe struct {
	pgx.Tx
	committed, rolledBack bool
}

func (t *transactionProbe) Commit(context.Context) error { t.committed = true; return nil }

func (t *transactionProbe) Rollback(context.Context) error { t.rolledBack = true; return nil }

type beginnerProbe struct{ tx pgx.Tx }

func (b beginnerProbe) Begin(context.Context) (pgx.Tx, error) { return b.tx, nil }

func TestInTxDoesNotCommitWhenBusinessOperationFails(t *testing.T) {
	tx := &transactionProbe{}

	expected := errors.New("write failed")
	err := InTx(context.Background(), beginnerProbe{tx}, func(pgx.Tx) error { return expected })

	if !errors.Is(err, expected) || tx.committed || !tx.rolledBack {
		t.Fatalf("transaction: %+v, %v", tx, err)
	}
}

func TestInTxCommitsSuccessfulOperation(t *testing.T) {
	tx := &transactionProbe{}

	err := InTx(context.Background(), beginnerProbe{tx}, func(pgx.Tx) error { return nil })

	if err != nil || !tx.committed {
		t.Fatalf("transaction: %+v, %v", tx, err)
	}
}

func TestConnectStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Connect(ctx, "postgres://test:test@localhost:1/test", "")

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
