package orm

import (
	"context"
	"database/sql"
	"time"

	"go.laravel.com/db"

	"mosaic/application/ports"
	"mosaic/domain/shared"
)

// TxManager adapts Laravel Go's db.Transaction to application/ports.TxManager.
type TxManager struct{}

var _ ports.TxManager = TxManager{}

func (TxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return db.Transaction(ctx, fn)
}

// SystemClock provides UTC timestamps implementing application/ports.Clock.
type SystemClock struct{}

var _ ports.Clock = SystemClock{}

func (SystemClock) NowUTC() time.Time {
	return time.Now().UTC()
}

// AssertCAS verifies that a Compare-And-Swap status UPDATE affected exactly one row
// (SSOT: DOMAIN-MODEL.md §5.1).
func AssertCAS(res sql.Result) error {
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff != 1 {
		return shared.ErrStateConflict
	}
	return nil
}
