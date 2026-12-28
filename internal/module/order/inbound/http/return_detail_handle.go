package orderhttp

import (
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/web"
)

var returnActionTitles = map[string]string{
	"approve":      orderenums.ReturnActionApproveTitle,
	"reject":       orderenums.ReturnActionRejectTitle,
	"receive":      orderenums.ReturnActionReceiveTitle,
	"retry-refund": orderenums.ReturnActionRetryRefundTitle,
}

// ReturnDetailPage 渲染退货详情页。
func (h *Handle) ReturnDetailPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.ReturnDetailPageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.returnDetailData(c, query)
}

func (h *Handle) returnDetailData(c *web.Ctx, query *orderdto.ReturnDetailPageQuery) (*orderdto.ReturnDetailPageResp, error) {
	projectID := strings.TrimSpace(query.Project)
	returnID := orderQueryID(query.ReturnID)
	if projectID == "" || returnID == 0 {
		return nil, enums.Err(enums.ErrInvalidParams)
	}

	det, loadErr := h.svc.GetReturn(c.Context(), returnID)
	if loadErr != nil {
		return nil, loadErr
	}
	if det == nil || det.Return == nil || det.Return.ProjectID != projectID {
		return nil, orderenums.Err(orderenums.ErrReturnNotFound)
	}

	view := &orderdto.ReturnDetailPageResp{
		Title:              orderenums.ReturnsHeading,
		SelectedProject:    projectID,
		Detail:             det,
		ReturnStatusLabels: returnStatusPageFacts(returnStatusValues, query.Status, nil, det),
		OrderStatusLabels:  orderStatusPageFacts(orderStatusValues, det),
		CountryLabel:       countryLabelFunc(c, h.dict),
		ListQuery:          query.ListQuery,
		OrderAllowed:       orderDetailAccess(c).Allows(det.Order),
	}
	return view, nil
}

// ReturnActionPage 渲染退货动作表单页：一个页面只承载一个处置动作。
func (h *Handle) ReturnActionPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.ReturnActionPageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.returnActionData(c, query)
}

func (h *Handle) returnActionData(c *web.Ctx, query *orderdto.ReturnActionPageQuery) (*orderdto.ReturnActionPageResp, error) {
	action := strings.TrimSpace(query.Action)
	titleKey, ok := returnActionTitles[action]
	if !ok {
		return nil, enums.Err(enums.ErrInvalidParams)
	}
	projectID := strings.TrimSpace(query.Project)
	returnID := orderQueryID(query.ReturnID)
	if projectID == "" || returnID == 0 {
		return nil, enums.Err(enums.ErrInvalidParams)
	}

	det, loadErr := h.svc.GetReturn(c.Context(), returnID)
	if loadErr != nil {
		return nil, loadErr
	}
	if det == nil || det.Return == nil || det.Return.ProjectID != projectID {
		return nil, orderenums.Err(orderenums.ErrReturnNotFound)
	}

	if det.Return.Unified {
		return nil, enums.Err(enums.ErrInvalidParams)
	}

	view := &orderdto.ReturnActionPageResp{
		Title:              titleKey,
		Action:             action,
		SelectedProject:    projectID,
		Detail:             det,
		ReturnStatusLabels: returnStatusPageFacts(returnStatusValues, query.Status, nil, det),
		Warehouses:         toReturnWarehouses(h.enabledWarehouses(c.Context(), projectID)),
		ListQuery:          query.ListQuery,
	}

	return view, nil
}
