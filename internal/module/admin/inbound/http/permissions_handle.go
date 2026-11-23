package adminhttp

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

const (
	PermissionsPageTemplate    = "admin/system/permissions"
	PermissionFormPageTemplate = "admin/system/permission_form.html"
)

func (h *Handle) PermList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.PermListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.perm.PermList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) PermDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.PermDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.perm.PermDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) PermOptions(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.PermOptionsReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.perm.PermOptions(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) PermCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.PermCreateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.perm.PermCreate(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, res)
}

func (h *Handle) PermUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.PermUpdateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.perm.PermUpdate(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, res)
}

func (h *Handle) PermDelete(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.PermDeleteReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.perm.PermDelete(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, res)
}

func (h *Handle) PermissionsPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.PermListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.perm.PermList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	page, limit := req.GetPage(), req.GetLimit()
	code := strings.TrimSpace(req.Code)
	module := strings.TrimSpace(req.Module)
	data := &admindto.PermListPageResp{
		Rows:         res.List,
		Total:        res.Total,
		FilterCode:   code,
		FilterModule: module,
	}
	if !view.AttachPaginationView(data, "/admin/permissions",
		map[string]string{"code": code, "module": module},
		pagination.Page{Total: res.Total, Page: page, Limit: limit}) {
		logger.Scene("admin").Error(errors.New("权限点列表视图缺少 Pagination 字段"), "分页事实挂载失败")
	}
	view.RenderPage(c, PermissionsPageTemplate, data)
}

// PermissionsNewPage 渲染权限点新建页：单实体表单，不读列表。
func (h *Handle) PermissionsNewPage(c *gin.Context) {
	view.RenderPage(c, PermissionFormPageTemplate, &admindto.PermFormPageResp{CancelHref: "/admin/permissions"})
}

// PermissionsEditPage 渲染权限点编辑页：权限事实由 service 读取。
func (h *Handle) PermissionsEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.PermDetailReq](c)
	if err != nil {
		view.FailParam(c, adminErrScene)
		return
	}
	row, err := h.perm.PermDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, "admin.permEdit", err)
		return
	}
	if row == nil || row.ID != req.ID {
		view.FailScene(c, "admin.permEdit", adminenums.Err(adminenums.ErrPermissionNotFound))
		return
	}
	view.RenderPage(c, PermissionFormPageTemplate, &admindto.PermFormPageResp{
		Perm:       row,
		CancelHref: "/admin/permissions",
	})
}

// permAPIMethod 只接受 GET / POST：表单可能提交小写或空值，归一后再交给 service。
func permAPIMethod(raw string) string {
	method := strings.ToUpper(strings.TrimSpace(raw))
	if method != "GET" && method != "POST" {
		return "POST"
	}
	return method
}

func permCreateReqOf(req *admindto.PermFormReq) *admindto.PermCreateReq {
	return &admindto.PermCreateReq{
		PermissionCode: req.PermissionCode, PermissionName: req.PermissionName,
		Module: req.Module, APIPath: req.APIPath, APIMethod: permAPIMethod(req.APIMethod),
		Status: req.Status, Remark: req.Remark,
	}
}

func permUpdateReqOf(req *admindto.PermFormReq) *admindto.PermUpdateReq {
	return &admindto.PermUpdateReq{
		ID: req.ID, PermissionCode: req.PermissionCode, PermissionName: req.PermissionName,
		Module: req.Module, APIPath: req.APIPath, APIMethod: permAPIMethod(req.APIMethod),
		Status: req.Status, Remark: req.Remark,
	}
}

func (h *Handle) PermissionsCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.PermFormReq](c)
	if !ok {
		return
	}
	if _, err := h.perm.PermCreate(c.Request.Context(), permCreateReqOf(req)); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "permissions"})
}

// PermissionsUpdate 原生绑定完整编辑表单，结果由 Jet 输出。
func (h *Handle) PermissionsUpdate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, ok := bindAdminForm[admindto.PermFormReq](c)
	if !ok {
		return
	}
	if req.ID == 0 {
		view.FailScene(c, "admin.write", adminenums.BadRequest())
		return
	}
	if _, err := h.perm.PermUpdate(c.Request.Context(), permUpdateReqOf(req)); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "permissions"})
}

func (h *Handle) PermissionsDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.PermDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if _, err := h.perm.PermDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) PermissionsBulkDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.PermDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	res, err := h.perm.PermDelete(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

// buildPermChoices 把权限点按模块分组，并标出这一行已勾选的那些。
//
// 读失败必须上抛：返回 nil 会被模板当成「没有可绑定的权限点」，用户看不到任何
// 勾选清单，保存时就把原有权限悄悄清掉了。
func (h *Handle) buildPermChoices(c *gin.Context, selected []string) ([]admindto.PermChoiceGroup, error) {
	res, err := h.perm.PermOptions(c.Request.Context(), &admindto.PermOptionsReq{})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	picked := make(map[string]struct{}, len(selected))
	for _, code := range selected {
		picked[code] = struct{}{}
	}

	groups := make([]admindto.PermChoiceGroup, 0, 8)
	index := make(map[string]int, 8)
	for _, opt := range res.List {
		i, ok := index[opt.Module]
		if !ok {
			i = len(groups)
			index[opt.Module] = i
			groups = append(groups, admindto.PermChoiceGroup{Module: opt.Module})
		}
		_, on := picked[opt.PermissionCode]
		groups[i].Items = append(groups[i].Items, admindto.PermChoiceItem{
			Code: opt.PermissionCode, Name: opt.PermissionName, Checked: on,
		})
	}
	return groups, nil
}
