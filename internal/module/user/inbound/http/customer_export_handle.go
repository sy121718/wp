package userhttp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils/export"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const customerExportPageSize = 200

func customerExportColumns() []export.Column[*userdto.CustomerResp] {
	return []export.Column[*userdto.CustomerResp]{
		{Key: "id", Label: "ID", Extract: func(u *userdto.CustomerResp) any { return u.ID }},
		{Key: "username", Label: "用户名", Extract: func(u *userdto.CustomerResp) any { return u.Username }},
		{Key: "displayName", Label: "昵称 / 姓名", Extract: func(u *userdto.CustomerResp) any { return u.DisplayName }},
		{Key: "email", Label: "邮箱", Extract: func(u *userdto.CustomerResp) any { return u.Email }},
		{Key: "emailVerified", Label: "邮箱已验证", Extract: func(u *userdto.CustomerResp) any { return u.EmailVerified }},
		{Key: "status", Label: "状态", Extract: func(u *userdto.CustomerResp) any { return u.Status }},
		{Key: "locked", Label: "已锁定", Extract: func(u *userdto.CustomerResp) any { return u.Locked }},
		{Key: "registeredAt", Label: "注册时间", Extract: func(u *userdto.CustomerResp) any { return u.RegisteredAtText }},
		{Key: "registerLocation", Label: "注册地区", Extract: func(u *userdto.CustomerResp) any { return u.RegisterLocation }},
		{Key: "lastLoginTime", Label: "最后登录", Extract: func(u *userdto.CustomerResp) any { return u.LastLoginTimeText }},
		{Key: "avatar", Label: "头像链接", Extract: func(u *userdto.CustomerResp) any { return u.Avatar }},
	}
}

// CustomersExport 按当前筛选条件或勾选 ID 导出客户列表（xlsx / json）。
func (h *CustomerHandle) CustomersExport(c *web.Ctx) {
	query, err := binding.ParseQuery[userdto.CustomersPageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	format, cols, rows, err := h.prepareCustomersExport(c.Request().Context(), c.Request().URL.Query(), query, func(filter userdto.CustomerFilter, projectID string, page int) (*userdto.CustomerListResp, facing.Msg) {
		return h.loadCustomerList(c, filter, projectID, page, customerExportPageSize)
	})
	if err != nil {
		pageview.FailScene(c, userErrScene, err)
		return
	}
	writeCustomersExport(c.Writer(), format, cols, rows)
}

func (h *CustomerHandle) prepareCustomersExport(
	ctx context.Context, qs url.Values, query *userdto.CustomersPageQuery,
	loadPage func(filter userdto.CustomerFilter, projectID string, page int) (*userdto.CustomerListResp, facing.Msg),
) (string, []export.Column[*userdto.CustomerResp], []*userdto.CustomerResp, error) {
	format, err := export.ParseFormat(qs.Get("format"))
	if err != nil {
		return "", nil, nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(customerExportColumns(), qs["fields"])
	if err != nil {
		return "", nil, nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	filter := customerPageFilterOf(query)
	projectScoped := filter.Project != "" || filter.Segment != "" || filter.MinOrders != 0 ||
		filter.RfmSegment != "" || filter.TierID != 0 || len(filter.TierIDs) != 0 || filter.Activity != "" || filter.Churn != ""
	var projectID string
	var scopeErr facing.Msg
	if projectScoped || h.membershipTiers != nil {
		projectID, scopeErr = h.resolveAuthorizedProject(ctx, filter.Project)
	}
	if scopeErr.Key == userenums.KeyCustomerProjectInvalid {
		return "", nil, nil, facing.WithStatus(facing.NewMessage(scopeErr.Key, scopeErr.Fallback), http.StatusForbidden)
	}
	if projectScoped && scopeErr.Empty() {
		filter.Project = projectID
	}
	rows, err := collectCustomerExportRows(parseCustomerIDSet(qs["ids"]), filter, projectID, loadPage)
	return format, cols, rows, err
}

func collectCustomerExportRows(
	idFilter map[uint64]bool, filter userdto.CustomerFilter, projectID string,
	loadPage func(filter userdto.CustomerFilter, projectID string, page int) (*userdto.CustomerListResp, facing.Msg),
) ([]*userdto.CustomerResp, error) {
	rows := make([]*userdto.CustomerResp, 0)
	for page := 1; ; page++ {
		list, msg := loadPage(filter, projectID, page)
		if !msg.Empty() {
			return nil, facing.NewMessage(msg.Key, msg.Fallback)
		}
		if list == nil || len(list.List) == 0 {
			break
		}
		for _, item := range list.List {
			if item == nil || (len(idFilter) > 0 && !idFilter[item.ID]) {
				continue
			}
			rows = append(rows, item)
			if len(rows) > export.MaxRows {
				return nil, facing.WithStatus(export.ErrTooManyRows, http.StatusBadRequest)
			}
		}
		if int64(page*customerExportPageSize) >= list.Total || len(list.List) < customerExportPageSize {
			break
		}
	}
	return rows, nil
}

func parseCustomerIDSet(rawIDs []string) map[uint64]bool {
	out := map[uint64]bool{}
	for _, raw := range rawIDs {
		for _, part := range strings.Split(raw, ",") {
			if n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64); err == nil && n > 0 {
				out[n] = true
			}
		}
	}
	return out
}

func writeCustomersExport(w http.ResponseWriter, format string, cols []export.Column[*userdto.CustomerResp], rows []*userdto.CustomerResp) {
	export.SetDownloadHeaders(w, "customers", format)
	if format == export.FormatJSON {
		_ = export.WriteJSON(w, cols, rows)
		return
	}
	_ = export.WriteXLSX(w, "客户", cols, rows)
}
