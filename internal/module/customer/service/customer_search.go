package customerservice

import (
	"context"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	customerdto "go_wp/internal/module/customer/dto"
	customerenums "go_wp/internal/module/customer/enums"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/utils/sitetz"
)

// OrderFilters 仅接收客户筛选所需的三个订单读口，列表和导出共用。
type OrderFilters interface {
	ordercontract.CustomerSegmentReader
	ordercontract.CustomerRfmSegmentReader
	ordercontract.CustomerActivityIDsReader
}

type CustomerSearch struct {
	Customers    usercontract.CustomerAdminPort
	Projects     projectcontract.ProjectLister
	Orders       OrderFilters
	Assignments  membershipcontract.AssignmentAdminPort
	IncludeTiers bool
}
type CustomerSelection struct {
	Filter    customerdto.CustomerFilter
	ProjectID string
	Request   usercontract.CustomerListReq
	List      *usercontract.CustomerListResp
}

func customerPageSegment(v string) string {
	switch strings.TrimSpace(v) {
	case customerSegmentNew, customerSegmentReturning, customerSegmentRepurchasing:
		return strings.TrimSpace(v)
	}
	return ""
}

const (
	customerSegmentNew          = "new"
	customerSegmentReturning    = "returning"
	customerSegmentRepurchasing = "repurchasing"
)

var customerSegmentMinOrders = map[int]bool{2: true, 3: true, 5: true, 10: true}

var customerRfmSegments = map[string]bool{"vip": true, "potential": true, "low_value": true}

var customerPageActivities = map[string]bool{"active": true, "inactive": true, "monthly": true, "nonmonthly": true}

var customerPageChurns = map[string]bool{"yellow": true, "orange": true, "red": true, "black": true}

func customerPageActivity(v string) string {
	t := strings.TrimSpace(v)
	if customerPageActivities[t] {
		return t
	}
	return ""
}

func customerPageChurn(v string) string {
	t := strings.TrimSpace(v)
	if customerPageChurns[t] {
		return t
	}
	return ""
}

// activityCustomerIDs 把活跃度 / 流失筛选解析成 user_id 集合（走订单模块的活跃口径）。
func (s *CustomerSearch) activityCustomerIDs(ctx context.Context, projectID string, f customerdto.CustomerFilter) ([]int64, error) {
	if f.Activity == "" && f.Churn == "" {
		return nil, nil
	}
	if s.Orders == nil || s.Projects == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerFilterActUnavailable)
	}
	if projectID == "" {
		return []int64{}, nil
	}
	res, err := s.Orders.CustomerActivityIDsByRange(ctx, &ordercontract.CustomerActivityIDsReq{ProjectID: projectID, From: f.SegmentFrom, To: f.SegmentTo, Activity: f.Activity, Churn: f.Churn, Limit: customerSegmentFilterLimit})
	if err != nil {
		return nil, err
	}
	if res == nil || res.Total > int64(len(res.UserIDs)) {
		return nil, customerenums.Err(customerenums.KeyCustomerFilterActUnavailable)
	}
	ids := res.UserIDs
	if ids == nil {
		return []int64{}, nil
	}
	return ids, nil
}

// CustomerPageRfmSegment 校验并返回合法的 RFM 分段名（空串表示不限）。
func CustomerPageRfmSegment(v string) string {
	trimmed := strings.TrimSpace(v)
	if customerRfmSegments[trimmed] {
		return trimmed
	}
	return ""
}

