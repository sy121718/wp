package ordercontract

import (
	"context"
	orderdto "go_wp/internal/module/order/dto"
)

type LifecycleStatus = orderdto.LifecycleStatus

type LifecycleOrder = orderdto.LifecycleOrder
type LifecycleOrderItem = orderdto.LifecycleOrderItem
type LifecycleSourceItem = orderdto.LifecycleSourceItem
type CancelOrderReq = orderdto.CancelOrderReq
type CancelOrderResp = orderdto.CancelOrderResp

// LifecycleOrderPort 提供真实认证身份约束的复购事实及现有原生计价/建单能力。
type LifecycleOrderPort interface {
	LifecycleStatuses(context.Context, string, string, []uint64) ([]LifecycleStatus, error)
	ListLifecycleSourceItems(context.Context, string, string, uint64) ([]LifecycleSourceItem, error)
	GetLifecycleOrder(context.Context, string, string, uint64, uint64) (*LifecycleOrder, error)
	QuoteCheckout(context.Context, *CreateOrderReq) (*CheckoutQuote, error)
	CreateOrder(context.Context, *CreateOrderReq) (*CreateOrderResp, error)
	CancelOrder(context.Context, *CancelOrderReq) (*CancelOrderResp, error)
}
