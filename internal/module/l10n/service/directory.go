package l10nservice

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nenums "go_wp/internal/module/l10n/enums"
	"go_wp/pkg/pagination"
)

// Directory 是按实体类型索引的只读实体目录。
//
// 业务模块在组合根把各自的 EntityLister 注册进来（AGENTS.md 不变量 9），
// l10n 不 import 任何业务模块。
type Directory struct {
	mu      sync.RWMutex
	listers map[string]l10ncontract.EntityLister
}

// NewDirectory 显式构造目录，不做进程级单例。
func NewDirectory() *Directory {
	return &Directory{listers: map[string]l10ncontract.EntityLister{}}
}

// Register 登记某实体类型的列举实现；重复登记直接拒绝。
func (d *Directory) Register(entityType string, lister l10ncontract.EntityLister) error {
	if d == nil {
		return errors.New("l10n directory: not initialized")
	}
	entityType = strings.TrimSpace(entityType)
	if entityType == "" {
		return errors.New("l10n directory: entity type is required")
	}
	if lister == nil {
		return errors.New("l10n directory: entity lister is required")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.listers[entityType]; ok {
		return errors.New("l10n directory: entity type already registered: " + entityType)
	}
	d.listers[entityType] = lister
	return nil
}

// Types 返回已登记的实体类型（按字典序）。
func (d *Directory) Types() []string {
	if d == nil {
		return nil
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]string, 0, len(d.listers))
	for t := range d.listers {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Has 判断实体类型是否有目录实现。
func (d *Directory) Has(entityType string) bool {
	if d == nil {
		return false
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	_, ok := d.listers[entityType]
	return ok
}

// List 分页列举实体；未登记的类型返回 ErrBadEntity。
func (d *Directory) List(ctx context.Context, projectID, entityType string, q l10ncontract.EntityQuery) (pagination.Result[l10ncontract.EntitySummary], error) {
	if d == nil {
		return pagination.Result[l10ncontract.EntitySummary]{}, l10nenums.Err(l10nenums.ErrBadEntity)
	}
	d.mu.RLock()
	lister, ok := d.listers[entityType]
	d.mu.RUnlock()
	if !ok {
		return pagination.Result[l10ncontract.EntitySummary]{}, l10nenums.Err(l10nenums.ErrBadEntity)
	}
	page, limit := pagination.NormalizePageParams(q.Page, q.Limit, 20, 100)
	rows, total, err := lister(ctx, projectID, strings.TrimSpace(q.Keyword), pagination.ByPage(page, limit))
	if err != nil {
		return pagination.Result[l10ncontract.EntitySummary]{}, err
	}
	if rows == nil {
		rows = []l10ncontract.EntitySummary{}
	}
	return pagination.NewResult(rows, total, page, limit), nil
}
