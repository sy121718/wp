package orderhttp

import (
	"context"
	"net/http"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type orderVariantLookupService interface {
	LookupOrderVariants(ctx context.Context, projectID, keyword string, limit int) ([]orderdto.OrderVariantLookupItem, error)
}

// OrderVariantLookupHandle 提供后台订单域共享的异步商品变体检索 JSON 接口。
type OrderVariantLookupHandle struct {
	svc orderVariantLookupService
}

// NewOrderVariantLookupHandle 构造共享异步选品控制器。
func NewOrderVariantLookupHandle(svc orderVariantLookupService) *OrderVariantLookupHandle {
	return &OrderVariantLookupHandle{svc: svc}
}

// AllowOrderVariantLookup 允许具备改单、建单或建售后任一写权限的运营使用选品接口。
func AllowOrderVariantLookup(c *web.Ctx) {
	if routeAllowed(c, "/api/order/update", http.MethodPost) ||
		routeAllowed(c, "/api/order/create", http.MethodPost) ||
		routeAllowed(c, "/admin/returns/create", http.MethodPost) ||
		routeAllowed(c, "/api/order/coupon/create", http.MethodPost) ||
		routeAllowed(c, "/api/order/coupon/update", http.MethodPost) ||
		routeAllowed(c, "/admin/subscriptions/plans/save", http.MethodPost) ||
		routeAllowed(c, "/admin/funnels/save", http.MethodPost) {
		c.Next()
		return
	}
	mw.CasbinMiddlewareForPathAs("/api/order/update", http.MethodPost).Run(c)
}

// OrderVariantLookup 按工程与关键词检索启用商品变体（含套餐 sku_lines 与可售库存）。
func (h *OrderVariantLookupHandle) OrderVariantLookup(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.OrderVariantLookupQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.LookupOrderVariants(c.Context(), q.Project, q.Keyword, q.Limit)
}
