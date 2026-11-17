package adminhttp

import (
	"errors"
	"net/http"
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
	MenusPageTemplate      = "admin/system/menus"
	MenuEditDrawerTemplate = "admin/system/menu_edit_drawer.html"
)

type menuEditView struct {
	MenuEdit    *admindto.MenuDetailResp
	PermChoices []permChoiceGroup
	Parents     []admindto.MenuParentChoice
}

func (h *Handle) MenuTree(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.MenuTreeReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	list, err := h.menu.MenuTree(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, list)
}

func (h *Handle) MenuDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.MenuDetailReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	res, err := h.menu.MenuDetail(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) MenuCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.MenuCreateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	if err := h.menu.MenuCreate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) MenuUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.MenuUpdateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	if err := h.menu.MenuUpdate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) MenuDelete(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.MenuDeleteReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	if err := h.menu.MenuDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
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
		response.ParamError(c)
		return
	}
	page, limit := req.GetPage(), req.GetLimit()
	keyword := strings.TrimSpace(req.Keyword)
	res, err := h.menu.MenuPage(c.Request.Context(), page, limit, keyword)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	// 列表页的行内编辑同样要带权限点清单：读失败就让整页失败，
	// 否则每一行打开抽屉都看不到可绑定的权限点。
	permChoices, err := h.buildPermChoices(c, nil)
	if err != nil {
		response.ErrorStatusAuto(c, "admin.menus", err)
		return
	}
	data := &admindto.MenuListPageResp{
		Menu:          "menus",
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

// MenusEditFragment 返回由 Jet 渲染的菜单编辑抽屉。
func (h *Handle) MenusEditFragment(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseQuery[admindto.MenuDetailReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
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
	data, err := menuEditData(c, h, row)
	if err != nil {
		view.FailScene(c, "admin.menuEdit", err)
		return
	}
	view.RenderFragment(c, MenuEditDrawerTemplate, data)
}

// menuEditData 交付字段与候选事实；任何候选读取失败均拒绝整个抽屉。
func menuEditData(c *gin.Context, h *Handle, row *admindto.MenuDetailResp) (*menuEditView, error) {
	choices, err := h.buildPermChoices(c, row.PermissionCodes)
	if err != nil {
		return nil, err
	}
	parents, err := h.menu.MenuParentOptions(c.Request.Context(), row.ID)
	if err != nil {
		return nil, err
	}
	return &menuEditView{
		MenuEdit:    row,
		PermChoices: choices,
		Parents:     parents,
	}, nil
}

func (h *Handle) MenusCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.MenuCreateReq](c)
	if !ok {
		return
	}
	if err := h.menu.MenuCreate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	response.Success(c)
}

// MenusUpdate 只绑定抽屉可编辑字段，未编辑字段保持原值。
func (h *Handle) MenusUpdate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[admindto.MenuUpdateFormReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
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
	view.Success(c)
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
		response.ErrorStatusAuto(c, "admin.write", adminenums.BadRequest())
		return
	}
	id := ids[0]
	nodes, err := h.menu.MenuTree(c.Request.Context(), &admindto.MenuTreeReq{})
	if err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	if !adminMenuTreeHas(nodes, id) {
		response.ErrorStatusAuto(c, "admin.write", adminenums.Err(adminenums.ErrMenuNotFound))
		return
	}
	if err := h.menu.MenuDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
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
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c)
}
