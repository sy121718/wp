package routers

import (
	"context"

	"go_wp/pkg/web"

	adminhttp "go_wp/internal/module/admin/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	mw "go_wp/pkg/middleware"
)

// installOpenAPIGateway 建立 /api/v1 网关组：Bearer 令牌鉴权 + 令牌维度限流 + 审计 + Casbin + 幂等中间件。
//
// 在所有业务模块 Setup 之前调用：模块 Setup 把 /api/v1 端点挂到 p.OpenAPI 上，
// 所有模块注册完成后由 installOpenAPIDiscovery 挂只读发现端点。
func (a *assembly) installOpenAPIGateway(w *moduleWiring) {
	if a == nil || a.router == nil || w == nil || w.platform == nil || w.ai == nil {
		return
	}
	p := w.platform
	auth := mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(w.ai.Tokens))
	// 限流紧跟鉴权、覆盖全部 /api/v1（含发现端点）：401 仍先由鉴权返回且不消耗桶；
	// 桶按已认证令牌区分，不看 ClientIP；/api/site/** 是独立访客路由组，不受这里影响。
	root := a.router.Group("/api/v1", auth,
		mw.OpenAPITokenRateLimitMiddleware(mw.OpenAPIRateLimit, mw.OpenAPIRateLimitWindow))
	p.OpenAPIRoot = root
	openAPIMW := []web.Middleware{
		mw.CasbinMiddleware(),
	}
	if w.admin != nil && w.admin.Service != nil {
		openAPIMW = append(openAPIMW, adminhttp.AuditMiddleware(w.admin.Service))
	}
	openAPIMW = append(openAPIMW, mw.HTTPIdempotencyMiddleware(openAPIIdempotencyAdapter{w.ai.OpenAPIIdem}, false))
	p.OpenAPI = root.Group("", openAPIMW...).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
}

// installOpenAPIDiscovery 在全部 /api/v1 路由注册完成后挂载两个只读发现端点。
//
// 端点只走 OpenAPI 鉴权（Bearer 令牌），按调用者实时权限裁剪可见端点。
func (a *assembly) installOpenAPIDiscovery(w *moduleWiring) {
	if a == nil || a.router == nil || w == nil || w.platform == nil || w.platform.OpenAPIRoot == nil {
		return
	}
	entries := a.router.APIEntries()
	capabilities, openapi := mw.OpenAPIDiscoveryHandlers(entries)
	w.platform.OpenAPIRoot.JSON().GET("/capabilities.json", capabilities).OpenAPI(web.APIMeta{Domain: "openapi", Summary: "列出当前令牌可访问的开放 API 领域"})
	w.platform.OpenAPIRoot.JSON().GET("/openapi/{file...}", openapi).OpenAPI(web.APIMeta{Domain: "openapi", Summary: "读取指定领域的 OpenAPI 3.1 端点定义"})
}

// openAPIIdempotencyAdapter 把 ai 服务层幂等台账适配为 pkg/middleware.IdempotencyStore。
type openAPIIdempotencyAdapter struct {
	store *aiservice.OpenAPIIdempotencyStore
}

func (a openAPIIdempotencyAdapter) Lookup(ctx context.Context, actor int64, method, route, key string) (mw.IdempotencyRecord, bool, error) {
	rec, ok, err := a.store.Lookup(ctx, actor, method, route, key)
	if err != nil || !ok {
		return mw.IdempotencyRecord{}, ok, err
	}
	return mw.IdempotencyRecord{RequestHash: rec.RequestHash, StatusCode: rec.StatusCode, ResponseBody: rec.ResponseBody}, true, nil
}

func (a openAPIIdempotencyAdapter) Save(ctx context.Context, actor int64, method, route, key, hash string, status int, body []byte) error {
	return a.store.Save(ctx, actor, method, route, key, hash, status, body)
}
