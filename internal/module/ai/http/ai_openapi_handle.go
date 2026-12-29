package aihttp

import (
	"context"

	aienums "go_wp/internal/module/ai/enums"

	aiservice "go_wp/internal/module/ai/service"
	mw "go_wp/pkg/middleware"
)

// NewOpenAPITokenVerifier 构造 /api/v1 鉴权用的令牌校验器。
//
// 令牌明文 → AccessTokenService.Verify（哈希查表、未撤销、未过期、账号启用）；
// 路由权限码来自数据库策略。
func NewOpenAPITokenVerifier(tokens *aiservice.AccessTokenService) mw.OpenAPITokenVerifier {
	return &openAPITokenVerifier{tokens: tokens}
}

type openAPITokenVerifier struct {
	tokens *aiservice.AccessTokenService
}

func (v *openAPITokenVerifier) VerifyToken(ctx context.Context, plain string) (*mw.OpenAPIIdentity, error) {
	if v == nil || v.tokens == nil {
		return nil, aienums.Err(aienums.ErrTokenInvalid)
	}
	id, err := v.tokens.Verify(ctx, plain)
	if err != nil {
		return nil, err
	}
	return &mw.OpenAPIIdentity{
		Delegate:  mw.AuthzTarget{Obj: "/api/ai/chat", Act: "POST"},
		TokenID:   id.TokenID,
		UserID:    id.UserID,
		Kind:      id.Kind,
		ProjectID: id.ProjectID,
		SessionID: id.SessionID,
		Scopes:    id.Scopes,
	}, nil
}

func (v *openAPITokenVerifier) RoutePerms(path, method string) []string {
	return mw.OpenAPICasbinRoutePerms(path, method)
}
