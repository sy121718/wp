package carthttp

import (
	"context"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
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

func enforceCartSiteProject(c *web.Ctx, projectID *string) bool {
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if strings.TrimSpace(*projectID) != "" && *projectID != trustedProjectID {
			c.AbortWithStatus(http.StatusForbidden)
			return false
		}
		*projectID = trustedProjectID
	}
	return true
}

func (h *CartPublicHandle) View(c *web.Ctx) {
	req, err := binding.ParseQuery[cartdto.CartViewReq](c)
	if err != nil {
		pageview.FailParam(c, "cart")
		return
	}
	if !enforceCartSiteProject(c, &req.ProjectID) {
		return
	}
	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	data, err := h.svc.View(cartCtx(c), req)
	if err != nil {
		pageview.FailScene(c, "cart", err)
		return
	}
	response.Success(c, data)
}

func (h *CartPublicHandle) Add(c *web.Ctx) {
	if isShowcaseOnly(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	req, err := binding.ParseForm[cartdto.CartAddReq](c)
	if err != nil {
		pageview.FailParam(c, "cart")
		return
	}
	if !enforceCartSiteProject(c, &req.ProjectID) {
		return
	}
	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	data, err := h.svc.Add(cartCtx(c), req)
	if err != nil {
		pageview.FailScene(c, "cart", err)
		return
	}
	respondCartMutation(c, "add", data)
}

func (h *CartPublicHandle) SetQuantity(c *web.Ctx) {
	if isShowcaseOnly(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	req, err := binding.ParseForm[cartdto.CartSetQuantityReq](c)
	if err != nil {
		pageview.FailParam(c, "cart")
		return
	}
	if !enforceCartSiteProject(c, &req.ProjectID) {
		return
	}
	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	data, err := h.svc.SetQuantity(cartCtx(c), req)
	if err != nil {
		pageview.FailScene(c, "cart", err)
		return
	}
	respondCartMutation(c, "quantity", data)
}

func (h *CartPublicHandle) Clear(c *web.Ctx) {
	req, err := binding.ParseForm[cartdto.CartViewReq](c)
	if err != nil {
		pageview.FailParam(c, "cart")
		return
	}
	if !enforceCartSiteProject(c, &req.ProjectID) {
		return
	}
	fillCartVisitor(c, &req.Cookie, &req.VisitorKey, &req.UserID)
	data, err := h.svc.Clear(cartCtx(c), req)
	if err != nil {
		pageview.FailScene(c, "cart", err)
		return
	}
	respondCartMutation(c, "clear", data)
}

func (h *CartPublicHandle) Checkout(c *web.Ctx) {
	if isShowcaseOnly(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	req, err := binding.ParseForm[cartdto.CartCheckoutReq](c)
	if err != nil {
		pageview.FailParam(c, "cart")
		return
	}
	if !enforceCartSiteProject(c, &req.ProjectID) {
		return
	}
	data, err := h.svc.Checkout(checkoutCtxWithMeta(c, req), req)
	if err != nil {
		pageview.FailScene(c, "cart", err)
		return
	}
	writeCartCookie(c, data.Cookie)
	if pageview.IsFragment(c) {
		pageview.RenderFragment(c, "fragments/site_cart_checkout.html", data)
		return
	}
	response.Success(c, data)
}

func fillCartVisitor(c *web.Ctx, cookie, visitor *string, userID **uint64) {
	*cookie = requestCookie(c, cartcontract.CartCookieName)
	*visitor = requestCookie(c, "gw_vis")
	if raw, exists := c.Get(usercontract.VisitorContextKey); exists {
		if id, ok := raw.(uint64); ok && id != 0 {
			*userID = &id
		}
	}
}

func respondCartMutation(c *web.Ctx, receipt string, data *cartdto.CartSnapshot) {
	writeCartCookie(c, data.Cookie)
	if pageview.IsFragment(c) {
		pageview.RenderFragment(c, "fragments/site_cart_changed.html", &cartdto.CartChangedResp{Receipt: receipt})
		return
	}
	response.Success(c, data)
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
	if raw, exists := c.Get(usercontract.VisitorContextKey); exists {
		if id, ok := raw.(uint64); ok && id != 0 {
			req.UserID = &id
		}
	}
	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request().UserAgent()
}
