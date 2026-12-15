package orderservice

import (
	"context"
	"sort"
	"strings"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/utils"
)

// 客户活跃度口径（与报表惯例一致：观察点 = 区间末日）。
const (
	customerActiveDays      = 60
	customerChurnYellowDays = 90
	customerChurnOrangeDays = 180
	customerChurnRedDays    = 270
)

var customerLifecycleTiers = []struct{ Key, LabelKey string }{
	{"starter", "custActStarter"},
	{"silver", "custActSilver"},
	{"gold", "custActGold"},
	{"platinum", "custActPlatinum"},
}

var customerChurnTiers = []struct{ Key, LabelKey string }{
	{"yellow", "custChurnYellow"},
	{"orange", "custChurnOrange"},
	{"red", "custChurnRed"},
	{"black", "custChurnBlack"},
}

func newCustomerActivityGroup() orderdto.CustomerActivityGroup {
	return orderdto.CustomerActivityGroup{
		Lifecycle:           newCustomerActivitySlices(customerLifecycleTiers),
		MonthlyLifecycle:    newCustomerActivitySlices(customerLifecycleTiers),
		NonMonthlyLifecycle: newCustomerActivitySlices(customerLifecycleTiers),
	}
}

func newCustomerActivitySlices(tiers []struct{ Key, LabelKey string }) []*orderdto.CustomerActivitySlice {
	out := make([]*orderdto.CustomerActivitySlice, 0, len(tiers))
	for _, t := range tiers {
		out = append(out, &orderdto.CustomerActivitySlice{Key: t.Key, LabelKey: t.LabelKey})
	}
	return out
}

func bumpActivitySlice(list []*orderdto.CustomerActivitySlice, key string) {
	for _, it := range list {
		if it.Key == key {
			it.Customers++
			return
		}
	}
}

// customerLifecycleOf 按首单至观察点的整月数分层：<1 入门 / <6 白银 / <12 黄金 / 更长 铂金。
func customerLifecycleOf(months int) string {
	switch {
	case months < 1:
		return "starter"
	case months < 6:
		return "silver"
	case months < 12:
		return "gold"
	default:
		return "platinum"
	}
}

// customerMonthsSince 首单至观察点的整月数。
func customerMonthsSince(first, observation time.Time) int {
	if first.IsZero() {
		return 0
	}
	months := (observation.Year()-first.Year())*12 + int(observation.Month()) - int(first.Month())
	if observation.Day() < first.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}

// customerActivityFacts 是一个客户的活跃判定结果（活/非活、月度、生命周期、流失档）。
type customerActivityFacts struct {
	Days     int64
	Active   bool
	Monthly  bool
	Tier     string
	ChurnKey string
}

// customerActivityFactsOf 按观察点算活跃事实：距末单 ≤60 天为活跃；月度活跃要求
// 观察当月与上一自然月都下过单；非活跃按距末单天数分四档。
func customerActivityFactsOf(r *ordermodel.OrderCustomerActivityRow, obsDay time.Time) customerActivityFacts {
	last := r.LastAt.UTC()
	lastDay := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.UTC)
	days := int64(obsDay.Sub(lastDay) / (24 * time.Hour))
	if days < 0 {
		days = 0
	}
	f := customerActivityFacts{
		Days:    days,
		Active:  days <= customerActiveDays,
		Monthly: r.OrderedObsMonth && r.OrderedPrevMonth,
		Tier:    customerLifecycleOf(customerMonthsSince(r.FirstAt.UTC(), obsDay)),
	}
	if !f.Active {
		switch {
		case days <= customerChurnYellowDays:
			f.ChurnKey = "yellow"
		case days <= customerChurnOrangeDays:
			f.ChurnKey = "orange"
		case days <= customerChurnRedDays:
			f.ChurnKey = "red"
		default:
			f.ChurnKey = "black"
		}
	}
	return f
}

// customerActivityMatches 判定一个客户是否命中筛选条件（activity / churn，空串表示不限）。
func customerActivityMatches(f customerActivityFacts, activity, churn string) bool {
	switch activity {
	case "active":
		if !f.Active {
			return false
		}
	case "inactive":
		if f.Active {
			return false
		}
	case "monthly":
		if !f.Active || !f.Monthly {
			return false
		}
	case "nonmonthly":
		if !f.Active || f.Monthly {
			return false
		}
	case "":
	default:
		return false
	}
	if churn != "" && f.ChurnKey != churn {
		return false
	}
	return true
}

