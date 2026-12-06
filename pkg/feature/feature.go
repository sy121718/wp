// Package feature 是工程与用户级特性开关。
//
// 判定契约（顺序固定，不允许穿透）：
//   - 作用域优先级 project_user > project > global；
//   - 命中的最高优先级记录 enabled=false 时直接返回 false——显式关闭覆盖低优先级开启；
//   - rollout_pct 为 0 全关、100 全开；(0,100) 时按 fnv64a(name:projectID:subject) % 100
//     确定性分桶，同一身份在任意进程重启后结果一致；
//   - 没有任何记录时默认关闭。
//
// 本包是纯基础设施：不 import internal/**，不持有包级可变状态。
package feature

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/cache"
	json "go_wp/pkg/jsonx"
)

// 作用域类型。
const (
	ScopeGlobal      = "global"
	ScopeProject     = "project"
	ScopeProjectUser = "project_user"
)

// ErrInvalidScope 表示作用域记录缺少必要身份。
var ErrInvalidScope = errors.New("feature: 作用域身份不完整")

// Scope 是判定身份。
type Scope struct {
	ProjectID string
	UserID    string
	// BucketKey 是可选的分桶主体（例如设备号）；为空时依次回退到 UserID、ProjectID。
	BucketKey string
}

// Record 是一条开关记录。
type Record struct {
	Name       string          `json:"name"`
	ScopeType  string          `json:"scope_type"`
	ProjectID  string          `json:"project_id"`
	UserID     string          `json:"user_id"`
	Enabled    bool            `json:"enabled"`
	RolloutPct int             `json:"rollout_pct"`
	Payload    json.RawMessage `json:"payload"`
}

// scopePriority 越大优先级越高。
func scopePriority(scopeType string) int {
	switch scopeType {
	case ScopeProjectUser:
		return 3
	case ScopeProject:
		return 2
	case ScopeGlobal:
		return 1
	default:
		return 0
	}
}

// Evaluate 按记录计算最终开关值（分桶主体优先级 BucketKey > UserID > ProjectID）。
func Evaluate(record Record, scope Scope) bool {
	if !record.Enabled {
		return false
	}
	pct := record.RolloutPct
	if pct <= 0 {
		return false
	}
	if pct >= 100 {
		return true
	}
	return bucket(record.Name, scope.ProjectID, bucketSubject(scope), pct)
}

func bucketSubject(scope Scope) string {
	if v := strings.TrimSpace(scope.BucketKey); v != "" {
		return v
	}
	if v := strings.TrimSpace(scope.UserID); v != "" {
		return v
	}
	return strings.TrimSpace(scope.ProjectID)
}

// bucket 用固定种子做确定性分桶：同一 (name, project, subject) 永远落在同一桶。
func bucket(name, projectID, subject string, pct int) bool {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name + ":" + projectID + ":" + subject))
	return int(h.Sum64()%100) < pct
}

// Manager 是接数据库的开关管理器（带本地 SWR 缓存）。
type Manager struct {
	db    *gorm.DB
	cache *cache.LocalCache[string, Record]
	now   func() time.Time
}

// Config 配置 Manager。
type Config struct {
	DB  *gorm.DB
	TTL time.Duration
	// Capacity 是缓存容量，<=0 用 1024。
	Capacity int
	Clock    func() time.Time
}

// ManagerStatus 是运行诊断页读取的特性开关状态快照。
type ManagerStatus struct {
	Enabled  bool
	CacheLen int
	Hits     int64
	Misses   int64
}

// New 构造管理器。
func New(cfg Config) *Manager {
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	capacity := cfg.Capacity
	if capacity <= 0 {
		capacity = 1024
	}
	now := cfg.Clock
	if now == nil {
		now = time.Now
	}
	local := cache.NewLocalCache[string, Record](cache.LocalOptions[string, Record]{
		Capacity: capacity,
		TTL:      ttl,
		Stale:    ttl,
	})
	return &Manager{db: cfg.DB, cache: local, now: now}
}

