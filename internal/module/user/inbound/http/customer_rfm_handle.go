package userhttp

import (
	"context"
	"strconv"
	"time"

	membershipdto "go_wp/internal/module/membership/dto"
	ordercontract "go_wp/internal/module/order/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *CustomerHandle) membershipTierOptions(ctx context.Context, projectID string) []userdto.MembershipTierOptionResp {
	out := []userdto.MembershipTierOptionResp{}
	if h.membershipTiers == nil || projectID == "" {
		return out
	}
	tiers, err := h.membershipTiers.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: projectID})
	if err != nil {
		return out
	}
	for _, t := range tiers {

		out = append(out, userdto.MembershipTierOptionResp{ID: strconv.FormatInt(t.ID, 10), Name: t.Name})
	}
	return out
}

func (h *CustomerHandle) CustomerRfmPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[userdto.CustomerRfmPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	rng := userservice.CustomerOverviewRange(query.Range, query.From, query.To, time.Now())
	out := &userdto.CustomerRfmAnalysis{Range: rng, Segment: userservice.CustomerPageRfmSegment(query.Segment)}
	if h.rfm == nil || h.projects == nil {
		return nil, userenums.Err(userenums.KeyCustomerRfmUnavailable)
	}
	id, err := h.search.AuthorizedProject(ctx, query.Project)
	if err != nil {
		return nil, err
	}
	out.SelectedProject = id
	if id == "" {
		return out, nil
	}
	res, err := h.rfm.CustomerRfmByRange(ctx, &ordercontract.CustomerRfmReq{
		ProjectID: id, From: rng.From, To: rng.To, Segment: out.Segment, Page: query.Page, Limit: query.Limit,
	})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, userenums.Err(userenums.KeyCustomerRfmUnavailable)
	}
	out.Pagination = res.Pagination
	out.Report = res
	return out, nil
}