func customerPageTierIDs(single string, many []string) []int64 {
	seen := make(map[int64]struct{}, len(many)+1)
	out := make([]int64, 0, len(many)+1)
	appendRaw := func(raw string) {
		n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || n <= 0 {
			return
		}
		if _, ok := seen[n]; ok {
			return
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	appendRaw(single)
	for _, raw := range many {
		appendRaw(raw)
	}
	return out
}

func customerPageMinOrders(v string) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || !customerSegmentMinOrders[n] {
		return 0
	}
	return n
}

func (s *CustomerSearch) segmentCustomerIDs(ctx context.Context, projectID string, f customerdto.CustomerFilter) ([]int64, error) {
	if f.Segment == "" && f.MinOrders == 0 {
		return nil, nil
	}
	if s.Orders == nil || s.Projects == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerFilterSegmentUnavailable)
	}
	if projectID == "" {
		return []int64{}, nil
	}
	res, err := s.Orders.CustomerSegmentIDsByRange(ctx, &ordercontract.CustomerSegmentIDsReq{ProjectID: projectID, From: f.SegmentFrom, To: f.SegmentTo, Segment: f.Segment, MinOrders: f.MinOrders, Limit: customerSegmentFilterLimit})
	if err != nil {
		return nil, err
	}
	if res == nil || res.Total > int64(len(res.UserIDs)) {
		return nil, customerenums.Err(customerenums.KeyCustomerFilterSegmentUnavailable)
	}
	ids := res.UserIDs
	if ids == nil {
		return []int64{}, nil
	}
	return ids, nil
}

const customerSegmentFilterLimit = 500

func customerSegmentWindow(f customerdto.CustomerFilter, now time.Time) (from, to string) {
	from = strings.TrimSpace(f.SegmentFrom)
	to = strings.TrimSpace(f.SegmentTo)
	if from != "" && to != "" {
		return from, to
	}
	u := now.UTC()
	first := time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
	today := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	if strings.TrimSpace(f.SegmentFrom) == "" {
		from = first.Format(utils.LayoutDay)
	}
	if strings.TrimSpace(f.SegmentTo) == "" {
		to = today.Format(utils.LayoutDay)
	}
	return from, to
}

func CustomerStatusFilter(raw string) int {
	switch strings.TrimSpace(raw) {
	case "0":
		return userenums.StatusDisabled
	case "1":
		return userenums.StatusActive
	case "2":
		return userenums.StatusPending
	default:
		return userenums.StatusAll
	}
}

func customerPageLocked(raw string) bool {
	return strings.TrimSpace(raw) == "1"
}

func CustomerVerifiedFilter(raw string) int {
	switch strings.TrimSpace(raw) {
	case "1":
		return usercontract.EmailVerifiedYes
	case "2":
		return usercontract.EmailVerifiedNo
	default:
		return usercontract.EmailVerifiedAll
	}
}

func customerPageDayStart(raw string) *time.Time {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil
	}

	day, err := sitetz.ParseDay(v)
	if err != nil {
		return nil
	}
	return &day
}

func customerPageDayEnd(raw string) *time.Time {
	day := customerPageDayStart(raw)
	if day == nil {
		return nil
	}
	end := day.AddDate(0, 0, 1).Add(-time.Nanosecond)
	return &end
}