// CustomerActivityIDsByRange 返回命中活跃度筛选的客户 user_id（供客户列表筛选）。
func (s *Service) CustomerActivityIDsByRange(ctx context.Context, req *orderdto.CustomerActivityIDsReq) (*orderdto.CustomerActivityIDsResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	obs := to.AddDate(0, 0, -1)
	obsDay := time.Date(obs.Year(), obs.Month(), obs.Day(), 0, 0, 0, 0, time.UTC)
	rows, err := s.orders.CustomerActivityRows(ctx, req.ProjectID, from, to,
		obsDay.Format("2006-01"), obsDay.AddDate(0, -1, 0).Format("2006-01"), nil)
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	activity, churn := strings.TrimSpace(req.Activity), strings.TrimSpace(req.Churn)
	out := &orderdto.CustomerActivityIDsResp{UserIDs: []int64{}}
	for _, r := range rows {
		if r == nil {
			continue
		}
		if !customerActivityMatches(customerActivityFactsOf(r, obsDay), activity, churn) {
			continue
		}
		out.UserIDs = append(out.UserIDs, r.UserID)
	}
	sort.Slice(out.UserIDs, func(i, j int) bool { return out.UserIDs[i] < out.UserIDs[j] })
	out.Total = int64(len(out.UserIDs))
	if len(out.UserIDs) > limit {
		out.UserIDs = out.UserIDs[:limit]
	}
	return out, nil
}

// CustomerActivityByRange 组装客户活跃度分析：活跃 / 非活跃两组 + 生命周期分层
// + 流失四档 + 非活跃客户的订单数分布。观察点 = 区间末日。
func (s *Service) CustomerActivityByRange(ctx context.Context, req *orderdto.CustomerActivityReq) (*orderdto.CustomerActivityResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	obs := to.AddDate(0, 0, -1)
	obsDay := time.Date(obs.Year(), obs.Month(), obs.Day(), 0, 0, 0, 0, time.UTC)
	rows, err := s.orders.CustomerActivityRows(ctx, req.ProjectID, from, to,
		obsDay.Format("2006-01"), obsDay.AddDate(0, -1, 0).Format("2006-01"), nil)
	if err != nil {
		return nil, err
	}
	out := &orderdto.CustomerActivityResp{
		ProjectID:       req.ProjectID,
		From:            from.Format(utils.LayoutDay),
		To:              obsDay.Format(utils.LayoutDay),
		ObservationDate: obsDay.Format(utils.LayoutDay),
		Active:          newCustomerActivityGroup(),
		Inactive:        newCustomerActivityGroup(),
	}
	churn := map[string]int64{}
	dist := map[int64]int64{}
	for _, r := range rows {
		if r == nil {
			continue
		}
		out.TotalBuyers++
		f := customerActivityFactsOf(r, obsDay)
		if f.Active {
			out.Active.Customers++
			bumpActivitySlice(out.Active.Lifecycle, f.Tier)
			if f.Monthly {
				out.Active.Monthly++
				bumpActivitySlice(out.Active.MonthlyLifecycle, f.Tier)
			} else {
				out.Active.NonMonthly++
				bumpActivitySlice(out.Active.NonMonthlyLifecycle, f.Tier)
			}
			continue
		}
		out.Inactive.Customers++
		bumpActivitySlice(out.Inactive.Lifecycle, f.Tier)
		dist[r.RangeOrders]++
		churn[f.ChurnKey]++
	}
	out.Churn = newCustomerActivitySlices(customerChurnTiers)
	for _, it := range out.Churn {
		it.Customers = churn[it.Key]
	}
	counts := make([]int64, 0, len(dist))
	for c := range dist {
		counts = append(counts, c)
	}
	sort.Slice(counts, func(i, j int) bool { return counts[i] < counts[j] })
	for _, c := range counts {
		out.OrderDist = append(out.OrderDist, &orderdto.CustomerActivityOrderCount{OrderCount: c, Customers: dist[c]})
	}
	return out, nil
}
