package l10n

import (
	"context"
	"errors"
	"sort"
	"strings"

	"gorm.io/gorm"
)

// Provider 是业务模块对本地化内核的只读端口：把实体文档展开成源语言槽位，
// 并在同一事务内确认实体属于该工程且未删除。实现在各模块 service 层，
// 通过组合根注入 Registry，pkg 不反向 import 业务模块。
type Provider interface {
	EntityType() string

	// VerifyOwner 校验实体归属：工程不匹配、已删除或不存在时返回 ErrNotFound。
	VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error

	// Slots 返回实体当前源语言槽位。实体不存在时返回 ErrNotFound。
	Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]SourceSlot, error)
}

// SiteSlotProvider 用于可从已保存原文确定唯一站点的实体。
// 实现须在给定事务中同时核验工程归属和未删除状态，不能从请求参数推断站点。
type SiteSlotProvider interface {
	OwnedSiteSlots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]SourceSlot, string, error)
}

// BatchSlotProvider 是可选的批量槽位读口：一次查齐一批实体的源语言槽位（entityID -> []SourceSlot），
// 用于消除列表与批量翻译中心逐实体循环 N+1。未实现时上层回退到逐条 Slots。
type BatchSlotProvider interface {
	SlotsBatch(ctx context.Context, tx *gorm.DB, projectID string, entityIDs []string) (map[string][]SourceSlot, error)
}

// SlugProvider 是可选端口：声明实体本地化 slug 的槽位路径。
//
// slug 是虚拟槽位——它不进渲染文档，只作为 URLResolver 的输入；因此它不能
// 靠 l10n tag 反射派生，必须由 Provider 显式声明。未实现该端口的实体
// 不参与多语种路径解析。
type SlugProvider interface {
	SlugSlotPath() string
}

// SlugSlotOf 返回实体 slug 槽位路径；实体未声明时返回空串与 false。
func (r *Registry) SlugSlotOf(entityType string) (string, bool) {
	provider, ok := r.ProviderOf(entityType)
	if !ok {
		return "", false
	}
	sp, ok := provider.(SlugProvider)
	if !ok {
		return "", false
	}
	path := strings.TrimSpace(sp.SlugSlotPath())
	if path == "" {
		return "", false
	}
	return path, true
}

// RegisterProvider 登记实体 Provider。同一实体类型重复登记视为装配错误。
func (r *Registry) RegisterProvider(p Provider) error {
	if p == nil {
		return errors.New("本地化 Provider 不能为 nil")
	}
	name := p.EntityType()
	if name == "" {
		return errors.New("本地化 Provider 未声明实体类型")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.providers == nil {
		r.providers = make(map[string]Provider)
	}
	if _, exists := r.providers[name]; exists {
		return errors.Join(ErrDuplicateProvider, errors.New(name))
	}
	r.providers[name] = p
	return nil
}

// ProviderOf 取实体 Provider。
func (r *Registry) ProviderOf(entityType string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[entityType]
	return p, ok
}

// ProviderTypes 返回已登记的 Provider 类型（排序）。
func (r *Registry) ProviderTypes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return sortedKeys(r.providers)
}

// ErrDuplicateProvider 表示同一实体类型的 Provider 被登记两次。
var ErrDuplicateProvider = errors.New("本地化 Provider 重复登记")

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for name := range m {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
