package aihttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/logger"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
)

// permIndex 是「全部路由与工具登记完成后」由 routers 验证通过后建立的不可变查询。
type permIndex = mw.PermIndex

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
func NewScopeValidator(dir admincontract.AuthzContextService, perms *mw.PermIndex) aiservice.ScopeValidator {
	return func(ctx context.Context, perm string) bool {
		if dir == nil || perms == nil || !perms.Has(perm) {
			return false
		}
		ok, err := dir.ExistsEnabledCode(ctx, perm)
		return err == nil && ok
	}
}