func customerPageFilterOf(query *customerdto.CustomersPageQuery) customerdto.CustomerFilter {
	tierIDValues := customerPageTierIDs(query.Tier, query.Tiers)
	var singleTierID int64
	if len(tierIDValues) > 0 {
		singleTierID = tierIDValues[0]
	}
	return customerdto.CustomerFilter{
		Project:        strings.TrimSpace(query.Project),
		Keyword:        strings.TrimSpace(query.Keyword),
		Status:         CustomerStatusFilter(query.Status),
		EmailVerified:  CustomerVerifiedFilter(query.EmailVerified),
		Locked:         customerPageLocked(query.Locked),
		RegisteredFrom: strings.TrimSpace(query.RegisteredFrom),
		RegisteredTo:   strings.TrimSpace(query.RegisteredTo),
		Segment:        customerPageSegment(query.Segment),
		SegmentFrom:    strings.TrimSpace(query.SegmentFrom),
		SegmentTo:      strings.TrimSpace(query.SegmentTo),
		MinOrders:      customerPageMinOrders(query.MinOrders),
		RfmSegment:     CustomerPageRfmSegment(query.Rfm),
		Activity:       customerPageActivity(query.Activity),
		Churn:          customerPageChurn(query.Churn),
		TierID:         singleTierID,
		TierIDs:        tierIDValues,
	}
}
func (s *CustomerSearch) rfmSegmentIDs(ctx context.Context, projectID string, f customerdto.CustomerFilter) ([]int64, error) {
	if f.RfmSegment == "" {
		return nil, nil
	}
	if s.Orders == nil || s.Projects == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerFilterRfmUnavailable)
	}
	if projectID == "" {
		return []int64{}, nil
	}
	res, err := s.Orders.CustomerRfmSegmentIDsByRange(ctx, &ordercontract.CustomerRfmSegmentIDsReq{ProjectID: projectID, From: f.SegmentFrom, To: f.SegmentTo, Segment: f.RfmSegment, Limit: customerSegmentFilterLimit})
	if err != nil {
		return nil, err
	}
	if res == nil || res.Total > int64(len(res.UserIDs)) {
		return nil, customerenums.Err(customerenums.KeyCustomerFilterRfmUnavailable)
	}
	ids := res.UserIDs
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

func intersectCustomerIDs(a, b []int64) []int64 {
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		return b
	case b == nil:
		return a
	}
	inA := make(map[int64]bool, len(a))
	for _, id := range a {
		inA[id] = true
	}
	out := make([]int64, 0, len(b))
	for _, id := range b {
		if inA[id] {
			out = append(out, id)
		}
	}
	return out
}

func (s *CustomerSearch) tierCustomerIDs(ctx context.Context, projectID string, f customerdto.CustomerFilter) (membershipcontract.TierUserFilter, error) {
	tierIDs := utils.MergePositive(f.TierID, f.TierIDs)
	if len(tierIDs) == 0 {
		return membershipcontract.TierUserFilter{}, nil
	}
	if s.Assignments == nil || s.Projects == nil {
		return membershipcontract.TierUserFilter{}, customerenums.Err(customerenums.KeyCustomerFilterTierUnavailable)
	}
	if projectID == "" {
		return membershipcontract.TierUserFilter{IncludeUserIDs: []int64{}}, nil
	}
	return s.Assignments.FilterUserIDs(ctx, projectID, tierIDs)
}

// AuthorizedProject 校验显式传入的工程；只有未指定时才能选择首个可用工程。
func (s *CustomerSearch) AuthorizedProject(ctx context.Context, raw string) (string, error) {
	wanted := strings.TrimSpace(raw)
	if s.Projects == nil {
		if wanted != "" {
			return "", customerenums.Err(customerenums.KeyCustomerProjectInvalid)
		}
		return "", nil
	}
	list, perr := s.Projects.List(ctx)
	if perr != nil {
		return "", perr
	}
	return SelectAuthorizedProject(list, wanted)
}

// SelectAuthorizedProject 只允许选择已授权工程；省略时使用首项。
func SelectAuthorizedProject(list []projectcontract.ProjectResp, wanted string) (string, error) {
	wanted = strings.TrimSpace(wanted)
	if wanted == "" {
		if len(list) == 0 {
			return "", nil
		}
		return list[0].ID, nil
	}
	for _, p := range list {
		if p.ID == wanted {
			return p.ID, nil
		}
	}
	return "", customerenums.Err(customerenums.KeyCustomerProjectInvalid)
}

