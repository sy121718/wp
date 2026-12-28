package customerhttp

import (
	"context"
	"strconv"
	"time"

	customerdto "go_wp/internal/module/customer/dto"
	customerenums "go_wp/internal/module/customer/enums"
	customerservice "go_wp/internal/module/customer/service"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *CustomerHandle) membershipTierOptions(ctx context.Context, projectID string) ([]customerdto.MembershipTierOptionResp, error) {
	out := []customerdto.MembershipTierOptionResp{}
	if h.membershipTiers == nil || projectID == "" {
		return out, nil
	}
	tiers, err := h.membershipTiers.ListTiers(ctx, &membershipcontract.ListTiersReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	for _, t := range tiers {

		out = append(out, customerdto.MembershipTierOptionResp{ID: strconv.FormatInt(t.ID, 10), Name: t.Name})
	}
	return out, nil
}

func (h *CustomerHandle) CustomerRfmPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerRfmPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	rng := customerservice.CustomerOverviewRange(query.Range, query.From, query.To, time.Now())
	out := &customerdto.CustomerRfmAnalysis{Range: rng, Segment: customerservice.CustomerPageRfmSegment(query.Segment)}
	if h.orders == nil || h.projects == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerRfmUnavailable)
	}
	id, err := h.search.AuthorizedProject(ctx, query.Project)
	if err != nil {
		return nil, err
	}
	out.SelectedProject = id
	if id == "" {
		return out, nil
	}
	res, err := h.orders.CustomerRfmByRange(ctx, &ordercontract.CustomerRfmReq{
		ProjectID: id, From: rng.From, To: rng.To, Segment: out.Segment, Page: query.Page, Limit: query.Limit,
	})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerRfmUnavailable)
	}
	out.Pagination = res.Pagination
	out.Report = res
	return out, nil
}
