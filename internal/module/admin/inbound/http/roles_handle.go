package adminhttp

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

const (
	RolesPageTemplate             = "admin/system/roles"
	RolePermissionsDrawerTemplate = "admin/system/role_permissions_drawer.html"
)

type rolePermissionsDrawerView struct {
	Role *admindto.RolePermissionTreeResp
	Rows []permTreeRow
}

type permTreeRow struct {
	ID    uint64
	Title string
	Type  int
	Depth int

	ParentID uint64

	PermissionCodes []string
	Status          int
	Checked         bool
	HasChildren     bool
}

func (h *Handle) RoleList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.role.RoleList(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RoleDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleDetailReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.role.RoleDetail(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RoleCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleCreateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.role.RoleCreate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RoleUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleUpdateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.role.RoleUpdate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RoleDelete(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleDeleteReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.role.RoleDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RoleMenuList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleMenuListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.role.RoleMenuList(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

// RoleMenuSave 保存角色菜单授权，返回 Jet 成功或错误片段。
func (h *Handle) RoleMenuSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[admindto.RoleMenuSaveReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if req.OperatorID == 0 {
		view.FailStatus(c, http.StatusUnauthorized, adminErrScene, adminenums.Err(adminenums.MsgUnauthorized))
		return
	}
	if _, err := h.role.RoleMenuSave(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.Success(c)
}

func (h *Handle) RoleUserList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleUserListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.role.RoleUserList(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RoleUserSave(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleUserSaveReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		response.ErrorWithMessage(c, 401, adminenums.MsgUnauthorized)
		return
	}
	req.OperatorID = uid
	res, err := h.role.RoleUserSave(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, res)
}

func (h *Handle) RolesPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.role.RoleList(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	page, limit := req.GetPage(), req.GetLimit()
	keyword := strings.TrimSpace(req.Keyword)
	data := &admindto.RoleListPageResp{
		Menu:          "roles",
		Rows:          res.List,
		Total:         res.Total,
		FilterKeyword: keyword,
	}
	if !view.AttachPaginationView(data, "/admin/roles",
		map[string]string{"keyword": keyword},
		pagination.Page{Total: res.Total, Page: page, Limit: limit}) {
		logger.Scene("admin").Error(errors.New("角色视图缺少 Pagination 字段"), "分页事实挂载失败")
	}
	view.RenderPage(c, RolesPageTemplate, data)
}

func (h *Handle) RolesCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RoleCreateReq](c)
	if !ok {
		return
	}
	if err := h.role.RoleCreate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) RolesUpdate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RoleUpdateReq](c)
	if !ok {
		return
	}
	if err := h.role.RoleUpdate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) RolesDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RoleDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if err := h.role.RoleDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) RolesBulkDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RoleDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if err := h.role.RoleDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c)
}

func flattenPermissionTree(nodes []admindto.MenuTreeNode, depth int, checked map[uint64]struct{}, out *[]permTreeRow) {
	for _, n := range nodes {
		_, ok := checked[n.ID]
		*out = append(*out, permTreeRow{
			ID: n.ID, Title: n.Title, Type: n.Type,
			Depth:    depth,
			ParentID: n.ParentID, PermissionCodes: n.PermissionCodes,
			Status: n.Status, Checked: ok, HasChildren: len(n.Children) > 0,
		})
		if len(n.Children) > 0 {
			flattenPermissionTree(n.Children, depth+1, checked, out)
		}
	}
}

func (h *Handle) rolePermissionsDrawerData(c *gin.Context, roleID uint64) (*rolePermissionsDrawerView, error) {
	tree, err := h.role.RolePermissionTree(c.Request.Context(), roleID)
	if err != nil {
		return nil, err
	}
	checkedIDs := tree.MenuIDs
	checked := make(map[uint64]struct{}, len(checkedIDs))
	for _, id := range checkedIDs {
		checked[id] = struct{}{}
	}
	rows := make([]permTreeRow, 0, len(checked)+64)
	flattenPermissionTree(tree.Tree, 1, checked, &rows)
	return &rolePermissionsDrawerView{Role: tree, Rows: rows}, nil
}

// RolePermissionsDrawer 返回角色权限树的 Jet 表单。
func (h *Handle) RolePermissionsDrawer(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseQuery[admindto.RoleMenuListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
		return
	}
	data, err := h.rolePermissionsDrawerData(c, req.RoleID)
	if err != nil {
		view.FailScene(c, "admin.rolePermissions", err)
		return
	}
	view.RenderFragment(c, RolePermissionsDrawerTemplate, data)
}