// selection 只在开始查询时读取一次工程和跨域筛选集合。nil 表示不限客户，非 nil 空集合表示没有命中。
func (s *CustomerSearch) selection(ctx context.Context, query *customerdto.CustomersPageQuery) (*CustomerSelection, error) {
	f := customerPageFilterOf(query)
	result := &CustomerSelection{Filter: f}
	needsProject := f.Project != "" || f.Segment != "" || f.MinOrders != 0 || f.RfmSegment != "" || len(f.TierIDs) > 0 || f.Activity != "" || f.Churn != ""
	if needsProject || s.IncludeTiers {
		project, err := s.AuthorizedProject(ctx, f.Project)
		if err != nil && needsProject {
			return nil, err
		}
		result.ProjectID = project
		if needsProject {
			result.Filter.Project = project
		}
	}
	if s.Customers == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerCapabilityMissing)
	}
	f.SegmentFrom, f.SegmentTo = customerSegmentWindow(f, time.Now())
	var ids []int64
	for _, resolve := range []func(context.Context, string, customerdto.CustomerFilter) ([]int64, error){s.segmentCustomerIDs, s.rfmSegmentIDs, s.activityCustomerIDs} {
		matches, err := resolve(ctx, result.ProjectID, f)
		if err != nil {
			return nil, err
		}
		ids = intersectCustomerIDs(ids, matches)
	}
	tiers, err := s.tierCustomerIDs(ctx, result.ProjectID, f)
	if err != nil {
		return nil, err
	}
	ids = intersectCustomerIDs(ids, tiers.IncludeUserIDs)
	result.Request = usercontract.CustomerListReq{
		Keyword: f.Keyword, Status: f.Status, EmailVerified: f.EmailVerified, LockedOnly: f.Locked,
		RegisteredFrom: utils.NewJSONTimePtr(customerPageDayStart(f.RegisteredFrom)),
		RegisteredTo:   utils.NewJSONTimePtr(customerPageDayEnd(f.RegisteredTo)),
		UserIDs:        ids, ExcludeUserIDs: tiers.ExcludeUserIDs, Page: query.Page, Limit: query.Limit,
	}
	return result, nil
}

func (s *CustomerSearch) Prepare(ctx context.Context, query *customerdto.CustomersPageQuery) (*CustomerSelection, error) {
	result, err := s.selection(ctx, query)
	if err != nil {
		return result, err
	}
	result.List, err = s.Customers.ListCustomers(ctx, &result.Request)
	if err != nil {
		return nil, err
	}
	if result.List != nil {
		result.Request.Page, result.Request.Limit = result.List.Pagination.Page, result.List.Pagination.Limit
	}
	return result, nil
}

// Export 先把勾选 ID 与其他筛选取交集，按实际生效的页码和总数读取。
func (s *CustomerSearch) Export(ctx context.Context, query *customerdto.CustomerExportQuery) ([]*usercontract.CustomerResp, error) {
	var selected []int64
	seen := make(map[int64]bool)
	for _, raw := range query.IDs {
		for _, value := range strings.Split(raw, ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 63)
			if err != nil || id == 0 {
				return nil, userenums.Err(userenums.ErrInvalidParam)
			}
			if !seen[int64(id)] {
				selected = append(selected, int64(id))
				seen[int64(id)] = true
			}
		}
	}
	if len(selected) > export.MaxRows {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	result, err := s.selection(ctx, &query.CustomersPageQuery)
	if err != nil {
		return nil, err
	}
	req := result.Request
	req.UserIDs = intersectCustomerIDs(req.UserIDs, selected)
	req.Page, req.Limit = 1, usercontract.CustomerMaxPageSize
	rows := make([]*usercontract.CustomerResp, 0)
	for {
		list, err := s.Customers.ListCustomers(ctx, &req)
		if err != nil {
			return nil, err
		}
		if list == nil || list.Total < 0 {
			return nil, facing.WithStatus(customerenums.Err(customerenums.KeyCustomerCapabilityMissing), http.StatusInternalServerError)
		}
		if list.Total > export.MaxRows || len(rows)+len(list.List) > export.MaxRows {
			return nil, userenums.Err(userenums.ErrInvalidParam)
		}
		if list.Pagination.Page != req.Page || len(list.List) == 0 && int64(len(rows)) < list.Total {
			return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusConflict)
		}
		rows = append(rows, list.List...)
		if int64(len(rows)) > list.Total || int64(len(rows)) < list.Total && list.Pagination.NextPage <= req.Page {
			return nil, facing.WithStatus(userenums.Err(userenums.ErrInvalidParam), http.StatusConflict)
		}
		if int64(len(rows)) == list.Total {
			return rows, nil
		}
		req.Page = list.Pagination.NextPage
	}
}

