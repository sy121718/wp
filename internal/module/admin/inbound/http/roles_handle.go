package adminhttp

import (
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

const (
	RolesPageTemplate             = "admin/system/roles"
	RoleFormDrawerTemplate        = "admin/system/drawers/role_form.html"
	RolePermissionsDrawerTemplate = "admin/system/drawers/role_permissions_drawer.html"
)

func (h *Handle) RoleList(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.RoleListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.role.RoleList(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

func (h *Handle) RoleDetail(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.RoleDetailReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.role.RoleDetail(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

func (h *Handle) RoleCreate(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[admindto.RoleCreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.role.RoleCreate(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OKMsg(adminenums.MsgSuccess, nil), nil
}

func (h *Handle) RoleUpdate(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[admindto.RoleUpdateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.role.RoleUpdate(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OKMsg(adminenums.MsgSuccess, nil), nil
}

func (h *Handle) RoleDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[admindto.RoleDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.role.RoleDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.OKMsg(adminenums.MsgSuccess, nil), nil
}

func (h *Handle) RoleMenuList(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.RoleMenuListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.role.RoleMenuList(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

// RoleMenuSave 保存角色菜单授权，返回 Jet 成功或错误片段。
func (h *Handle) RoleMenuSave(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[admindto.RoleMenuSaveReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if req.OperatorID == 0 {
		return nil, facing.WithStatus(adminenums.Err(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	if _, err := h.role.RoleMenuSave(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) RoleUserList(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.RoleUserListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.role.RoleUserList(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

func (h *Handle) RoleUserSave(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[admindto.RoleUserSaveReq](c)
	if err != nil {
		return nil, err
	}

	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return nil, facing.WithStatus(facing.New(adminenums.MsgUnauthorized), http.StatusUnauthorized)
	}
	req.OperatorID = uid
	res, err := h.role.RoleUserSave(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(adminenums.MsgSuccess, res), nil
}

func (h *Handle) RolesPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.RoleListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.role.RoleList(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}

	keyword := strings.TrimSpace(req.Keyword)
	data := &admindto.RoleListPageResp{
		Rows:          res.List,
		Total:         res.Total,
		FilterKeyword: keyword,
	}
	data.Pagination = res.Pagination
	return c.View(RolesPageTemplate, data), nil
}

// RolesNewDrawer 渲染角色新建页：单实体表单，不读列表。
func (h *Handle) RolesNewDrawer(c *web.Ctx) (web.Result, error) {
	return c.Fragment(RoleFormDrawerTemplate, &admindto.RoleFormPageResp{}), nil
}

// RolesEditDrawer 渲染角色编辑页：角色事实由 service 读取。
func (h *Handle) RolesEditDrawer(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[admindto.RoleDetailReq](c)
	if err != nil {
		return nil, err
	}
	role, err := h.role.RoleDetail(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	if role == nil || role.ID != req.ID {
		return nil, adminenums.Err(adminenums.ErrRoleNotFound)
	}
	return c.Fragment(RoleFormDrawerTemplate, &admindto.RoleFormPageResp{
		Role: role,
	}), nil
}

func (h *Handle) RolesCreate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.RoleFormReq](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.RoleCode) == "" {
		return nil, adminenums.BadRequest()
	}
	status := req.Status
	if err := h.role.RoleCreate(c.Request().Context(), &admindto.RoleCreateReq{
		RoleCode: req.RoleCode, RoleName: req.RoleName, Status: &status,
		SortOrder: req.SortOrder, Remark: req.Remark,
	}); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) RolesUpdate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.RoleFormReq](c)
	if err != nil {
		return nil, err
	}
	if req.ID == 0 {
		return nil, adminenums.BadRequest()
	}
	if err := h.role.RoleUpdate(c.Request().Context(), &admindto.RoleUpdateReq{
		ID: req.ID, RoleName: req.RoleName, Status: req.Status,
		SortOrder: req.SortOrder, Remark: req.Remark,
	}); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) RolesDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.RoleDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := checkBulkDeleteOverLimit(req.IDList()); err != nil {
		return nil, err
	}
	if err := h.role.RoleDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) RolesBulkDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.RoleDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := checkBulkDeleteOverLimit(req.IDList()); err != nil {
		return nil, err
	}
	if err := h.role.RoleDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func flattenPermissionTree(nodes []admindto.MenuTreeNode, depth int, checked map[uint64]struct{}, out *[]admindto.PermTreeRow) {
	for _, n := range nodes {
		_, ok := checked[n.ID]
		*out = append(*out, admindto.PermTreeRow{
			ID: n.ID, Title: n.Title, Type: n.Type,
			Depth:    depth,
			ParentID: n.ParentID, Method: n.Method, Path: n.Path, Grantable: n.Grantable,
			Status: n.Status, Checked: ok, HasChildren: len(n.Children) > 0,
		})
		if len(n.Children) > 0 {
			flattenPermissionTree(n.Children, depth+1, checked, out)
		}
	}
}

func (h *Handle) rolePermissionsDrawerData(c *web.Ctx, roleID uint64) (*admindto.RolePermissionsDrawerView, error) {
	tree, err := h.role.RolePermissionTree(c.Request().Context(), roleID)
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
func (h *Handle) RolePermissionsDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Query[admindto.RoleMenuListReq](c)
	if err != nil {
		return nil, err
	}
	data, err := h.rolePermissionsDrawerData(c, req.RoleID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(RolePermissionsDrawerTemplate, data), nil
}
