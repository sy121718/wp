package customerhttp

import (
	customerdto "go_wp/internal/module/customer/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// CustomerChurnPage 渲染「流失与弃购监控」工作台（流失客户明细 / 下单失败取消 / 弃购与挽回追踪）。
func (h *CustomerHandle) CustomerChurnPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerChurnPageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.churn.BuildMonitor(c.Context(), query)
}
