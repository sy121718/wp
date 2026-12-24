package adminhttp

import (
	"net/http"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// MyProfilePageTemplate 是“我的资料”整页模板。
const MyProfilePageTemplate = "admin/my/profile.html"

// MyProfilePage 渲染当前登录人的资料页；不读取任何 URL 上的用户标识。
func (h *Handle) MyProfilePage(c *web.Ctx) (web.Result, error) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return nil, facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	profile, err := h.admin.AdminProfileForPage(c.Request().Context(), uid)
	if err != nil {
		return nil, err
	}
	return c.View(MyProfilePageTemplate, &admindto.AdminProfilePageResp{Profile: profile}), nil
}

// MyProfileUpdate 只更新当前登录人的可编辑字段，成功交 HTML 成功片段。
func (h *Handle) MyProfileUpdate(c *web.Ctx) (web.Result, error) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return nil, facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	req, err := binding.Form[admindto.AdminProfileUpdateReq](c)
	if err != nil {
		return nil, err
	}
	return web.Done(h.admin.UpdateAdminProfile(c.Request().Context(), uid, req))
}