func CustomerListFacts(list *usercontract.CustomerListResp, filter customerdto.CustomerFilter) customerdto.CustomerListResult {
	rows := make([]customerdto.CustomerListRowResp, 0)
	counters := usercontract.CustomerCounters{}
	if list != nil {
		counters = list.Counters
		for _, item := range list.List {
			rows = append(rows, CustomerRow(item))
		}
	}
	params := customerFilterValues(filter)
	tiers := customerTierQueryValues(utils.MergePositive(filter.TierID, filter.TierIDs))
	active := len(params) > 0 || len(tiers) > 0
	if filter.Project != "" {
		params["project"] = filter.Project
	}
	result := customerdto.CustomerListResult{
		Rows: rows, CounterTabs: customerCounterTabs(counters, filter, params),
		FilterActive: active, Filter: filter, FilterTiers: tiers, FilterMinOrders: params["minOrders"],
	}
	if list != nil {
		result.Pagination = list.Pagination
	}
	return result
}

func CustomerRow(item *usercontract.CustomerResp) customerdto.CustomerListRowResp {

	statusKey, statusFallback := userenums.StatusLabel(item.Status)
	verifyKey, verifyFallback := userenums.EmailVerifiedLabel(item.EmailVerified)
	row := customerdto.CustomerListRowResp{
		ID:       item.ID,
		Username: item.Username,
		Email:    item.Email,

		DisplayName:           item.DisplayName,
		Nickname:              item.Nickname,
		Status:                item.Status,
		StatusLabelKey:        statusKey,
		StatusLabelFallback:   statusFallback,
		EmailVerified:         item.EmailVerified,
		EmailVerifiedKey:      verifyKey,
		EmailVerifiedFallback: verifyFallback,

		RegisteredAt:      item.RegisteredAt,
		RegisterIP:        item.RegisterIP,
		RegisterLocation:  item.RegisterLocation,
		LastLoginTime:     item.LastLoginTime,
		LastLoginIP:       item.LastLoginIP,
		LastLoginLocation: item.LastLoginLocation,
		Locked:            item.Locked,
		LockedUntil:       item.LockedUntilTime,
		LoginFailureCount: item.LoginFailureCount,
		CanUnlock:         item.CanUnlock,
		Actionable:        item.Actionable,
		NextStatus:        item.NextStatus,
	}
	if item.Status == userenums.StatusPending {
		row.PendingHintKey = userenums.LabelKeyPendingHint
		row.PendingHintFallback = userenums.LabelPendingHint
	}
	if item.Locked {
		row.LockHintKey = userenums.LabelKeyLockedHint
		row.LockHintFallback = userenums.LabelLockedHint
	} else if item.LoginFailureCount > 0 {
		row.LockHintKey = userenums.LabelKeyFailuresHint
		row.LockHintFallback = userenums.LabelFailuresHint
	}
	return row
}

