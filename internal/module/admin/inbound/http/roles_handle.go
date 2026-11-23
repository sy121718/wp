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
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

const (
	RolesPageTemplate             = "admin/system/roles"
	RoleFormPageTemplate          = "admin/system/role_form.html"
	RolePermissionsDrawerTemplate = "admin/system/role_permissions_drawer.html"
)

func (h *Handle) RoleList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.role.RoleList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RoleDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.role.RoleDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RoleCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleCreateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.role.RoleCreate(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RoleUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleUpdateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.role.RoleUpdate(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RoleDelete(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleDeleteReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.role.RoleDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RoleMenuList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleMenuListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.role.RoleMenuList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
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
		view.FailParam(c, "admin")
		return
	}
	res, err := h.role.RoleUserList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RoleUserSave(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RoleUserSaveReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		view.FailStatus(c, 401, "admin", facing.New(adminenums.MsgUnauthorized))
		return
	}
	req.OperatorID = uid
	res, err := h.role.RoleUserSave(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, res)
}

func (h *Handle) RolesPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.role.RoleList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	page, limit := req.GetPage(), req.GetLimit()
	keyword := strings.TrimSpace(req.Keyword)
	data := &admindto.RoleListPageResp{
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

// RolesNewPage 渲染角色新建页：单实体表单，不读列表。
func (h *Handle) RolesNewPage(c *gin.Context) {
	view.RenderPage(c, RoleFormPageTemplate, &admindto.RoleFormPageResp{CancelHref: "/admin/roles"})
}

// RolesEditPage 渲染角色编辑页：角色事实由 service 读取。
func (h *Handle) RolesEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RoleDetailReq](c)
	if err != nil {
		view.FailParam(c, adminErrScene)
		return
	}
	role, err := h.role.RoleDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, "admin.roleEdit", err)
		return
	}
	if role == nil || role.ID != req.ID {
		view.FailScene(c, "admin.roleEdit", adminenums.Err(adminenums.ErrRoleNotFound))
		return
	}
	view.RenderPage(c, RoleFormPageTemplate, &admindto.RoleFormPageResp{
		Role:       role,
		CancelHref: "/admin/roles",
	})
}

func (h *Handle) RolesCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RoleFormReq](c)
	if !ok {
		return
	}
	if strings.TrimSpace(req.RoleCode) == "" {
		view.FailScene(c, "admin.write", adminenums.BadRequest())
		return
	}
	status := req.Status
	if err := h.role.RoleCreate(c.Request.Context(), &admindto.RoleCreateReq{
		RoleCode: req.RoleCode, RoleName: req.RoleName, Status: &status,
		SortOrder: req.SortOrder, Remark: req.Remark,
	}); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "roles"})
}

func (h *Handle) RolesUpdate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RoleFormReq](c)
	if !ok {
		return
	}
	if req.ID == 0 {
		view.FailScene(c, "admin.write", adminenums.BadRequest())
		return
	}
	if err := h.role.RoleUpdate(c.Request.Context(), &admindto.RoleUpdateReq{
		ID: req.ID, RoleName: req.RoleName, Status: req.Status,
		SortOrder: req.SortOrder, Remark: req.Remark,
	}); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "roles"})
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
		view.FailScene(c, "admin.write", err)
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
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c)
}

func flattenPermissionTree(nodes []admindto.MenuTreeNode, depth int, checked map[uint64]struct{}, out *[]admindto.PermTreeRow) {
	for _, n := range nodes {
		_, ok := checked[n.ID]
		*out = append(*out, admindto.PermTreeRow{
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

func (h *Handle) rolePermissionsDrawerData(c *gin.Context, roleID uint64) (*admindto.RolePermissionsDrawerView, error) {
	tree, err := h.role.RolePermissionTree(c.Request.Context(), roleID)
	if err != nil {
		return nil, err
	}
	checkedIDs := tree.MenuIDs
	checked := make(map[uint64]struct{}, len(checkedIDs))
	for _, id := range checkedIDs {
		checked[id] = struct{}{}
	}
	rows := make([]admindto.PermTreeRow, 0, len(checked)+64)
	flattenPermissionTree(tree.Tree, 1, checked, &rows)
	return &admindto.RolePermissionsDrawerView{Role: tree, Rows: rows}, nil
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
