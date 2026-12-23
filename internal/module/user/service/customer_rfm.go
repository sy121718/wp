package userservice

import (
	"context"
	orderdto "go_wp/internal/module/order/dto"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/utils"
	"time"
)

// CustomerRFM 在订单统计完成后批量读取本页客户，保留原始排序和缺失资料的订单行。
func (s *CustomerSearch) CustomerRFM(ctx context.Context, query *userdto.CustomerRfmPageQuery) (*userdto.CustomerRfmAnalysis, error) {
	rng := CustomerOverviewRange(query.Range, query.From, query.To, time.Now())
	out := &userdto.CustomerRfmAnalysis{Range: rng, Segment: customerPageRfmSegment(query.Segment)}
	if s.Orders.CustomerRfmReader == nil || s.Projects == nil || s.Customers == nil {
		out.ErrKey = userenums.KeyCustomerRfmUnavailable
		return out, nil
	}
	id, msg := s.AuthorizedProject(ctx, query.Project)
	out.SelectedProject = id
	if id == "" {
		out.ErrKey = msg.Key
		return out, nil
	}
	res, err := s.Orders.CustomerRfmByRange(ctx, &orderdto.CustomerRfmReq{
		ProjectID: id, From: rng.From, To: rng.To, Segment: out.Segment, Page: query.Page, Limit: query.Limit,
	})
	if err != nil || res == nil {
		out.ErrKey = userenums.KeyCustomerRfmUnavailable
		return out, nil
	}
	out.Pagination = res.Pagination
	out.Customers = res.Customers
	out.RfmReady = true
	out.ScoreRows = CustomerRfmScoreRows(res)
	for _, seg := range []userdto.CustomerRfmSegRow{{Key: "vip", Count: res.Vip}, {Key: "potential", Count: res.Potential}, {Key: "low_value", Count: res.LowValue}} {
		seg.SharePct = utils.ClampPct(float64(seg.Count), float64(res.Customers))
		out.RfmRows = append(out.RfmRows, seg)
	}
	if len(res.Items) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(res.Items))
	for _, it := range res.Items {
		if it.UserID > 0 {
			ids = append(ids, uint64(it.UserID))
		}
	}
	people, err := s.Customers.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out.Rows = make([]userdto.CustomerRfmRowResp, 0, len(res.Items))
	for _, it := range res.Items {
		row := userdto.CustomerRfmRowResp{
			UserID:        it.UserID,
			LastOrderAt:   it.LastOrderAt,
			RecencyDays:   it.RecencyDays,
			Frequency:     it.Frequency,
			MonetaryCents: it.MonetaryCents,
			RScore:        it.RScore,
			FScore:        it.FScore,
			MScore:        it.MScore,
			TotalScore:    it.TotalScore,
			ScorePct:      utils.ClampPct(float64(it.TotalScore), 15),
			Segment:       it.Segment,
		}
		if info := people[uint64(it.UserID)]; info != nil && it.UserID > 0 {
			row.Name = info.DisplayName
			row.Email = info.Email
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// CustomerRfmScoreRows 把 R / F / M 三个维度的分值分布并成一行（5 → 1）。
func CustomerRfmScoreRows(res *orderdto.CustomerRfmResp) []*userdto.RfmScoreRowResp {
	if res == nil || len(res.Dimensions) == 0 {
		return nil
	}
	byScore := map[int]*userdto.RfmScoreRowResp{}
	get := func(score int) *userdto.RfmScoreRowResp {
		if row, ok := byScore[score]; ok {
			return row
		}
		row := &userdto.RfmScoreRowResp{Score: score}
		byScore[score] = row
		return row
	}
	for _, dim := range res.Dimensions {
		if dim == nil {
			continue
		}
		for _, b := range dim.Buckets {
			if b == nil || b.Score <= 0 {
				continue
			}
			row := get(b.Score)
			switch dim.Key {
			case "recency":
				row.Recency = b.Customers
			case "frequency":
				row.Frequency = b.Customers
			case "monetary":
				row.Monetary = b.Customers
				row.MonetaryMin = b.MinMonetary
			}
		}
	}
	out := make([]*userdto.RfmScoreRowResp, 0, len(byScore))
	for score := 5; score >= 1; score-- {
		if row, ok := byScore[score]; ok {
			out = append(out, row)
		}
	}
	return out
}
