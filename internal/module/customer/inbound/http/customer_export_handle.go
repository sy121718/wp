package customerhttp

import (
	customerdto "go_wp/internal/module/customer/dto"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/web"
)

func customerExportColumns() []export.Column[*usercontract.CustomerResp] {
	return []export.Column[*usercontract.CustomerResp]{
		{Key: "id", Label: "ID", Extract: func(u *usercontract.CustomerResp) any { return u.ID }},
		{Key: "username", Label: "用户名", Extract: func(u *usercontract.CustomerResp) any { return u.Username }},
		{Key: "displayName", Label: "昵称 / 姓名", Extract: func(u *usercontract.CustomerResp) any { return u.DisplayName }},
		{Key: "email", Label: "邮箱", Extract: func(u *usercontract.CustomerResp) any { return u.Email }},
		{Key: "emailVerified", Label: "邮箱已验证", Extract: func(u *usercontract.CustomerResp) any { return u.EmailVerified }},
		{Key: "status", Label: "状态", Extract: func(u *usercontract.CustomerResp) any { return u.Status }},
		{Key: "locked", Label: "已锁定", Extract: func(u *usercontract.CustomerResp) any { return u.Locked }},
		{Key: "registeredAt", Label: "注册时间", Extract: func(u *usercontract.CustomerResp) any { return u.RegisteredAtText }},
		{Key: "registerLocation", Label: "注册地区", Extract: func(u *usercontract.CustomerResp) any { return u.RegisterLocation }},
		{Key: "lastLoginTime", Label: "最后登录", Extract: func(u *usercontract.CustomerResp) any { return u.LastLoginTimeText }},
		{Key: "avatar", Label: "头像链接", Extract: func(u *usercontract.CustomerResp) any { return u.Avatar }},
	}
}

// CustomersExport 按当前筛选条件或勾选 ID 下载客户数据。
func (h *CustomerHandle) CustomersExport(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[customerdto.CustomerExportQuery](c)
	if err != nil {
		return nil, err
	}
	format, err := export.ParseFormat(query.Format)
	if err != nil {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	cols, err := export.ResolveColumns(customerExportColumns(), query.Fields)
	if err != nil {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	rows, err := h.search.Export(c.Context(), query)
	if err != nil {
		return nil, err
	}
	return export.Serve(c, "customer", "customers", "客户", format, cols, rows)
}
