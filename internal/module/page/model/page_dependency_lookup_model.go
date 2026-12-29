package pagemodel

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

type DependencyRefRow struct {
	ID    string `gorm:"column:id"`
	Title string `gorm:"column:title"`
}

func (m *Model) ListPagesByDependency(ctx context.Context, projectID, kind, key string) (list []DependencyRefRow, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var queryErr error
		list, queryErr = m.ListPagesByDependencyTx(ctx, tx, projectID, kind, key)
		return queryErr
	})
	return list, err
}
