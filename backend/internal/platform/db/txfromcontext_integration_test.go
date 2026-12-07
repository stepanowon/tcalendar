//go:build integration

// TxFromContext 통합 시험(BE-06, ADR-07, DEP-05).
package db_test

import (
	"context"
	"testing"

	"tcalendar/backend/internal/platform/db"
)

func TestTxFromContext_ADR07_ReturnsTxInsideInTx(t *testing.T) {
	pool := newMigratedPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())

	if tx, ok := db.TxFromContext(context.Background()); ok || tx != nil {
		t.Fatalf("트랜잭션 밖: tx=%v ok=%v, want nil/false", tx, ok)
	}

	err := m.InTx(context.Background(), func(ctx context.Context) error {
		tx, ok := db.TxFromContext(ctx)
		if !ok || tx == nil {
			t.Fatal("InTx 안에서 TxFromContext가 트랜잭션을 못 찾았다")
		}
		var one int
		return tx.QueryRow(ctx, "SELECT 1").Scan(&one)
	})
	if err != nil {
		t.Fatal(err)
	}
}
