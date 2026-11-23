package adminhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
)

// MyPasswordPageTemplate 是“修改密码”整页模板。
const MyPasswordPageTemplate = "admin/my/password.html"

// MyPasswordPage 渲染当前登录人的改密页；成功提交后回到本页并带提示标记。
func (h *Handle) MyPasswordPage(c *gin.Context) {
	if builtin.CurrentUserID(c) == 0 {
		view.FailStatus(c, http.StatusUnauthorized, adminErrScene, adminenums.Err(adminenums.MsgUnauthorized))
		return
	}
	req, err := binding.ParseQuery[admindto.MyPasswordPageReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	view.RenderPage(c, MyPasswordPageTemplate, &admindto.MyPasswordPageResp{
		PasswordChanged: req.Changed == "1",
	})
}

// MyPasswordUpdate 校验旧密码后更新当前登录人的密码，成功交 HTML 成功片段。
func (h *Handle) MyPasswordUpdate(c *gin.Context) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		view.FailStatus(c, http.StatusUnauthorized, adminErrScene, adminenums.Err(adminenums.MsgUnauthorized))
		return
	}
	req, err := binding.ParseForm[admindto.AdminPasswordUpdateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.admin.UpdateAdminPassword(c.Request.Context(), uid, req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.Success(c)
}
