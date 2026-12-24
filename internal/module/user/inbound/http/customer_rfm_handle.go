package userhttp

import (
	"context"
	membershipdto "go_wp/internal/module/membership/dto"
	userdto "go_wp/internal/module/user/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"strconv"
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

func (h *CustomerHandle) CustomerRfmPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[userdto.CustomerRfmPageQuery](c)
	if err != nil {
		return nil, err
	}
	report, err := h.search.CustomerRFM(c.Request().Context(), query)
	if err != nil {
		return nil, err
	}
	return c.View(CustomerRfmPageTemplate, report), nil
}
