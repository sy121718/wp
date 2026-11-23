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
	MenusPageTemplate    = "admin/system/menus"
	MenuFormPageTemplate = "admin/system/menu_form.html"
)

func (h *Handle) MenuTree(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.MenuTreeReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	list, err := h.menu.MenuTree(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, list)
}

func (h *Handle) MenuDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.MenuDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.menu.MenuDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) MenuCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.MenuCreateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	if err := h.menu.MenuCreate(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) MenuUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.MenuUpdateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	if err := h.menu.MenuUpdate(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) MenuDelete(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.MenuDeleteReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	if err := h.menu.MenuDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func adminMenuTreeHas(nodes []admindto.MenuTreeNode, id uint64) bool {
	for _, n := range nodes {
		if n.ID == id {
			return true
		}
		if adminMenuTreeHas(n.Children, id) {
			return true
		}
	}
	return false
}

func (h *Handle) MenusPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.MenuPageListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	page, limit := req.GetPage(), req.GetLimit()
	keyword := strings.TrimSpace(req.Keyword)
	res, err := h.menu.MenuPage(c.Request.Context(), page, limit, keyword)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	// 列表页的行内编辑同样要带权限点清单：读失败就让整页失败，
	// 否则每一行打开抽屉都看不到可绑定的权限点。
	permChoices, err := h.buildPermChoices(c, nil)
	if err != nil {
		view.FailScene(c, "admin.menus", err)
		return
	}
	data := &admindto.MenuListPageResp{
		Rows:          res.Rows,
		Parents:       res.Parents,
		Total:         res.Total,
		FilterKeyword: keyword,

		SearchMode: keyword != "",

		PermChoices: permChoices,
	}
	if !view.AttachPaginationView(data, "/admin/menus",
		map[string]string{"keyword": keyword},
		pagination.Page{Total: res.Total, Page: page, Limit: limit}) {
		logger.Scene("admin").Error(errors.New("菜单视图缺少 Pagination 字段"), "分页事实挂载失败")
	}
	view.RenderPage(c, MenusPageTemplate, data)
}

// MenusNewPage 渲染菜单新建页：候选上级与权限点随页交付。
func (h *Handle) MenusNewPage(c *gin.Context) {
	data, err := menuFormData(c, h, nil)
	if err != nil {
		view.FailScene(c, "admin.menuEdit", err)
		return
	}
	view.RenderPage(c, MenuFormPageTemplate, data)
}

// MenusEditPage 渲染菜单编辑页：菜单事实与候选由 service 读取。
func (h *Handle) MenusEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.MenuDetailReq](c)
	if err != nil {
		view.FailParam(c, adminErrScene)
		return
	}
	row, err := h.menu.MenuDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, "admin.menuEdit", err)
		return
	}
	if row == nil || row.ID != req.ID {
		view.FailScene(c, "admin.menuEdit", adminenums.Err(adminenums.ErrMenuNotFound))
		return
	}
	data, err := menuFormData(c, h, row)
	if err != nil {
		view.FailScene(c, "admin.menuEdit", err)
		return
	}
	view.RenderPage(c, MenuFormPageTemplate, data)
}

// menuFormData 交付字段与候选事实；任何候选读取失败均拒绝整页。
func menuFormData(c *gin.Context, h *Handle, row *admindto.MenuDetailResp) (*admindto.MenuFormPageResp, error) {
	var codes []string
	excludeID := uint64(0)
	if row != nil {
		codes = row.PermissionCodes
		excludeID = row.ID
	}
	choices, err := h.buildPermChoices(c, codes)
	if err != nil {
		return nil, err
	}
	parents, err := h.menu.MenuParentOptions(c.Request.Context(), excludeID)
	if err != nil {
		return nil, err
	}
	return &admindto.MenuFormPageResp{
		Menu:        row,
		PermChoices: choices,
		Parents:     parents,
		CancelHref:  "/admin/menus",
	}, nil
}

func (h *Handle) MenusCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.MenuFormReq](c)
	if !ok {
		return
	}
	if err := h.menu.MenuCreate(c.Request.Context(), &admindto.MenuCreateReq{
		PermissionCodes: req.PermissionCodes, Title: req.Title,
		ParentID: req.ParentID, Type: req.Type, Path: req.Path,
		Icon: req.Icon, Status: req.Status, SortOrder: req.SortOrder, Remark: req.Remark,
	}); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "menus"})
}

// MenusUpdate 只绑定页面可编辑字段，未编辑字段保持原值。
func (h *Handle) MenusUpdate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, ok := bindAdminForm[admindto.MenuFormReq](c)
	if !ok {
		return
	}
	if req.ID == 0 {
		view.FailScene(c, "admin.write", adminenums.BadRequest())
		return
	}
	row, err := h.menu.MenuDetail(c.Request.Context(), &admindto.MenuDetailReq{ID: req.ID})
	if err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	if row == nil || row.ID != req.ID {
		view.FailScene(c, "admin.write", adminenums.Err(adminenums.ErrMenuNotFound))
		return
	}
	if err := h.menu.MenuUpdate(c.Request.Context(), &admindto.MenuUpdateReq{
		ID: req.ID, Title: req.Title, ParentID: req.ParentID,
		Type: req.Type, Path: req.Path, Status: req.Status,
		SortOrder: req.SortOrder, Remark: req.Remark,
		PermissionCodes: req.PermissionCodes, Icon: req.Icon,
		TitleKey: row.TitleKey, ExternalURL: row.ExternalURL,
		IsHidden: row.IsHidden, IsPublic: row.IsPublic,
	}); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "menus"})
}

func (h *Handle) MenusDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.MenuDeleteReq](c)
	if !ok {
		return
	}
	ids := req.IDList()
	if rejectBulkDeleteOverLimit(c, ids) {
		return
	}
	if len(ids) == 0 {
		view.FailScene(c, "admin.write", adminenums.BadRequest())
		return
	}
	id := ids[0]
	nodes, err := h.menu.MenuTree(c.Request.Context(), &admindto.MenuTreeReq{})
	if err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	if !adminMenuTreeHas(nodes, id) {
		view.FailScene(c, "admin.write", adminenums.Err(adminenums.ErrMenuNotFound))
		return
	}
	if err := h.menu.MenuDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) MenusBulkDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.MenuDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if err := h.menu.MenuDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c)
}
