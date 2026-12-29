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
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/pkg/web/sitehttps"
)

type CartPublicHandle struct {
	svc   *cartservice.Service
	view  func(context.Context, *cartdto.CartViewReq) (*cartdto.CartSnapshot, error)
	quote func(context.Context, *cartdto.CartCheckoutReq) (*cartdto.CheckoutQuoteResp, error)
	saved *cartservice.SavedService
}

func NewCartPublicHandle(svc *cartservice.Service) *CartPublicHandle {
	return &CartPublicHandle{svc: svc, view: svc.View, quote: svc.CheckoutQuote}
}

func checkoutCtxWithMeta(c *web.Ctx, req *cartdto.CartCheckoutReq) context.Context {
	checkoutRequestMetadata(c, req)
	return cartCtx(c)
}

func cartCtx(c *web.Ctx) context.Context {
	ctx := c.Context()
	if _, siteID, domain, _, ok := builtin.SiteScopeFromCtx(c); ok {
		return cartservice.WithSiteScope(ctx, siteID, domain)
	}
	return ctx
}

func isShowcaseOnly(c *web.Ctx) bool {
	_, _, _, salesMode, ok := builtin.SiteScopeFromCtx(c)
	return ok && salesMode == "showcase"
}

func enforceCartSiteProject(c *web.Ctx, projectID *string) error {
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if strings.TrimSpace(*projectID) != "" && *projectID != trustedProjectID {
			return cartenums.SiteForbidden()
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

	return h.view(ctx, req)
}

func (h *CartPublicHandle) Add(c *web.Ctx) (web.Result, error) {
	if isShowcaseOnly(c) {
		return nil, cartenums.SiteForbidden()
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
		return nil, cartenums.SiteForbidden()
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
		return nil, cartenums.SiteForbidden()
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
	*cookie = c.CookieValue(cartcontract.CartCookieName)
	*visitor = c.CookieValue("gw_vis")
	*userID = nil
	if id := actor.VisitorID(c.Context()); id != 0 {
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

func writeCartCookie(c *web.Ctx, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	cookie := &http.Cookie{Name: cartcontract.CartCookieName, Value: value, Path: "/", MaxAge: cartcontract.CartCookieMaxAgeSeconds, HttpOnly: true, Secure: sitehttps.Enabled(), SameSite: http.SameSiteLaxMode}

	c.WriteCookie(cookie)
}

func checkoutRequestMetadata(c *web.Ctx, req *cartdto.CartCheckoutReq) {
	req.AcquisitionID = c.CookieValue("gw_aff")
	req.AcquisitionActorKey = c.GetString(usercontract.VisitorAcquisitionContextKey)
	req.CheckoutActorKey = c.GetString(usercontract.VisitorCSRFContextKey)
	req.Cookie = c.CookieValue(cartcontract.CartCookieName)
	req.Tracking = cartdto.TrackCookies{Current: c.CookieValue("gw_src"), First: c.CookieValue("gw_first"), Session: c.CookieValue("gw_sess"), Trail: c.CookieValue("gw_trail"), Visitor: c.CookieValue("gw_vis")}
	req.UserID = nil
	if id := actor.VisitorID(c.Context()); id != 0 {
		req.UserID = &id
	}
	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request().UserAgent()
}

func (h *CartPublicHandle) Quote(c *web.Ctx) (any, error) {
	if isShowcaseOnly(c) {
		return nil, cartenums.SiteForbidden()
	}
	req, err := binding.Form[cartdto.CartAddReq](c)
	if err != nil {
		return nil, err
	}
	if err := enforceCartSiteProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.Quote(cartCtx(c), req)
}

// CheckoutQuote 与正式结算共用编码适配、可信站点和请求元数据，只交固定HTML片段。
func (h *CartPublicHandle) CheckoutQuote(c *web.Ctx) (any, error) {
	if isShowcaseOnly(c) {
		return nil, cartenums.SiteForbidden()
	}
	form, err := binding.Form[cartdto.CheckoutFormReq](c)
	if err != nil {
		return nil, err
	}
	req := checkoutFromForm(form)
	if err := enforceCartSiteProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	ctx := checkoutCtxWithMeta(c, req)
	return h.quote(ctx, req)
}

func savedOwner(c *web.Ctx) usercontract.SavedOwner {
	project, site, _, _, _ := builtin.SiteScopeFromCtx(c)
	return usercontract.SavedOwner{ProjectID: project, SiteID: site, UserID: actor.VisitorID(c.Context()), GuestKey: c.GetString(usercontract.VisitorAcquisitionContextKey)}
}
func (h *CartPublicHandle) Recent(c *web.Ctx) (any, error) {
	req, err := binding.Form[cartdto.RecentReq](c)
	if err != nil {
		return nil, err
	}
	if isShowcaseOnly(c) {
		return nil, cartenums.SiteForbidden()
	}
	return h.svc.Recent(c.Context(), savedOwner(c), req)
}

func (h *CartPublicHandle) Saved(c *web.Ctx) (any, error) {
	req, err := binding.Query[cartdto.SavedQueryReq](c)
	if err != nil {
		return nil, err
	}
	if isShowcaseOnly(c) {
		return nil, cartenums.SiteForbidden()
	}
	return h.saved.Board(c.Context(), savedOwner(c), req)
}
func (h *CartPublicHandle) ChangeSaved(c *web.Ctx) error {
	req, err := binding.Form[cartdto.SavedChangeReq](c)
	if err != nil {
		return err
	}
	if isShowcaseOnly(c) {
		return cartenums.SiteForbidden()
	}
	return h.saved.Change(c.Context(), savedOwner(c), req)
}

func (h *CartPublicHandle) Reorder(c *web.Ctx) (any, error) {
	if isShowcaseOnly(c) {
		return nil, cartenums.SiteForbidden()
	}
	req, err := binding.Form[cartdto.ReorderReq](c)
	if err != nil {
		return nil, err
	}
	if err = enforceCartSiteProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	snap, err := h.svc.Reorder(cartCtx(c), req)
	if err != nil {
		return nil, err
	}
	writeCartCookie(c, snap.Cookie)
	return snap, nil
}
