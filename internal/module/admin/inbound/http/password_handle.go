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

// MyPasswordPageTemplate 是“修改密码”整页模板。
const MyPasswordPageTemplate = "admin/my/password.html"

// MyPasswordPage 渲染当前登录人的改密页；成功提交后回到本页并带提示标记。
func (h *Handle) MyPasswordPage(c *web.Ctx) (web.Result, error) {
	if builtin.CurrentUserID(c) == 0 {
		return nil, facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	req, err := binding.Query[admindto.MyPasswordPageReq](c)
	if err != nil {
		return nil, err
	}
	return c.View(MyPasswordPageTemplate, &admindto.MyPasswordPageResp{
		PasswordChanged: req.Changed == "1",
	}), nil
}

// MyPasswordUpdate 校验旧密码后更新当前登录人的密码，成功交 HTML 成功片段。
func (h *Handle) MyPasswordUpdate(c *web.Ctx) (web.Result, error) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return nil, facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	req, err := binding.Form[admindto.AdminPasswordUpdateReq](c)
	if err != nil {
		return nil, err
	}
	return web.Done(h.admin.UpdateAdminPassword(c.Request().Context(), uid, req))
}
