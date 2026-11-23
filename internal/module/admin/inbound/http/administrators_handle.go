package adminhttp

import (
	"context"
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
	AdministratorsPageTemplate       = "admin/system/administrators"
	AdministratorNewPageTemplate     = "admin/system/administrator_new.html"
	AdministratorEditPageTemplate    = "admin/system/administrator_edit.html"
	AdministratorWriteResultTemplate = "admin/system/administrator_write_result.html"
	AdministratorRolesDrawerTemplate = "admin/system/administrator_roles_drawer.html"
	AdministratorMenusDrawerTemplate = "admin/system/administrator_menus_drawer.html"
)

func (h *Handle) AdminList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.AdminListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.admin.AdminList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

func (h *Handle) AdminDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.AdminDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.admin.AdminDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

func (h *Handle) AdminCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.AdminCreateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminCreate(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) AdminEdit(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.AdminEditReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminEdit(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) AdminDelete(c *gin.Context) {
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

	res, err := h.admin.AdminDelete(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

func (h *Handle) AdminRoleList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.AdminRoleListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminRoleList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

// AdminRoleSave 保存管理员角色，返回 Jet 成功或错误片段。
func (h *Handle) AdminRoleSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if _, err := h.admin.AdminRoleSave(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.Success(c)
}

func (h *Handle) AdminMenuList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.AdminMenuListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminMenuList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

// AdminMenuSave 保存管理员直接菜单授权，返回 Jet 片段。
func (h *Handle) AdminMenuSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if _, err := h.admin.AdminMenuSave(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.Success(c)
}

// AdministratorsPage 渲染管理员列表页；查询串由 DTO 绑定。
func (h *Handle) AdministratorsPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.AdminListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.admin.AdminList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(req.Email)
	page, limit := req.GetPage(), req.GetLimit()
	data := &admindto.AdminListPageResp{
		Rows:        res.List,
		Total:       res.Total,
		FilterName:  name,
		FilterEmail: email,
	}

	if !view.AttachPaginationView(data, "/admin/administrators",
		map[string]string{"name": name, "email": email},
		pagination.Page{Total: res.Total, Page: page, Limit: limit}) {
		logger.Scene("admin").Error(errors.New("管理员列表视图缺少 Pagination 字段"), "分页事实挂载失败")
	}
	view.RenderPage(c, AdministratorsPageTemplate, data)
}

// AdministratorsNewPage 渲染管理员新建页：单实体表单，不读列表。
func (h *Handle) AdministratorsNewPage(c *gin.Context) {
	view.RenderPage(c, AdministratorNewPageTemplate, &admindto.AdministratorFormPageResp{
		CancelHref: "/admin/administrators",
	})
}

// AdministratorsEditPage 渲染管理员编辑页：账号事实由 service 读取。
func (h *Handle) AdministratorsEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.AdminDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	account, err := h.admin.AdminDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, "admin", err)
		return
	}
	view.RenderPage(c, AdministratorEditPageTemplate, &admindto.AdministratorFormPageResp{
		Account:    account,
		CancelHref: "/admin/administrators",
	})
}

// administratorWriteOK 渲染新建 / 编辑的成功结论片段；回列表的链接由发起表单的
// data-write-nav 在选择器 [data-admin-next] 上认领（标记必须直接落在 a[href] 上）。
func administratorWriteOK(c *gin.Context) {
	view.RenderFragment(c, AdministratorWriteResultTemplate, nil)
}

func (h *Handle) AdministratorsCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.AdminCreateReq](c)
	if !ok {
		return
	}
	if _, err := h.admin.AdminCreate(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	administratorWriteOK(c)
}

func (h *Handle) AdministratorsUpdate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.AdminEditReq](c)
	if !ok {
		return
	}
	if _, err := h.admin.AdminEdit(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	administratorWriteOK(c)
}

