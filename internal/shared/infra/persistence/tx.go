package persistence

import (
	"context"

	"golang_boilerplate_module/internal/shared/domain/providers"

	"gorm.io/gorm"
)

type txContextKey struct{}

// GormTxManager implements providers.TxManager on top of GORM. The open
// transaction is stored in the context; repositories pick it up through Conn.
type GormTxManager struct {
	db *gorm.DB
}

func NewGormTxManager(db *gorm.DB) providers.TxManager {
	return &GormTxManager{db: db}
}

func (m *GormTxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, txContextKey{}, tx))
	})
}

// Conn returns the handle a repository must use for ctx: the transaction
// opened by WithinTx when there is one, db otherwise.
func Conn(ctx context.Context, db *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	}
	return db.WithContext(ctx)
}

// InTx reports whether ctx carries a transaction.
func InTx(ctx context.Context) bool {
	_, ok := ctx.Value(txContextKey{}).(*gorm.DB)
	return ok
}
