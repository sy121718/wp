package adminhttp

import (
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"

	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	AdministratorsPageTemplate       = "admin/system/administrators"
	AdministratorNewDrawerTemplate   = "admin/system/drawers/administrator_new.html"
	AdministratorEditDrawerTemplate  = "admin/system/drawers/administrator_edit.html"
	AdministratorRolesDrawerTemplate = "admin/system/drawers/administrator_roles_drawer.html"
	AdministratorMenusDrawerTemplate = "admin/system/drawers/administrator_menus_drawer.html"
)

func (h *Handle) AdminList(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.AdminListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.admin.AdminList(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

func (h *Handle) AdminDetail(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.AdminDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.admin.AdminDetail(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

func (h *Handle) AdminCreate(c *web.Ctx) {
	req, err := binding.ParseJSON[admindto.AdminCreateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	res, err := h.admin.AdminCreate(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) AdminEdit(c *web.Ctx) {
	req, err := binding.ParseJSON[admindto.AdminEditReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	res, err := h.admin.AdminEdit(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) AdminDelete(c *web.Ctx) {
	req, err := binding.ParseJSON[admindto.AdminDeleteReq](c)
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

	res, err := h.admin.AdminDelete(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

func (h *Handle) AdminRoleList(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.AdminRoleListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminRoleList(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

// AdminRoleSave 保存管理员角色，返回 Jet 成功或错误片段。
func (h *Handle) AdminRoleSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[admindto.AdminRoleSaveReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if req.OperatorID == 0 {
		view.FailStatus(c, http.StatusUnauthorized, adminErrScene, adminenums.Err(adminenums.MsgUnauthorized))
		return
	}
	if _, err := h.admin.AdminRoleSave(c.Request().Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.Success(c)
}

func (h *Handle) AdminMenuList(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.AdminMenuListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminMenuList(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

// AdminMenuSave 保存管理员直接菜单授权，返回 Jet 片段。
func (h *Handle) AdminMenuSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[admindto.AdminMenuSaveReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if req.OperatorID == 0 {
		view.FailStatus(c, http.StatusUnauthorized, adminErrScene, adminenums.Err(adminenums.MsgUnauthorized))
		return
	}
	if _, err := h.admin.AdminMenuSave(c.Request().Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.Success(c)
}

// AdministratorsPage 渲染管理员列表页；查询串由 DTO 绑定。
func (h *Handle) AdministratorsPage(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.AdminListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminList(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(req.Email)

	data := &admindto.AdminListPageResp{
		Rows:        res.List,
		Total:       res.Total,
		FilterName:  name,
		FilterEmail: email,
	}

	data.Pagination = res.Pagination
	view.RenderPage(c, AdministratorsPageTemplate, data)
}

// AdministratorsNewPage 渲染管理员新建页：单实体表单，不读列表。
func (h *Handle) AdministratorsNewDrawer(c *web.Ctx) {
	roles, err := h.role.RoleChoices(c.Request().Context(), nil)
	if err != nil {
		view.FailScene(c, "admin", err)
		return
	}
	view.RenderFragment(c, AdministratorNewDrawerTemplate, &admindto.AdministratorFormPageResp{
		Roles: roles,
	})
}

// AdministratorsEditPage 渲染管理员编辑页：账号事实由 service 读取。
func (h *Handle) AdministratorsEditDrawer(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.AdminDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	account, err := h.admin.AdminDetail(c.Request().Context(), req)
	if err != nil {
		view.FailScene(c, "admin", err)
		return
	}
	view.RenderFragment(c, AdministratorEditDrawerTemplate, &admindto.AdministratorFormPageResp{
		Account: account,
	})
}

func (h *Handle) AdministratorsCreate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.AdminCreateReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if _, err := h.admin.AdminCreate(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) AdministratorsUpdate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.AdminEditReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if _, err := h.admin.AdminEdit(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) AdministratorsDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.AdminDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return nil, nil
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if _, err := h.admin.AdminDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) AdministratorsBulkDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[admindto.AdminDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return nil, nil
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if _, err := h.admin.AdminDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// AdministratorRolesDrawer 返回管理员角色分配的 Jet 表单。
func (h *Handle) AdministratorRolesDrawer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseQuery[admindto.AdminRoleListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
		return
	}
	data, err := h.administratorRolesDrawerData(c, req.UserID)
	if err != nil {
		view.FailScene(c, "admin.drawer", err)
		return
	}
	view.RenderFragment(c, AdministratorRolesDrawerTemplate, data)
}

func (h *Handle) administratorRolesDrawerData(c *web.Ctx, userID uint64) (*admindto.AdministratorRolesDrawerView, error) {
	ctx := c.Request().Context()
	account, err := h.admin.AdminDetail(ctx, &admindto.AdminDetailReq{Id: userID})
	if err != nil {
		return nil, err
	}
	if account == nil || account.ID != userID {
		return nil, adminenums.Err(adminenums.ErrAdminNotFound)
	}

	bound, err := h.admin.AdminRoleList(ctx, &admindto.AdminRoleListReq{UserID: userID})
	if err != nil {
		return nil, err
	}

	rows, err := h.role.RoleChoices(ctx, bound.List)
	if err != nil {
		return nil, err
	}
	return &admindto.AdministratorRolesDrawerView{Account: account, Rows: rows}, nil
}

// AdministratorMenusDrawer 返回管理员直接授权与角色继承事实的 Jet 表单。
func (h *Handle) AdministratorMenusDrawer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseQuery[admindto.AdminMenuListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
		return
	}
	data, err := h.administratorMenusDrawerData(c, req.UserID, nil)
	if err != nil {
		view.FailScene(c, "admin.drawer", err)
		return
	}
	view.RenderFragment(c, AdministratorMenusDrawerTemplate, data)
}

func (h *Handle) administratorMenusDrawerData(c *web.Ctx, userID uint64, directOverride []uint64) (*admindto.AdministratorMenusDrawerView, error) {
	ctx := c.Request().Context()
	account, err := h.admin.AdminDetail(ctx, &admindto.AdminDetailReq{Id: userID})
	if err != nil {
		return nil, err
	}
	if account == nil || account.ID != userID {
		return nil, adminenums.Err(adminenums.ErrAdminNotFound)
	}

	trees, err := h.menu.MenuTree(ctx, &admindto.MenuTreeReq{})
	if err != nil {
		return nil, err
	}
	granted, err := h.admin.AdminMenuList(ctx, &admindto.AdminMenuListReq{UserID: userID})
	if err != nil {
		return nil, err
	}

	direct := idSet(granted.DirectMenuIDs)
	effective := idSet(granted.EffectiveMenuIDs)
	roleOnly := make(map[uint64]struct{}, len(effective))
	for id := range effective {
		if _, ok := direct[id]; !ok {
			roleOnly[id] = struct{}{}
		}
	}
	if directOverride != nil {
		direct = idSet(directOverride)
	}
	for id := range direct {
		effective[id] = struct{}{}
	}
	for id := range roleOnly {
		effective[id] = struct{}{}
	}

	rows := make([]admindto.AdminMenuTreeRow, 0, 128)
	flattenGrantMenuTree(trees, 1, direct, effective, &rows)
	return &admindto.AdministratorMenusDrawerView{Account: account, Rows: rows}, nil
}

func idSet(ids []uint64) map[uint64]struct{} {
	out := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out
}

func flattenGrantMenuTree(nodes []admindto.MenuTreeNode, depth int, direct, effective map[uint64]struct{}, out *[]admindto.AdminMenuTreeRow) {
	for _, n := range nodes {
		_, isDirect := direct[n.ID]
		_, isEffective := effective[n.ID]
		*out = append(*out, admindto.AdminMenuTreeRow{
			ID: n.ID, Title: n.Title, Type: n.Type,
			Depth: depth, ParentID: n.ParentID,
			Checked: isDirect || isEffective, Inherited: !isDirect && isEffective,
			HasChildren: len(n.Children) > 0, Method: n.Method, Path: n.Path, Grantable: n.Grantable,
		})
		if len(n.Children) > 0 {
			flattenGrantMenuTree(n.Children, depth+1, direct, effective, out)
		}
	}
}
