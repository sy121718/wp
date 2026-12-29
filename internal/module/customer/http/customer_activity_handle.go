package customerhttp

import (
	customerdto "go_wp/internal/module/customer/dto"
	customerenums "go_wp/internal/module/customer/enums"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// CustomerActivityPage 渲染客户活跃流失分析页：活跃 / 非活跃 + 生命周期 + 流失分层。
func (h *CustomerHandle) CustomerActivityPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, err
	}
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	page := &customerdto.CustomerActivityPageResp{Range: rng}
	if h.orders == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerCapabilityMissing)
	}
	if selected == "" {
		return page, nil
	}
	res, err := h.orders.CustomerActivityByRange(c.Context(), &ordercontract.CustomerActivityReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	})
	if err != nil {
		return nil, err
	}
	if res != nil {
		page.Ready = true
		page.CustomerActivityResp = *res
	}
	return page, nil
}
