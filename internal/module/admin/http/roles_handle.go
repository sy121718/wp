package adminhttp

import (
	"strings"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) RoleDetail(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.RoleDetailReq](c)
	if err != nil {
		return nil, err
	}

	return h.role.RoleDetail(c.Context(), req)
}

// RoleMenuSave 保存角色菜单授权，返回 Jet 成功或错误片段。
func (h *Handle) RoleMenuSave(c *web.Ctx) error {
	req, err := binding.Form[admindto.RoleMenuSaveReq](c)
	if err != nil {
		return err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if req.OperatorID == 0 {
		return adminenums.Err(adminenums.MsgUnauthorized)
	}
	_, err = h.role.RoleMenuSave(c.Context(), req)
	return err
}

func (h *Handle) RoleUserList(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.RoleUserListReq](c)
	if err != nil {
		return nil, err
	}

	return h.role.RoleUserList(c.Context(), req)
}

func (h *Handle) RoleUserSave(c *web.Ctx) (any, error) {
	req, err := binding.JSON[admindto.RoleUserSaveReq](c)
	if err != nil {
		return nil, err
	}

	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return nil, adminenums.Err(adminenums.MsgUnauthorized)
	}
	req.OperatorID = uid
	return h.role.RoleUserSave(c.Context(), req)
}

func (h *Handle) RolesPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.RoleListReq](c)
	if err != nil {
		return nil, err
	}
	return h.role.RoleList(c.Context(), req)
}

// RolesNewDrawer 渲染角色新建页：单实体表单，不读列表。
func (h *Handle) RolesNewDrawer(c *web.Ctx) (any, error) {
	return &admindto.RoleFormPageResp{}, nil
}

// RolesEditDrawer 渲染角色编辑页：角色事实由 service 读取。
func (h *Handle) RolesEditDrawer(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.RoleDetailReq](c)
	if err != nil {
		return nil, err
	}

	role, err := h.role.RoleDetail(c.Context(), req)
	if err != nil {
		return nil, err
	}

	if role == nil || role.ID != req.ID {
		return nil, adminenums.Err(adminenums.ErrRoleNotFound)
	}

	return &admindto.RoleFormPageResp{
		Role: role,
	}, nil
}

func (h *Handle) RolesCreate(c *web.Ctx) error {
	req, err := binding.Form[admindto.RoleFormReq](c)
	if err != nil {
		return err
	}

	if strings.TrimSpace(req.RoleCode) == "" {
		return adminenums.BadRequest()
	}

	status := req.Status
	return h.role.RoleCreate(c.Context(), &admindto.RoleCreateReq{
		RoleCode: req.RoleCode, RoleName: req.RoleName, Status: &status,
		SortOrder: req.SortOrder, Remark: req.Remark,
	})
}

func (h *Handle) RolesUpdate(c *web.Ctx) error {
	req, err := binding.Form[admindto.RoleFormReq](c)
	if err != nil {
		return err
	}

	if req.ID == 0 {
		return adminenums.BadRequest()
	}

	return h.role.RoleUpdate(c.Context(), &admindto.RoleUpdateReq{
		ID: req.ID, RoleName: req.RoleName, Status: req.Status,
		SortOrder: req.SortOrder, Remark: req.Remark,
	})
}

func (h *Handle) RolesDelete(c *web.Ctx) error {
	req, err := binding.Form[admindto.RoleDeleteReq](c)
	if err != nil {
		return err
	}

	return h.role.RoleDelete(c.Context(), req)
}

// RolePermissionsDrawer 返回角色权限树的 Jet 表单。
func (h *Handle) RolePermissionsDrawer(c *web.Ctx) (any, error) {
	req, err := binding.Query[admindto.RoleMenuListReq](c)
	if err != nil {
		return nil, err
	}
	tree, err := h.role.RolePermissionTree(c.Context(), req.RoleID)
	if err != nil {
		return nil, err
	}
	return &admindto.RolePermissionsDrawerView{Role: tree, Groups: adminservice.MenuGrantGroups(tree.Tree, tree.MenuIDs, nil)}, nil
}
