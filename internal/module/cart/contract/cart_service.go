package cartcontract

import (
	"context"

	cartdto "go_wp/internal/module/cart/dto"
)

const (
	CartCookieName = "gw_cart"

	CartCookieMaxAgeSeconds = 30 * 24 * 3600
)

type CartService interface {
	CheckoutQuote(context.Context, *cartdto.CartCheckoutReq) (*cartdto.CheckoutQuoteResp, error)
	Quote(context.Context, *cartdto.CartAddReq) (*cartdto.CartQuoteResp, error)
	Add(ctx context.Context, req *cartdto.CartAddReq) (res *cartdto.CartSnapshot, err error)

	SetQuantity(ctx context.Context, req *cartdto.CartSetQuantityReq) (res *cartdto.CartSnapshot, err error)

	Clear(ctx context.Context, req *cartdto.CartViewReq) (res *cartdto.CartSnapshot, err error)

	View(ctx context.Context, req *cartdto.CartViewReq) (res *cartdto.CartSnapshot, err error)

	Checkout(ctx context.Context, req *cartdto.CartCheckoutReq) (res *cartdto.CheckoutResp, err error)
}
