package purchasemodel

import (
	"context"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

type Model struct {
	db *gorm.DB
}

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.db.WithContext(ctx).Transaction(fn)
}

// ProjectTransaction 在同一工程的 RLS 事务中执行锁定与写入。
func (m *Model) ProjectTransaction(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}