func customerCounterTabs(counters usercontract.CustomerCounters, filter customerdto.CustomerFilter, params map[string]string) []customerdto.CounterTabResp {
	setStatus := func(v int) func(map[string]string) {
		return func(q map[string]string) {
			if v == userenums.StatusAll {
				delete(q, "status")
				return
			}
			q["status"] = strconv.Itoa(v)
		}
	}
	setVerified := func(v int) func(map[string]string) {
		return func(q map[string]string) {
			if v == usercontract.EmailVerifiedAll {
				delete(q, "emailVerified")
				return
			}
			q["emailVerified"] = strconv.Itoa(v)
		}
	}

	allKey, allLabel := userenums.StatusLabel(userenums.StatusAll)
	activeKey, activeLabel := userenums.StatusLabel(userenums.StatusActive)
	disabledKey, disabledLabel := userenums.StatusLabel(userenums.StatusDisabled)
	pendingKey, pendingLabel := userenums.StatusLabel(userenums.StatusPending)
	lockedKey, lockedLabel := userenums.LabelKeyStatusLocked, userenums.LabelStatusLocked
	verifiedKey, verifiedLabel := userenums.EmailVerifiedLabel(true)
	unverifiedKey, unverifiedLabel := userenums.EmailVerifiedLabel(false)
	tabs := []struct {
		Key      string
		LabelKey string
		Label    string
		Count    int64
		Active   bool
		Apply    func(map[string]string)
	}{
		{"all", allKey, allLabel, counters.Total,
			filter.Status == userenums.StatusAll && filter.EmailVerified == usercontract.EmailVerifiedAll && !filter.Locked,
			func(q map[string]string) { delete(q, "status"); delete(q, "emailVerified"); delete(q, "locked") }},
		{"active", activeKey, activeLabel, counters.Active,
			filter.Status == userenums.StatusActive, setStatus(userenums.StatusActive)},
		{"disabled", disabledKey, disabledLabel, counters.Disabled,
			filter.Status == userenums.StatusDisabled, setStatus(userenums.StatusDisabled)},
		{"pending", pendingKey, pendingLabel, counters.Pending,
			filter.Status == userenums.StatusPending, setStatus(userenums.StatusPending)},
		{"locked", lockedKey, lockedLabel, counters.Locked,
			filter.Locked, func(q map[string]string) { q["locked"] = "1" }},
		{"verified", verifiedKey, verifiedLabel, counters.Verified,
			filter.EmailVerified == usercontract.EmailVerifiedYes, setVerified(usercontract.EmailVerifiedYes)},
		{"unverified", unverifiedKey, unverifiedLabel, counters.Unverified,
			filter.EmailVerified == usercontract.EmailVerifiedNo, setVerified(usercontract.EmailVerifiedNo)},
	}
	out := make([]customerdto.CounterTabResp, 0, len(tabs))
	for _, t := range tabs {
		q := maps.Clone(params)
		t.Apply(q)
		out = append(out, customerdto.CounterTabResp{
			Key: t.Key, LabelKey: t.LabelKey, Label: t.Label,
			Count: t.Count, Active: t.Active, Params: q,
		})
	}
	return out
}

func customerFilterValues(filter customerdto.CustomerFilter) map[string]string {
	q := map[string]string{}
	setIf := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			q[k] = v
		}
	}

	setIf("keyword", filter.Keyword)
	setIf("status", customerStatusQueryValue(filter.Status))
	setIf("emailVerified", customerVerifiedQueryValue(filter.EmailVerified))
	setIf("locked", customerLockedQueryValue(filter.Locked))
	setIf("registeredFrom", filter.RegisteredFrom)
	setIf("registeredTo", filter.RegisteredTo)
	setIf("segment", filter.Segment)
	setIf("minOrders", customerMinOrdersQueryValue(filter.MinOrders))
	setIf("rfm", filter.RfmSegment)
	setIf("activity", filter.Activity)
	setIf("churn", filter.Churn)
	setIf("segmentFrom", filter.SegmentFrom)
	setIf("segmentTo", filter.SegmentTo)
	return q
}

func customerTierQueryValues(ids []int64) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			out = append(out, strconv.FormatInt(id, 10))
		}
	}
	return out
}

func customerMinOrdersQueryValue(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func customerStatusQueryValue(status int) string {
	if status == userenums.StatusAll {
		return ""
	}
	return strconv.Itoa(status)
}

func customerLockedQueryValue(locked bool) string {
	if !locked {
		return ""
	}
	return "1"
}

func customerVerifiedQueryValue(v int) string {
	if v == usercontract.EmailVerifiedAll {
		return ""
	}
	return strconv.Itoa(v)
}
