package userhttp

import (
	ordercontract "go_wp/internal/module/order/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// CustomerActivityPage 渲染客户活跃流失分析页：活跃 / 非活跃 + 生命周期 + 流失分层。
func (h *CustomerHandle) CustomerActivityPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[userdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	c.Assign("Range", rng)
	if h.activity == nil {
		return nil, userenums.Err(userenums.KeyCustomerCapabilityMissing)
	}
	if selected == "" {
		c.Assign("Ready", false)
		return nil, nil
	}
	res, err := h.activity.CustomerActivityByRange(ctx, &ordercontract.CustomerActivityReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	})
	if err != nil {
		return nil, err
	}
	c.Assign("Ready", res != nil)
	return res, nil
}
