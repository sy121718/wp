package l10n

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
)

// EntitySpec 是一类实体的槽位白名单：Go 字段路径 → 本地化声明。
type EntitySpec struct {
	Type   string
	Fields map[string]FieldSpec
}

// Spec 查单个槽位声明。
func (e *EntitySpec) Spec(name string) (FieldSpec, bool) {
	if e == nil {
		return FieldSpec{}, false
	}
	spec, ok := e.Fields[name]
	return spec, ok
}

// Paths 返回按名排序的槽位路径，用于门禁与后台展示。
func (e *EntitySpec) Paths() []string {
	if e == nil {
		return nil
	}
	out := make([]string, 0, len(e.Fields))
	for name := range e.Fields {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Registry 是显式构造的本地化声明注册表：实体类型与组件 Props 共用同一套解析结果。
// 由组合根（internal/routers）构造并注入，不做进程级全局单例。
type Registry struct {
	mu        sync.RWMutex
	entities  map[string]*EntitySpec
	providers map[string]Provider
}

// NewRegistry 构造空注册表。
func NewRegistry() *Registry {
	return &Registry{entities: make(map[string]*EntitySpec)}
}

// RegisterScan 反射扫描样例值并登记其字段声明。
func (r *Registry) RegisterScan(entityType string, sample any, opt Option) error {
	if sample == nil {
		return errors.New("l10n 样例值不能为 nil")
	}
	sampleType := reflect.TypeOf(sample)
	fields, err := ScanType(sampleType, opt)
	if err != nil {
		return err
	}
	specs := make(map[string]FieldSpec, len(fields))
	for _, f := range fields {
		specs[f.Name] = f.Spec
	}
	r.RegisterFields(entityType, specs)
	return nil
}

// RegisterFields 直接登记槽位声明（组件 Props 或已扫描结果）。
func (r *Registry) RegisterFields(entityType string, fields map[string]FieldSpec) {
	if entityType == "" {
		return
	}
	cp := make(map[string]FieldSpec, len(fields))
	for name, spec := range fields {
		if spec.Skip {
			continue
		}
		cp[name] = spec
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entities[entityType] = &EntitySpec{Type: entityType, Fields: cp}
}

// Entity 取实体声明。
func (r *Registry) Entity(entityType string) (*EntitySpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	spec, ok := r.entities[entityType]
	return spec, ok
}

// Types 返回已登记的实体类型（排序）。
func (r *Registry) Types() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.entities))
	for name := range r.entities {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Slot 校验槽位是否在实体白名单内，返回其声明。
func (r *Registry) Slot(entityType, name string) (FieldSpec, error) {
	spec, ok := r.Entity(entityType)
	if !ok {
		return FieldSpec{}, fmt.Errorf("%w: %s", ErrUnknownEntity, entityType)
	}
	field, ok := spec.Spec(name)
	if !ok {
		return FieldSpec{}, fmt.Errorf("%w: %s.%s", ErrUnknownSlot, entityType, name)
	}
	return field, nil
}

var (
	// ErrUnknownEntity 表示实体类型未在注册表登记。
	ErrUnknownEntity = errors.New("未登记的本地化实体类型")
	// ErrUnknownSlot 表示槽位路径不在实体白名单内。
	ErrUnknownSlot = errors.New("槽位不在本地化白名单内")
)
