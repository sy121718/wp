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

// MyProfilePageTemplate 是“我的资料”整页模板。
const MyProfilePageTemplate = "admin/my/profile.html"

// MyProfilePage 渲染当前登录人的资料页；不读取任何 URL 上的用户标识。
func (h *Handle) MyProfilePage(c *gin.Context) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		view.FailStatus(c, http.StatusUnauthorized, adminErrScene, adminenums.Err(adminenums.MsgUnauthorized))
		return
	}
	profile, err := h.admin.AdminProfileForPage(c.Request.Context(), uid)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	view.RenderPage(c, MyProfilePageTemplate, &admindto.AdminProfilePageResp{Profile: profile})
}

// MyProfileUpdate 只更新当前登录人的可编辑字段，成功交 HTML 成功片段。
func (h *Handle) MyProfileUpdate(c *gin.Context) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		view.FailStatus(c, http.StatusUnauthorized, adminErrScene, adminenums.Err(adminenums.MsgUnauthorized))
		return
	}
	req, err := binding.ParseForm[admindto.AdminProfileUpdateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.admin.UpdateAdminProfile(c.Request.Context(), uid, req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.Success(c)
}
