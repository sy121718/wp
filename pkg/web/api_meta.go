package web

// APIMeta 是 Open API v1 路由的机器可读元数据。
//
// 元数据声明在路由注册处（ `.OpenAPI(...)` ）：控制器拥有真实 DTO 类型，
// `/api/v1/capabilities.json` 与 `/api/v1/openapi/{domain}.json` 据此生成
// OpenAPI 3.1 文档，并按调用者权限实时裁剪。
type APIMeta struct {
	// Domain 是端点所属领域（如 projects / products / pages），用于分组与
	// `/api/v1/openapi/{domain}.json` 的路由键。
	Domain string
	// Summary 是一句话说明。
	Summary string
	// Query 是查询参数结构体（按 form/json tag 展开为 in:query）。
	Query any
	// Req 是 JSON 请求体类型（按 json tag 生成 schema）。
	Req any
	// Resp 是成功响应 data 类型。
	Resp any
	// SupportsDryRun 标记端点支持 ?dryRun=true 预演。
	SupportsDryRun bool
	// RequiresIdem 标记写端点强制要求 Idempotency-Key 请求头（缺省 400）。
	RequiresIdem bool
}

// OpenAPI 给当前路由声明 Open API v1 元数据；与 .JSON() 链式配合使用。
func (h *RouteHandle) OpenAPI(meta APIMeta) *RouteHandle {
	if h != nil && h.route != nil {
		m := meta
		h.route.apiMeta = &m
		if h.router != nil && h.router.apiRoutes != nil {
			name := h.route.handlerName
			if name == "" {
				name = handlerName(h.route.handler)
			}
			h.router.apiRoutes.add(APIRoute{
				Method:  h.route.method,
				Pattern: h.route.pattern,
				Meta:    m,
				Handler: name,
			})
		}
	}
	return h
}

const apiMetaCtxKey = "web.api_meta"

// APIMetaOf 返回当前路由声明的 Open API 元数据（未声明时 ok=false）。
func APIMetaOf(c *Ctx) (APIMeta, bool) {
	if c == nil {
		return APIMeta{}, false
	}
	v, ok := c.Get(apiMetaCtxKey)
	if !ok {
		return APIMeta{}, false
	}
	meta, ok := v.(APIMeta)
	return meta, ok
}
