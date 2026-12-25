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


// MyProfilePage 渲染当前登录人的资料页；不读取任何 URL 上的用户标识。
func (h *Handle) MyProfilePage(c *web.Ctx) (any, error) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return nil, facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}

	ctx := c.Request().Context()

	profile, err := h.admin.AdminProfileForPage(ctx, uid)
	if err != nil {
		return nil, err
	}

	return &admindto.AdminProfilePageResp{Profile: profile}, nil
}

// MyProfileUpdate 只更新当前登录人的可编辑字段，成功交统一 Action 出口。
func (h *Handle) MyProfileUpdate(c *web.Ctx) error {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}

	req, err := binding.Form[admindto.AdminProfileUpdateReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.admin.UpdateAdminProfile(ctx, uid, req)
	if err != nil {
		return err
	}

	return nil
}

// MyHomePrefUpdate 更新当前登录人的首页双标签偏好及按 (project,site) 隔离的上次标签。
func (h *Handle) MyHomePrefUpdate(c *web.Ctx) error {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	req, err := binding.JSON[admindto.HomePrefUpdateReq](c)
	if err != nil {
		return err
	}
	if h.homePrefs == nil {
		return nil
	}
	return h.homePrefs.SaveHomeTabPref(c.Request().Context(), uid, req.Pref, req.ProjectID, req.SiteID, req.LastTab)
}
