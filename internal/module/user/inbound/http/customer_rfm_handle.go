package userhttp

import (
	"context"
	"strconv"
	"time"

	membershipdto "go_wp/internal/module/membership/dto"
	orderdto "go_wp/internal/module/order/dto"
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
	res, err := h.rfm.CustomerRfmByRange(ctx, &orderdto.CustomerRfmReq{
		ProjectID: id, From: rng.From, To: rng.To, Segment: out.Segment, Page: query.Page, Limit: query.Limit,
	})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, userenums.Err(userenums.KeyCustomerRfmUnavailable)
	}
	out.Pagination = res.Pagination
	out.Customers = res.Customers
	out.RfmReady = true
	out.ScoreRows = toUserRfmScoreRows(res.ScoreRows)
	out.RfmRows = []userdto.CustomerRfmSegRow{
		{Key: "vip", Count: res.Vip, SharePct: res.VipSharePct},
		{Key: "potential", Count: res.Potential, SharePct: res.PotentialSharePct},
		{Key: "low_value", Count: res.LowValue, SharePct: res.LowValueSharePct},
	}
	if len(res.Items) == 0 {
		return out, nil
	}
	out.Rows = make([]userdto.CustomerRfmRowResp, 0, len(res.Items))
	for _, it := range res.Items {
		out.Rows = append(out.Rows, userdto.CustomerRfmRowResp{
			UserID:        it.UserID,
			Name:          it.Name,
			Email:         it.Email,
			LastOrderAt:   it.LastOrderAt,
			RecencyDays:   it.RecencyDays,
			Frequency:     it.Frequency,
			MonetaryCents: it.MonetaryCents,
			RScore:        it.RScore,
			FScore:        it.FScore,
			MScore:        it.MScore,
			TotalScore:    it.TotalScore,
			ScorePct:      it.ScorePct,
			Segment:       it.Segment,
		})
	}
	return out, nil
}

func toUserRfmScoreRows(in []*orderdto.CustomerRfmScoreRow) []*userdto.RfmScoreRowResp {
	if len(in) == 0 {
		return nil
	}
	out := make([]*userdto.RfmScoreRowResp, 0, len(in))
	for _, r := range in {
		if r == nil {
			continue
		}
		out = append(out, &userdto.RfmScoreRowResp{
			Score:       r.Score,
			Recency:     r.Recency,
			Frequency:   r.Frequency,
			Monetary:    r.Monetary,
			MonetaryMin: r.MonetaryMin,
		})
	}
	return out
}
