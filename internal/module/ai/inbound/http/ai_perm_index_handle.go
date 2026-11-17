package aihttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	aicontract "go_wp/internal/module/ai/contract"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/casbin"
	"go_wp/pkg/logger"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
)

// permIndex 是「全部路由与工具登记完成后」由 routers 验证通过后建立的不可变查询。
type permIndex = mw.PermIndex

// PermIndexFromPolicy 把数据库里的 casbin 策略投影成权限查询表。
//
// 策略形状是 (sub, obj, act, code)：同一个权限码可能在多条策略下出现（多角色共享
// 同一入口），按 (code, obj, act) 去重。代码里不声明权限码，索引只认数据库。
// 读策略失败返回空索引（等于「没有任何操作可授权」），调用方按拒绝处理。
func PermIndexFromPolicy() *mw.PermIndex {
	enf := casbin.GetEnforcer()
	if enf == nil {
		return mw.BuildPermIndex(nil)
	}
	policy, err := enf.GetPolicy()
	if err != nil {
		logger.Scene("init").Warn("读取 casbin 策略失败，权限索引为空: " + err.Error())
		return mw.BuildPermIndex(nil)
	}
	seen := make(map[string]struct{})
	var specs []mw.RouteSpec
	for _, p := range policy {
		if len(p) < 4 {
			continue
		}
		obj, act, code := p[1], p[2], p[3]
		if code == "" || obj == "" {
			continue
		}
		key := code + "\x00" + obj + "\x00" + act
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		specs = append(specs, mw.RouteSpec{Perm: code, Path: obj, Method: act, AuthObject: obj, AuthMethod: act})
	}
	return mw.BuildPermIndex(specs)
}

// RouteAuthorizer 构造站内 Runner 与外部 MCP 端点共用的授权闭包。
//
// 两个执行入口必须用同一份判定：站内工具与外部 MCP 若各自接线，
// 任一侧漏注入都会变成「未注入即放行」或「永远拒绝」的隐形分叉。
func RouteAuthorizer(index *mw.PermIndex) AccountAuthorizer {
	return func(ctx context.Context, userID int64, perm string) (bool, error) {
		if index == nil {
			return false, nil
		}
		return casbinAuthorizer(index, userID, perm)
	}
}

// casbinAuthorizer 按不可变索引判断当前用户对某操作的授权事实。
//
// 每个登记里有两条事实：真实路由与**实际被检查的鉴权目标**（AuthObject/AuthMethod）。
// 页面或 HTML 写入口复用别的权限时后者才不同 —— 这里必须用后者判断，
// 用 Path 会把「复用权限的页面入口」当成独立对象去查，结果永远是拒绝。
func casbinAuthorizer(index *permIndex, userID int64, perm string) (bool, error) {
	routes := index.Of(perm)
	if len(routes) == 0 {
		logger.Scene("ai").With("perm", string(perm)).Warn("权限点没有声明路由，工具调用按无权限处理")
		return false, nil
	}
	for _, r := range routes {
		object, action := r.AuthObject, r.AuthMethod
		if object == "" {
			object = r.Path
		}
		if action == "" {
			action = r.Method
		}
		ok, err := builtin.EnforceForUser(userID, object, action)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// NewToolProvider 构造站内工具 Runner 的提供者（会话服务要用它跑工具轮次）。
func NewToolProvider(registry *mcp.Registry, authorize AccountAuthorizer) aiservice.ToolProvider {
	if registry == nil {
		return nil
	}
	return &toolProvider{runner: mcp.NewRunner(registry, mcp.Authorizer(authorize))}
}

// NewScopeValidator 构造令牌 scope 校验：必须同时是「已启用的目录项」与「真实登记过路由的操作」。
//
// 只看目录会放行没有执行入口的码，查询失败按拒绝处理。
func NewScopeValidator(dir aicontract.PermDirectory, perms *mw.PermIndex) aiservice.ScopeValidator {
	return func(ctx context.Context, perm string) bool {
		if dir == nil || perms == nil || !perms.Has(perm) {
			return false
		}
		ok, err := dir.Exists(ctx, perm)
		return err == nil && ok
	}
}