// Status 返回特性开关管理器的只读运行状态（供运行诊断页使用）。
func (m *Manager) Status() (ManagerStatus, bool) {
	if m == nil || m.db == nil {
		return ManagerStatus{}, false
	}
	st := ManagerStatus{Enabled: true}
	if m.cache != nil {
		cs := m.cache.Stats()
		st.CacheLen = cs.Len
		st.Hits = cs.Hits
		st.Misses = cs.Misses
	}
	return st, true
}

// Enabled 判定某身份下开关是否开启。
func (m *Manager) Enabled(ctx context.Context, name string, scope Scope) bool {
	name = strings.TrimSpace(name)
	if name == "" || m == nil {
		return false
	}
	record, ok := m.resolve(ctx, name, scope)
	if !ok {
		return false
	}
	return Evaluate(record, scope)
}

// Payload 返回命中记录的载荷（没有记录时返回 nil）。
func (m *Manager) Payload(ctx context.Context, name string, scope Scope) json.RawMessage {
	record, ok := m.resolve(ctx, strings.TrimSpace(name), scope)
	if !ok {
		return nil
	}
	return record.Payload
}

func (m *Manager) resolve(ctx context.Context, name string, scope Scope) (Record, bool) {
	if m == nil || m.db == nil {
		return Record{}, false
	}
	key := cacheKey(name, scope)
	record, err := m.cache.Remember(ctx, key, func(ctx context.Context) (Record, error) {
		return m.load(ctx, name, scope)
	})
	if err != nil {
		// 缓存回源失败按「未开启」处理：特性开关不能因为存储抖动而放大风险。
		return Record{}, false
	}
	if record.ScopeType == "" {
		return Record{}, false
	}
	return record, true
}

func (m *Manager) load(ctx context.Context, name string, scope Scope) (Record, error) {
	var records []Record
	err := m.db.WithContext(ctx).Raw(`
		SELECT name, scope_type, project_id, user_id, enabled, rollout_pct, payload
		FROM sys_features
		WHERE name = ?
		  AND (scope_type = ?
		       OR (scope_type = ? AND project_id = ?)
		       OR (scope_type = ? AND project_id = ? AND user_id = ?))`,
		name,
		ScopeGlobal,
		ScopeProject, strings.TrimSpace(scope.ProjectID),
		ScopeProjectUser, strings.TrimSpace(scope.ProjectID), strings.TrimSpace(scope.UserID),
	).Scan(&records).Error
	if err != nil {
		return Record{}, err
	}
	if len(records) == 0 {
		return Record{}, nil
	}
	// 取最高优先级；同优先级理论上唯一（唯一键保证），保持稳定排序以应对脏数据。
	sort.SliceStable(records, func(i, j int) bool {
		return scopePriority(records[i].ScopeType) > scopePriority(records[j].ScopeType)
	})
	return records[0], nil
}

// Set 写入或更新一条记录，并让本地缓存整体失效。
func (m *Manager) Set(ctx context.Context, record Record) error {
	if m == nil || m.db == nil {
		return errors.New("feature: 管理器未初始化")
	}
	if err := validate(record); err != nil {
		return err
	}
	raw := record.Payload
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	err := m.db.WithContext(ctx).Exec(`
		INSERT INTO sys_features (name, project_id, user_id, scope_type, enabled, rollout_pct, payload, update_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (name, scope_type, project_id, user_id) DO UPDATE
		SET enabled = EXCLUDED.enabled, rollout_pct = EXCLUDED.rollout_pct,
		    payload = EXCLUDED.payload, update_time = EXCLUDED.update_time`,
		record.Name, record.ProjectID, record.UserID, record.ScopeType,
		record.Enabled, record.RolloutPct, []byte(raw), m.now()).Error
	if err != nil {
		return err
	}
	m.cache.Clear()
	return nil
}