func (h *Handle) AdministratorsDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.AdminDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if _, err := h.admin.AdminDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) AdministratorsBulkDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.AdminDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	res, err := h.admin.AdminDelete(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

// AdministratorRolesDrawer 返回管理员角色分配的 Jet 表单。
func (h *Handle) AdministratorRolesDrawer(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseQuery[admindto.AdminRoleListReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, adminErrScene, err)
		return
	}
	data, err := h.administratorRolesDrawerData(c, req.UserID, nil)
	if err != nil {
		view.FailScene(c, "admin.drawer", err)
		return
	}
	view.RenderFragment(c, AdministratorRolesDrawerTemplate, data)
}

func (h *Handle) administratorRolesDrawerData(c *gin.Context, userID uint64, checkedOverride []string) (*admindto.AdministratorRolesDrawerView, error) {
	ctx := c.Request.Context()
	account, err := h.admin.AdminDetail(ctx, &admindto.AdminDetailReq{Id: userID})
	if err != nil {
		return nil, err
	}
	if account == nil || account.ID != userID {
		return nil, adminenums.Err(adminenums.ErrAdminNotFound)
	}

	all, err := h.listAllRoles(ctx)
	if err != nil {
		return nil, err
	}
	bound, err := h.admin.AdminRoleList(ctx, &admindto.AdminRoleListReq{UserID: userID})
	if err != nil {
		return nil, err
	}

	checked := make(map[string]struct{}, len(bound.List))
	for _, item := range bound.List {
		checked[item.RoleCode] = struct{}{}
	}
	if checkedOverride != nil {
		checked = make(map[string]struct{}, len(checkedOverride))
		for _, code := range checkedOverride {
			if code != "" {
				checked[code] = struct{}{}
			}
		}
	}

	rows := make([]admindto.AdminRoleChoice, 0, len(all)+len(checked))
	seen := make(map[string]struct{}, len(all))
	for _, role := range all {
		_, on := checked[role.RoleCode]
		seen[role.RoleCode] = struct{}{}
		rows = append(rows, admindto.AdminRoleChoice{Code: role.RoleCode, Name: role.RoleName, Status: role.Status, Checked: on})
	}

	for code := range checked {
		if _, ok := seen[code]; ok {
			continue
		}
		rows = append(rows, admindto.AdminRoleChoice{Code: code, Checked: true, Missing: true})
	}

	sortRoleChoices(rows)

	return &admindto.AdministratorRolesDrawerView{Account: account, Rows: rows}, nil
}

// AdministratorMenusDrawer 返回管理员直接授权与角色继承事实的 Jet 表单。
func (h *Handle) AdministratorMenusDrawer(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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

func (h *Handle) administratorMenusDrawerData(c *gin.Context, userID uint64, directOverride []uint64) (*admindto.AdministratorMenusDrawerView, error) {
	ctx := c.Request.Context()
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
			HasChildren: len(n.Children) > 0, PermissionCodes: n.PermissionCodes,
		})
		if len(n.Children) > 0 {
			flattenGrantMenuTree(n.Children, depth+1, direct, effective, out)
		}
	}
}

func sortRoleChoices(rows []admindto.AdminRoleChoice) {
	known := make([]admindto.AdminRoleChoice, 0, len(rows))
	missing := make([]admindto.AdminRoleChoice, 0, 2)
	for _, r := range rows {
		if r.Missing {
			missing = append(missing, r)
			continue
		}
		known = append(known, r)
	}
	copy(rows, known)
	copy(rows[len(known):], missing)
}

// listAllRoles 读取角色全量候选；页面下拉是完整事实，分页读取直到总数收敛。
func (h *Handle) listAllRoles(ctx context.Context) ([]admindto.RoleItem, error) {
	const pageSize = 100
	out := make([]admindto.RoleItem, 0, pageSize)
	for page := 1; page <= 50; page++ {
		res, err := h.role.RoleList(ctx, &admindto.RoleListReq{
			RolePageReq: admindto.RolePageReq{Page: page, Limit: pageSize},
		})
		if err != nil {
			return nil, err
		}
		if res == nil || len(res.List) == 0 {
			break
		}
		out = append(out, res.List...)
		if int64(len(out)) >= res.Total {
			break
		}
	}
	return out, nil
}
