package casbin

import (
	"context"
	"fmt"
	casbinlibutil "github.com/casbin/casbin/v3/util"
	"strings"
	"sync"
	"sync/atomic"

	"go_wp/pkg/database"
	"go_wp/pkg/logger"

	casbinlib "github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"gorm.io/gorm"
)

var (
	enforcerPtr atomic.Pointer[casbinlib.SyncedEnforcer]
	mu          sync.Mutex
	policyMu    sync.Mutex

	urlCodeMap atomic.Pointer[sync.Map]
)

func urlCodeKey(url, method string) string {
	return url + "||" + strings.ToUpper(method)
}

const rbacModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act, code

[role_definition]
g = _, _
g2 = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = (r.sub == p.sub || (g(r.sub, p.sub) && g2(p.sub, "active"))) && r.obj == p.obj && r.act == p.act
`

func GetEnforcer() *casbinlib.SyncedEnforcer {
	return enforcerPtr.Load()
}

// NewMemoryEnforcerForTest 用真实 rbacModel 构造无数据库的内存 Enforcer，仅供跨包集成测试使用。
func NewMemoryEnforcerForTest() (*casbinlib.SyncedEnforcer, error) {
	m, err := model.NewModelFromString(rbacModel)
	if err != nil {
		return nil, fmt.Errorf("创建测试 Casbin 模型失败: %w", err)
	}
	return casbinlib.NewSyncedEnforcer(m)
}

// InstallEnforcerForTest 临时替换全局 Enforcer 并返回恢复函数，仅供测试隔离使用。
func InstallEnforcerForTest(e *casbinlib.SyncedEnforcer) func() {
	prev := enforcerPtr.Swap(e)
	return func() { enforcerPtr.Store(prev) }
}

// CodesForRoute 返回匹配该 (路径, 方法) 的全部策略权限码。
//
// 路径可以是实参路径（含 /api/v1/products/123），p.obj 可以是路由模板
// （/api/v1/products/{id}）；这里使用 KeyMatch4 供 OpenAPI 路由发现与模板 scope 匹配。
// 注意：rbacModel 的 Enforce 采用精确等号 r.obj == p.obj，不在此处改变 OpenAPI 匹配行为。
func CodesForRoute(path, method string) []string {
	e := GetEnforcer()
	if e == nil {
		return nil
	}
	policies, err := e.GetPolicy()
	if err != nil {
		return nil
	}
	act := strings.ToUpper(strings.TrimSpace(method))
	seen := map[string]struct{}{}
	out := make([]string, 0, 4)
	for _, rule := range policies {
		if len(rule) < 4 {
			continue
		}
		if !strings.EqualFold(rule[2], act) {
			continue
		}
		if !casbinlibutil.KeyMatch4(path, rule[1]) {
			continue
		}
		code := strings.TrimSpace(rule[3])
		if code == "" {
			continue
		}
		if _, dup := seen[code]; dup {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	return out
}

func GetCodeByURL(url, method string) (string, bool) {
	m := urlCodeMap.Load()
	if m == nil {
		return "", false
	}
	val, ok := m.Load(urlCodeKey(url, method))
	if !ok {
		return "", false
	}
	return val.(string), true
}

func Init() error {
	db, err := database.GetDB()
	if err != nil {
		return fmt.Errorf("获取数据库实例失败: %w", err)
	}
	return InitCasbin(db)
}

func InitCasbin(db *gorm.DB) error {
	if enforcerPtr.Load() != nil {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()

	if enforcerPtr.Load() != nil {
		return nil
	}

	instance, err := initCasbin(db)
	if err != nil {
		return err
	}

	enforcerPtr.Store(instance)
	logger.Scene("casbin").Info("Casbin 初始化成功")
	return nil
}

func Close() error {
	mu.Lock()
	defer mu.Unlock()

	enforcerPtr.Store(nil)
	return nil
}

func Ready() error {
	if GetEnforcer() == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	return nil
}

func initCasbin(db *gorm.DB) (*casbinlib.SyncedEnforcer, error) {
	a, err := NewAdapter(db)
	if err != nil {
		return nil, fmt.Errorf("创建 Casbin 适配器失败: %w", err)
	}

	m, err := model.NewModelFromString(rbacModel)
	if err != nil {
		return nil, fmt.Errorf("创建 Casbin 模型失败: %w", err)
	}

	instance, err := casbinlib.NewSyncedEnforcer(m, a)
	if err != nil {
		return nil, fmt.Errorf("创建 Casbin Enforcer 失败: %w", err)
	}

	if err := instance.LoadPolicy(); err != nil {
		return nil, fmt.Errorf("加载 Casbin 策略失败: %w", err)
	}

	rebuildURLCodeMap(instance)
	return instance, nil
}

func rebuildURLCodeMap(e *casbinlib.SyncedEnforcer) {
	nm := &sync.Map{}

	policies, err := e.GetPolicy()
	if err != nil {
		logger.Scene("casbin").Error(err, "Casbin 获取策略失败")
		return
	}

	count := 0
	for _, rule := range policies {

		if len(rule) < 4 {
			continue
		}
		url := rule[1]
		method := rule[2]
		code := rule[3]
		if code == "" {
			continue
		}
		nm.Store(urlCodeKey(url, method), code)
		count++
	}
	urlCodeMap.Store(nm)
	logger.Scene("casbin").With("count", count).Info("Casbin URL→code 映射已加载")
}

func ReloadPolicy() error {
	policyMu.Lock()
	defer policyMu.Unlock()
	return reloadPolicyLocked()
}

func reloadPolicyLocked() error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	if err := e.LoadPolicy(); err != nil {
		return fmt.Errorf("加载 Casbin 策略失败: %w", err)
	}
	rebuildURLCodeMap(e)
	return nil
}

func HasPermissionPolicies(code string) (bool, error) {
	e := GetEnforcer()
	if e == nil {
		return false, fmt.Errorf("casbin 未初始化")
	}
	if code == "" {
		return false, fmt.Errorf("权限编码不能为空")
	}

	rules, err := e.GetFilteredPolicy(3, code)
	if err != nil {
		return false, fmt.Errorf("查询权限策略失败: %w", err)
	}
	return len(rules) > 0, nil
}

func ReplaceRolePermissions(roleCode string, policies [][3]string) error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	if roleCode == "" {
		return fmt.Errorf("角色编码不能为空")
	}

	policyMu.Lock()
	defer policyMu.Unlock()

	want := make(map[string]struct{}, len(policies))
	for _, p := range policies {
		want[p[0]+"\x00"+p[1]+"\x00"+p[2]] = struct{}{}
	}
	for _, p := range policies {
		if _, err := e.AddPolicy(roleCode, p[0], p[1], p[2]); err != nil {
			return fmt.Errorf("添加角色权限失败: %w", err)
		}
	}
	existing, err := e.GetFilteredPolicy(0, roleCode)
	if err != nil {
		return fmt.Errorf("查询角色现有权限失败: %w", err)
	}
	for _, rule := range existing {
		if len(rule) < 4 {
			continue
		}
		if _, keep := want[rule[1]+"\x00"+rule[2]+"\x00"+rule[3]]; keep {
			continue
		}
		if _, err := e.RemovePolicy(rule[0], rule[1], rule[2], rule[3]); err != nil {
			return fmt.Errorf("删除角色旧权限失败: %w", err)
		}
	}

	return reloadPolicyLocked()
}

func ReplaceUserRoleBindings(userID string, roleCodes []string) error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	if userID == "" {
		return fmt.Errorf("用户 ID 不能为空")
	}

	policyMu.Lock()
	defer policyMu.Unlock()

	want := make(map[string]struct{}, len(roleCodes))
	for _, code := range roleCodes {
		if code == "" {
			continue
		}
		want[code] = struct{}{}
	}
	for code := range want {
		if _, err := e.AddGroupingPolicy(userID, code); err != nil {
			return fmt.Errorf("添加用户角色绑定失败: %w", err)
		}
	}
	existing, err := e.GetFilteredGroupingPolicy(0, userID)
	if err != nil {
		return fmt.Errorf("查询用户现有角色绑定失败: %w", err)
	}
	for _, rule := range existing {
		if len(rule) < 2 {
			continue
		}
		if _, keep := want[rule[1]]; keep {
			continue
		}
		if _, err := e.RemoveGroupingPolicy(rule[0], rule[1]); err != nil {
			return fmt.Errorf("删除用户旧角色绑定失败: %w", err)
		}
	}

	return reloadPolicyLocked()
}

func ReplaceRoleUsers(roleCode string, userIDs []string) error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	if roleCode == "" {
		return fmt.Errorf("角色编码不能为空")
	}

	policyMu.Lock()
	defer policyMu.Unlock()

	want := make(map[string]struct{}, len(userIDs))
	for _, uid := range userIDs {
		if uid == "" {
			continue
		}
		want[uid] = struct{}{}
	}
	for uid := range want {
		if _, err := e.AddGroupingPolicy(uid, roleCode); err != nil {
			return fmt.Errorf("添加角色用户绑定失败: %w", err)
		}
	}
	existing, err := e.GetFilteredGroupingPolicy(1, roleCode)
	if err != nil {
		return fmt.Errorf("查询角色现有用户绑定失败: %w", err)
	}
	for _, rule := range existing {
		if len(rule) < 2 {
			continue
		}
		if _, keep := want[rule[0]]; keep {
			continue
		}
		if _, err := e.RemoveGroupingPolicy(rule[0], rule[1]); err != nil {
			return fmt.Errorf("删除角色旧用户绑定失败: %w", err)
		}
	}

	return reloadPolicyLocked()
}

func ReplaceUserPermissions(userID string, policies [][3]string) error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	if userID == "" {
		return fmt.Errorf("用户 ID 不能为空")
	}

	policyMu.Lock()
	defer policyMu.Unlock()

	want := make(map[string]struct{}, len(policies))
	for _, p := range policies {
		want[p[0]+"\x00"+p[1]+"\x00"+p[2]] = struct{}{}
	}
	for _, p := range policies {
		if _, err := e.AddPolicy(userID, p[0], p[1], p[2]); err != nil {
			return fmt.Errorf("添加用户直接权限失败: %w", err)
		}
	}
	existing, err := e.GetFilteredPolicy(0, userID)
	if err != nil {
		return fmt.Errorf("查询用户现有直接权限失败: %w", err)
	}
	for _, rule := range existing {
		if len(rule) < 4 {
			continue
		}
		if _, keep := want[rule[1]+"\x00"+rule[2]+"\x00"+rule[3]]; keep {
			continue
		}
		if _, err := e.RemovePolicy(rule[0], rule[1], rule[2], rule[3]); err != nil {
			return fmt.Errorf("删除用户旧直接权限失败: %w", err)
		}
	}

	return reloadPolicyLocked()
}

func DeleteRoleAllPolicies(roleCode string) error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	if roleCode == "" {
		return fmt.Errorf("角色编码不能为空")
	}

	policyMu.Lock()
	defer policyMu.Unlock()

	if _, err := e.RemoveFilteredPolicy(0, roleCode); err != nil {
		return fmt.Errorf("删除角色权限策略失败: %w", err)
	}

	if _, err := e.RemoveFilteredGroupingPolicy(1, roleCode); err != nil {
		return fmt.Errorf("删除角色用户关联失败: %w", err)
	}

	if _, err := e.RemoveNamedGroupingPolicy("g2", roleCode, "active"); err != nil {
		return fmt.Errorf("删除角色启用状态失败: %w", err)
	}

	return reloadPolicyLocked()
}

func DeleteUserAllPolicies(userID string) error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("casbin 未初始化")
	}
	if userID == "" {
		return fmt.Errorf("用户 ID 不能为空")
	}

	policyMu.Lock()
	defer policyMu.Unlock()

	if _, err := e.RemoveFilteredPolicy(0, userID); err != nil {
		return fmt.Errorf("删除用户直接权限失败: %w", err)
	}
	if _, err := e.RemoveFilteredGroupingPolicy(0, userID); err != nil {
		return fmt.Errorf("删除用户角色绑定失败: %w", err)
	}
	return reloadPolicyLocked()
}

// GetAssignedRoleCodesByUserID 返回用户绑定的全部角色编码（含已禁用角色），仅供管理后台回显使用。
func GetAssignedRoleCodesByUserID(userID string) ([]string, error) {
	e := GetEnforcer()
	if e == nil {
		return nil, fmt.Errorf("casbin 未初始化")
	}
	return e.GetRolesForUser(userID)
}

// GetRoleCodesByUserID 返回用户当前生效（满足 g2(role, "active")）的角色编码列表。
func GetRoleCodesByUserID(userID string) ([]string, error) {
	e := GetEnforcer()
	if e == nil {
		return nil, fmt.Errorf("casbin 未初始化")
	}
	roles, err := e.GetRolesForUser(userID)
	if err != nil {
		return nil, err
	}
	active := make([]string, 0, len(roles))
	for _, role := range roles {
		if ok, err := e.HasNamedGroupingPolicy("g2", role, "active"); err == nil && ok {
			active = append(active, role)
		}
	}
	return active, nil
}

func GetUserIDsByRoleCode(roleCode string) ([]string, error) {
	e := GetEnforcer()
	if e == nil {
		return nil, fmt.Errorf("casbin 未初始化")
	}
	return e.GetUsersForRole(roleCode)
}

func GetRolePermissions(roleCode string) ([][3]string, error) {
	e := GetEnforcer()
	if e == nil {
		return nil, fmt.Errorf("casbin 未初始化")
	}
	rules, err := e.GetFilteredPolicy(0, roleCode)
	if err != nil {
		return nil, fmt.Errorf("查询角色权限失败: %w", err)
	}

	result := make([][3]string, 0, len(rules))
	for _, rule := range rules {
		if len(rule) < 4 {
			continue
		}
		result = append(result, [3]string{rule[1], rule[2], rule[3]})
	}
	return result, nil
}

func GetUserDirectPermissions(userID string) ([][3]string, error) {
	e := GetEnforcer()
	if e == nil {
		return nil, fmt.Errorf("casbin 未初始化")
	}
	rules, err := e.GetFilteredPolicy(0, userID)
	if err != nil {
		return nil, fmt.Errorf("查询用户直接权限失败: %w", err)
	}

	result := make([][3]string, 0, len(rules))
	for _, rule := range rules {
		if len(rule) < 4 {
			continue
		}
		result = append(result, [3]string{rule[1], rule[2], rule[3]})
	}
	return result, nil
}

// PermissionRoleCount 统计每个权限码被多少个主体（角色 / 直授用户）在策略里引用。
// codes 为空时统计全部；返回 map[权限码]主体数，没被任何主体引用的码不出现在结果里。
func PermissionRoleCount(ctx context.Context, codes []string) (map[string]int, error) {
	e := GetEnforcer()
	if e == nil {
		return nil, fmt.Errorf("casbin 未初始化")
	}
	rules, err := e.GetPolicy()
	if err != nil {
		return nil, fmt.Errorf("查询权限策略失败: %w", err)
	}
	want := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		if c != "" {
			want[c] = struct{}{}
		}
	}
	subjects := make(map[string]map[string]struct{}, len(codes))
	for _, rule := range rules {
		if len(rule) < 4 {
			continue
		}
		code := rule[3]
		if code == "" {
			continue
		}
		if len(want) > 0 {
			if _, ok := want[code]; !ok {
				continue
			}
		}
		if subjects[code] == nil {
			subjects[code] = make(map[string]struct{}, 2)
		}
		subjects[code][rule[0]] = struct{}{}
	}
	out := make(map[string]int, len(subjects))
	for code, set := range subjects {
		out[code] = len(set)
	}
	return out, nil
}
