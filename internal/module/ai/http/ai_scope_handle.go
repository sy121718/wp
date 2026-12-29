package aihttp

import (
	"context"

	admincontract "go_wp/internal/module/admin/contract"
	aiservice "go_wp/internal/module/ai/service"
)

// NewScopeValidator 构造令牌 scope 校验：权限点必须是权限目录里已启用的编码。
//
// 只看目录会放行没有执行入口的码，查询失败按拒绝处理。
func NewScopeValidator(dir admincontract.AuthzContextService) aiservice.ScopeValidator {
	return func(ctx context.Context, perm string) bool {
		if dir == nil || perm == "" {
			return false
		}
		ok, err := dir.ExistsEnabledCode(ctx, perm)
		return err == nil && ok
	}
}
