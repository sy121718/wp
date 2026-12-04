package navigationservice

import (
	"context"

	"gorm.io/gorm"

)

// ProjectLister 给写入口列出可见工程。
type ProjectLister interface {
	List(ctx context.Context) ([]ProjectEntry, error)
}

// ProjectEntry 是一枚工程标识。
type ProjectEntry struct {
	ID   string
	Name string
}

// ProjectListerFunc 让函数满足 ProjectLister。
type ProjectListerFunc func(ctx context.Context) ([]ProjectEntry, error)

// List 执行函数本身。
func (f ProjectListerFunc) List(ctx context.Context) ([]ProjectEntry, error) { return f(ctx) }

// TxRunner 是事务执行器（菜单多表写共用）。
type TxRunner interface {
	Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error
}