// Records 列出某工程的开关记录（global + 该工程两层），供管理面与诊断使用。
func (m *Manager) Records(ctx context.Context, projectID string) ([]Record, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("feature: 管理器未初始化")
	}
	var records []Record
	err := m.db.WithContext(ctx).Raw(`
		SELECT name, scope_type, project_id, user_id, enabled, rollout_pct, payload
		FROM sys_features
		WHERE scope_type = ? OR project_id = ?
		ORDER BY name, scope_type`, ScopeGlobal, projectID).Scan(&records).Error
	return records, err
}

func validate(record Record) error {
	if strings.TrimSpace(record.Name) == "" {
		return errors.New("feature: 开关名不能为空")
	}
	if record.RolloutPct < 0 || record.RolloutPct > 100 {
		return fmt.Errorf("feature: 灰度百分比越界: %d", record.RolloutPct)
	}
	switch record.ScopeType {
	case ScopeGlobal:
		if record.ProjectID != "" || record.UserID != "" {
			return fmt.Errorf("%w: global 记录不能带工程或用户", ErrInvalidScope)
		}
	case ScopeProject:
		if strings.TrimSpace(record.ProjectID) == "" || record.UserID != "" {
			return fmt.Errorf("%w: project 记录需要工程号且不能带用户", ErrInvalidScope)
		}
	case ScopeProjectUser:
		if strings.TrimSpace(record.ProjectID) == "" || strings.TrimSpace(record.UserID) == "" {
			return fmt.Errorf("%w: project_user 记录需要工程号与用户号", ErrInvalidScope)
		}
	default:
		return fmt.Errorf("%w: 未知作用域 %q", ErrInvalidScope, record.ScopeType)
	}
	return nil
}

func cacheKey(name string, scope Scope) string {
	return name + "|" + strings.TrimSpace(scope.ProjectID) + "|" + strings.TrimSpace(scope.UserID)
}

// MemoryManager 是内存替身：不接数据库，仅供测试与本地演示。
type MemoryManager struct {
	mu      sync.RWMutex
	records map[string]Record
}

// NewMemoryManager 构造内存管理器。
func NewMemoryManager() *MemoryManager {
	return &MemoryManager{records: make(map[string]Record)}
}

// Set 写入内存记录。
func (m *MemoryManager) Set(record Record) error {
	if err := validate(record); err != nil {
		return err
	}
	m.mu.Lock()
	m.records[memoryKey(record.Name, record.ScopeType, record.ProjectID, record.UserID)] = record
	m.mu.Unlock()
	return nil
}

// Enabled 按与 Manager 相同的规则判定。
func (m *MemoryManager) Enabled(_ context.Context, name string, scope Scope) bool {
	record, ok := m.resolve(name, scope)
	if !ok {
		return false
	}
	return Evaluate(record, scope)
}

// Payload 返回命中记录的载荷。
func (m *MemoryManager) Payload(_ context.Context, name string, scope Scope) json.RawMessage {
	record, ok := m.resolve(name, scope)
	if !ok {
		return nil
	}
	return record.Payload
}

func (m *MemoryManager) resolve(name string, scope Scope) (Record, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	candidates := []struct {
		scopeType string
		projectID string
		userID    string
	}{
		{ScopeProjectUser, scope.ProjectID, scope.UserID},
		{ScopeProject, scope.ProjectID, ""},
		{ScopeGlobal, "", ""},
	}
	for _, c := range candidates {
		if c.projectID == "" && c.scopeType != ScopeGlobal {
			continue
		}
		if c.userID == "" && c.scopeType == ScopeProjectUser {
			continue
		}
		if record, ok := m.records[memoryKey(name, c.scopeType, c.projectID, c.userID)]; ok {
			return record, true
		}
	}
	return Record{}, false
}

func memoryKey(name, scopeType, projectID, userID string) string {
	return fmt.Sprintf("%s|%s|%s|%s", name, scopeType, projectID, userID)
}
