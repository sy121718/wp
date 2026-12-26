package carthttp

import (
	"context"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	cartservice "go_wp/internal/module/cart/service"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/pkg/web/sitehttps"
)

type CartPublicHandle struct{ svc cartcontract.CartService }

func NewCartPublicHandle(svc cartcontract.CartService) *CartPublicHandle {
	return &CartPublicHandle{svc: svc}
}

func checkoutCtxWithMeta(c *web.Ctx, req *cartdto.CartCheckoutReq) context.Context {
	checkoutRequestMetadata(c, req)
	return cartCtx(c)
}

func cartCtx(c *web.Ctx) context.Context {
	ctx := c.Request().Context()
	if _, siteID, domain, _, ok := builtin.SiteScopeFromCtx(c); ok {
		return cartservice.WithSiteScope(ctx, siteID, domain)
	}
	return ctx
}

func isShowcaseOnly(c *web.Ctx) bool {
	_, _, _, salesMode, ok := builtin.SiteScopeFromCtx(c)
	return ok && salesMode == "showcase"
}

func cartForbiddenErr() error {
	return facing.WithStatus(facing.New(cartenums.ErrInvalidParam), http.StatusForbidden)
}

func enforceCartSiteProject(c *web.Ctx, projectID *string) error {
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if strings.TrimSpace(*projectID) != "" && *projectID != trustedProjectID {
			return cartForbiddenErr()
		}
		*projectID = trustedProjectID
	}
	return nil
}

func (h *CartPublicHandle) View(c *web.Ctx) (any, error) {
	req, err := binding.Query[cartdto.CartViewReq](c)
	if err != nil {
		return nil, err
	}

	err = enforceCartSiteProject(c, &req.ProjectID)
	if err != nil {
		return nil, err
	}

	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	ctx := cartCtx(c)

	data, err := h.svc.View(ctx, req)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func (h *CartPublicHandle) Add(c *web.Ctx) (web.Result, error) {
	if isShowcaseOnly(c) {
		return nil, cartForbiddenErr()
	}

	req, err := binding.Form[cartdto.CartAddReq](c)
	if err != nil {
		return nil, err
	}

	err = enforceCartSiteProject(c, &req.ProjectID)
	if err != nil {
		return nil, err
	}

	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	ctx := cartCtx(c)

	data, err := h.svc.Add(ctx, req)
	if err != nil {
		return nil, err
	}

	return respondCartMutation(c, "add", data), nil
}

func (h *CartPublicHandle) SetQuantity(c *web.Ctx) (web.Result, error) {
	if isShowcaseOnly(c) {
		return nil, cartForbiddenErr()
	}

	req, err := binding.Form[cartdto.CartSetQuantityReq](c)
	if err != nil {
		return nil, err
	}

	err = enforceCartSiteProject(c, &req.ProjectID)
	if err != nil {
		return nil, err
	}

	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	ctx := cartCtx(c)

	data, err := h.svc.SetQuantity(ctx, req)
	if err != nil {
		return nil, err
	}

	return respondCartMutation(c, "quantity", data), nil
}

func (h *CartPublicHandle) Clear(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[cartdto.CartViewReq](c)
	if err != nil {
		return nil, err
	}

	err = enforceCartSiteProject(c, &req.ProjectID)
	if err != nil {
		return nil, err
	}

	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	ctx := cartCtx(c)

	data, err := h.svc.Clear(ctx, req)
	if err != nil {
		return nil, err
	}

	return respondCartMutation(c, "clear", data), nil
}

func checkoutFromForm(r *cartdto.CheckoutFormReq) *cartdto.CartCheckoutReq {
	r.Shipping = ordercontract.OrderAddress{Name: r.ShipName, Phone: r.ShipPhone, Country: r.Country, Province: r.Province, City: r.City, District: r.District, Address: r.Address, Zip: r.Zip}
	r.Billing = ordercontract.OrderAddress{Name: r.BillName, Phone: r.BillPhone, Country: r.BillCountry, Province: r.BillProvince, City: r.BillCity, District: r.BillDistrict, Address: r.BillAddress, Zip: r.BillZip}
	return &r.CartCheckoutReq
}

func (h *CartPublicHandle) Checkout(c *web.Ctx) (web.Result, error) {
	if isShowcaseOnly(c) {
		return nil, cartForbiddenErr()
	}

	form, err := binding.Form[cartdto.CheckoutFormReq](c)
	if err != nil {
		return nil, err
	}
	req := checkoutFromForm(form)

	err = enforceCartSiteProject(c, &req.ProjectID)
	if err != nil {
		return nil, err
	}

	ctx := checkoutCtxWithMeta(c, req)

	data, err := h.svc.Checkout(ctx, req)
	if err != nil {
		return nil, err
	}

	writeCartCookie(c, data.Cookie)
	if view.IsFragment(c) {
		return c.Fragment("site/cart_checkout.html", data), nil
	}
	return web.OK(data), nil
}

func fillCartVisitor(c *web.Ctx, cookie, visitor *string, userID **uint64) {
	*cookie = requestCookie(c, cartcontract.CartCookieName)
	*visitor = requestCookie(c, "gw_vis")
	*userID = nil
	if id := actor.VisitorID(c.Request().Context()); id != 0 {
		*userID = &id
	}
}

func respondCartMutation(c *web.Ctx, receipt string, data *cartdto.CartSnapshot) web.Result {
	writeCartCookie(c, data.Cookie)
	if view.IsFragment(c) {
		return c.Fragment("site/cart_changed.html", &cartdto.CartChangedResp{Receipt: receipt})
	}
	return web.OK(data)
}

func requestCookie(c *web.Ctx, name string) string { value, _ := c.Cookie(name); return value }

func writeCartCookie(c *web.Ctx, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	cookie := &http.Cookie{Name: cartcontract.CartCookieName, Value: value, Path: "/", MaxAge: cartcontract.CartCookieMaxAgeSeconds, HttpOnly: true, Secure: sitehttps.Enabled(), SameSite: http.SameSiteLaxMode}

	c.Writer().Header().Add("Set-Cookie", cookie.String())
}

func checkoutRequestMetadata(c *web.Ctx, req *cartdto.CartCheckoutReq) {
	req.Cookie = requestCookie(c, cartcontract.CartCookieName)
	req.Tracking = cartdto.TrackCookies{Current: requestCookie(c, "gw_src"), First: requestCookie(c, "gw_first"), Session: requestCookie(c, "gw_sess"), Trail: requestCookie(c, "gw_trail"), Visitor: requestCookie(c, "gw_vis")}
	req.UserID = nil
	if id := actor.VisitorID(c.Request().Context()); id != 0 {
		req.UserID = &id
	}
	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request().UserAgent()
}
