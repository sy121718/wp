package orderservice

import (
	"context"
	"math/big"
	"reflect"
	"strings"
	"time"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

func buildCouponEntity(req *orderdto.CouponSaveReq, now time.Time) (*ordermodel.CouponEntity, error) {
	if req == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	startsAt, serr := parseCouponTime(req.StartsAt)
	if serr != nil {
		return nil, serr
	}
	endsAt, eerr := parseCouponTime(req.EndsAt)
	if eerr != nil {
		return nil, eerr
	}
	rules, err := normalizeCouponEligibility(req.CouponEligibility)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	e := &ordermodel.CouponEntity{
		Eligibility: raw, AutoApply: req.AutoApply,
		ProjectID:     strings.TrimSpace(req.ProjectID),
		Code:          normalizeCouponCode(req.Code),
		Name:          strings.TrimSpace(req.Name),
		DiscountType:  strings.TrimSpace(req.DiscountType),
		DiscountValue: req.DiscountValue,
		MinSubtotal:   req.MinSubtotal,
		MaxUses:       req.MaxUses,
		PerUserLimit:  req.PerUserLimit,
		StartsAt:      startsAt,
		EndsAt:        endsAt,
		Status:        req.Status,
		Remark:        strings.TrimSpace(req.Remark),
		CreateBy:      req.OperatorID,
		UpdateBy:      req.OperatorID,
		CreateTime:    now,
		UpdateTime:    now,
	}
	if err := validateCouponRule(e); err != nil {
		return nil, err
	}
	return e, nil
}

func (s *Service) CreateCoupon(ctx context.Context, req *orderdto.CouponSaveReq) (res *orderdto.CouponResp, err error) {
	now := time.Now()
	e, err := buildCouponEntity(req, now)
	if err != nil {
		return nil, err
	}
	existing, gerr := s.coupons.GetByCode(ctx, e.ProjectID, e.Code)
	if gerr != nil {
		return nil, gerr
	}
	if existing != nil {
		return nil, orderenums.Err(orderenums.ErrCouponCodeTaken)
	}
	if cerr := s.coupons.Create(ctx, e); cerr != nil {
		if database.IsUniqueViolation(cerr) {
			return nil, orderenums.Err(orderenums.ErrCouponCodeTaken)
		}
		return nil, cerr
	}
	return toCouponResp(e, now)
}

// CreateCouponTx 在调用方事务内创建优惠券，供弃购召回等跨模块原子写复用。
func (s *Service) CreateCouponTx(ctx context.Context, tx *gorm.DB, req *orderdto.CouponSaveReq) (res *orderdto.CouponResp, err error) {
	if tx == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	now := time.Now()
	e, err := buildCouponEntity(req, now)
	if err != nil {
		return nil, err
	}
	existing, gerr := s.coupons.GetByCodeTx(ctx, tx, e.ProjectID, e.Code)
	if gerr != nil {
		return nil, gerr
	}
	if existing != nil {
		return nil, orderenums.Err(orderenums.ErrCouponCodeTaken)
	}
	if cerr := s.coupons.CreateTx(ctx, tx, e); cerr != nil {
		if database.IsUniqueViolation(cerr) {
			return nil, orderenums.Err(orderenums.ErrCouponCodeTaken)
		}
		return nil, cerr
	}
	return toCouponResp(e, now)
}

func (s *Service) UpdateCoupon(ctx context.Context, req *orderdto.CouponSaveReq) (res *orderdto.CouponResp, err error) {
	if req == nil || req.ID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	projectID, perr := s.locateCouponProject(ctx, req.ID)
	if perr != nil {
		return nil, perr
	}
	existing, err := s.coupons.GetByID(ctx, projectID, req.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, orderenums.Err(orderenums.ErrCouponNotFound)
	}
	startsAt, serr := parseCouponTime(req.StartsAt)
	if serr != nil {
		return nil, serr
	}
	endsAt, eerr := parseCouponTime(req.EndsAt)
	if eerr != nil {
		return nil, eerr
	}
	now := time.Now()

	rules, err := normalizeCouponEligibility(req.CouponEligibility)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	next := *existing
	next.Eligibility = raw
	next.AutoApply = req.AutoApply
	next.Name = strings.TrimSpace(req.Name)
	next.DiscountType = strings.TrimSpace(req.DiscountType)
	next.DiscountValue = req.DiscountValue
	next.MinSubtotal = req.MinSubtotal
	next.MaxUses = req.MaxUses
	next.PerUserLimit = req.PerUserLimit
	next.StartsAt = startsAt
	next.EndsAt = endsAt
	next.Status = req.Status
	next.Remark = strings.TrimSpace(req.Remark)
	if verr := validateCouponRule(&next); verr != nil {
		return nil, verr
	}
	fields := map[string]any{
		"eligibility": next.Eligibility, "auto_apply": next.AutoApply,
		"name":           next.Name,
		"discount_type":  next.DiscountType,
		"discount_value": next.DiscountValue,
		"min_subtotal":   next.MinSubtotal,
		"max_uses":       next.MaxUses,
		"per_user_limit": next.PerUserLimit,
		"starts_at":      next.StartsAt,
		"ends_at":        next.EndsAt,
		"status":         next.Status,
		"remark":         next.Remark,
		"update_by":      req.OperatorID,
		"update_time":    now,
	}
	if uerr := s.coupons.UpdateFields(ctx, next.ProjectID, next.ID, fields); uerr != nil {
		return nil, uerr
	}
	updated, err := s.coupons.GetByID(ctx, next.ProjectID, next.ID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, orderenums.Err(orderenums.ErrCouponNotFound)
	}
	return toCouponResp(updated, now)
}

func (s *Service) GetCoupon(ctx context.Context, couponID uint64) (res *orderdto.CouponResp, err error) {
	if couponID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID, perr := s.locateCouponProject(ctx, couponID)
	if perr != nil {
		return nil, perr
	}
	e, err := s.coupons.GetByID(ctx, projectID, couponID)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, orderenums.Err(orderenums.ErrCouponNotFound)
	}
	resp, err := toCouponResp(e, time.Now())
	if err != nil {
		return nil, err
	}
	if err = s.attachCouponNames(ctx, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

var couponStates = []string{
	orderenums.CouponStateEnabled,
	orderenums.CouponStateDisabled,
	orderenums.CouponStateExpired,
	orderenums.CouponStateNotStarted,
	orderenums.CouponStateExhausted,
}

// CouponList 用授权范围构造列表，个人入口缺少可见 ID 时仅返回空集。
func (s *Service) CouponList(ctx context.Context, projects []projectcontract.ProjectResp, query *orderdto.CouponPageQuery, mineOnly bool, ids []uint64) (*orderdto.CouponListResult, error) {
	if query == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if mineOnly && ids == nil {
		ids = []uint64{}
	}
	page, limit := ListPageParams(query.Page, query.Limit, query.Offset)
	view := &orderdto.CouponListResult{
		SelectedProject: projectcontract.PickSelected(query.Project, projects),
		Projects:        projects,
		MineOnly:        mineOnly,
		FilterStatus:    strings.ToLower(strings.TrimSpace(query.Status)),
		FilterKeyword:   strings.TrimSpace(query.Keyword),
		Pagination:      pagination.NewPage(0, page, limit),
	}
	view.HasFilter = view.FilterStatus != "" || view.FilterKeyword != ""
	for _, state := range couponStates {
		key, fallback := orderenums.CouponStateLabel(state)
		view.StatusOptions = append(view.StatusOptions, orderdto.CouponStatusOption{Value: state, Key: key, Fallback: fallback})
	}
	filter, err := couponFilter(view.FilterStatus)
	if err != nil {
		return nil, err
	}
	if view.SelectedProject == "" {
		return view, nil
	}
	filter.ProjectID, filter.Keyword, filter.IDs = view.SelectedProject, view.FilterKeyword, ids
	list, err := s.listCoupons(ctx, filter, page, 0, limit)
	if err != nil {
		return nil, err
	}
	view.BatchEnabled, view.TaxEnabled = list.BatchEnabled, list.TaxEnabled
	view.Coupons, view.Pagination = list.List, list.Pagination
	return view, nil
}

// CouponDetail 校验工程归属后读取最近核销记录。
func (s *Service) CouponDetail(ctx context.Context, couponID uint64, query *orderdto.CouponDetailPageQuery) (*orderdto.CouponDetailResult, error) {
	const limit = 50
	if query == nil || strings.TrimSpace(query.Project) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	projectID := strings.TrimSpace(query.Project)
	cp, err := s.GetCoupon(ctx, couponID)
	if err != nil {
		return nil, err
	}
	if cp == nil || cp.ProjectID != projectID {
		return nil, orderenums.Err(orderenums.ErrCouponNotFound)
	}
	records, err := s.ListCouponRedemptions(ctx, &orderdto.CouponRedemptionListReq{ProjectID: projectID, CouponID: couponID, Limit: limit})
	if err != nil {
		return nil, err
	}
	return &orderdto.CouponDetailResult{
		SelectedProject: projectID,
		Coupon:          cp,
		Redemptions:     records.List,
		RedemptionTotal: records.Total,
		RedemptionLimit: limit,
		ListQuery:       query.ListQuery,
		MineOnly:        query.Origin == "mine",
	}, nil
}

// couponFilter 对应 couponState 的优先级。查询保留独立列条件，供工程和状态索引使用。
func couponFilter(state string) (ordermodel.CouponFilter, error) {
	var f ordermodel.CouponFilter
	enabled, disabled, yes, no := ordermodel.CouponStatusEnabled, ordermodel.CouponStatusDisabled, true, false
	switch state {
	case "":
	case orderenums.CouponStateDisabled:
		f.Status = &disabled
	case orderenums.CouponStateExpired:
		f.Status, f.Expired = &enabled, &yes
	case orderenums.CouponStateNotStarted:
		f.Status, f.Expired, f.Started = &enabled, &no, &no
	case orderenums.CouponStateExhausted:
		f.Status, f.Expired, f.Started, f.Exhausted = &enabled, &no, &yes, &yes
	case orderenums.CouponStateEnabled:
		f.Status, f.Expired, f.Started, f.Exhausted = &enabled, &no, &yes, &no
	default:
		return f, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return f, nil
}

func (s *Service) ListCoupons(ctx context.Context, req *orderdto.CouponListReq) (res *orderdto.CouponListResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	f, err := couponFilter(strings.ToLower(strings.TrimSpace(req.Status)))
	if err != nil {
		return nil, err
	}
	f.ProjectID, f.Keyword, f.IDs = req.ProjectID, req.Keyword, req.IDs
	return s.listCoupons(ctx, f, req.Page, req.Offset, req.Limit)
}

func (s *Service) listCoupons(ctx context.Context, f ordermodel.CouponFilter, page, offset, size int) (*orderdto.CouponListResp, error) {
	// 数据库时刻精度为微秒。计数、分页和行状态共用这一次读时钟的结果。
	f.Now = time.Now().UTC().Truncate(time.Microsecond)
	limit, resolve := orderListRange(page, offset, size)
	list, total, lerr := s.coupons.List(ctx, f, resolve)
	if lerr != nil {
		return nil, lerr
	}
	fset := s.enabledFeatures(f.ProjectID, "")
	res := &orderdto.CouponListResp{BatchEnabled: fset.Has(projectcontract.FeatureCouponBatch), TaxEnabled: fset.Has(projectcontract.FeatureTax), Pagination: pagination.NewPage(total, page, limit), List: make([]*orderdto.CouponResp, 0, len(list)), Total: total}
	if page > 0 {
		res.Page, res.Limit = res.Pagination.Page, limit
	}
	for _, e := range list {
		resp, err := toCouponResp(e, f.Now)
		if err != nil {
			return nil, err
		}
		res.List = append(res.List, resp)
	}
	return res, nil
}

// DeleteCoupon 是单条删除，与批量删除共用同一条事务内删除规则：
// 锁券行、复核存在性、在同一事务里计核销并删除，按受影响行数确认。
func (s *Service) DeleteCoupon(ctx context.Context, couponID uint64) (err error) {
	if couponID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	targets, missing, terr := s.resolveCouponTargets(ctx, []uint64{couponID}, "")
	if terr != nil {
		return terr
	}
	_, err = s.deleteCouponTargetsTx(ctx, targets, missing, 1)
	return err
}

func (s *Service) ListCouponRedemptions(ctx context.Context, req *orderdto.CouponRedemptionListReq) (res *orderdto.CouponRedemptionListResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	limit := req.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	list, total, lerr := s.coupons.ListRedemptions(ctx, ordermodel.CouponRedemptionFilter{
		ProjectID: req.ProjectID,
		CouponID:  req.CouponID,
		Code:      normalizeCouponCode(req.Code),
		OrderID:   req.OrderID,
	}, pagination.ByOffset(req.Offset, limit))
	if lerr != nil {
		return nil, lerr
	}
	res = &orderdto.CouponRedemptionListResp{List: make([]*orderdto.CouponRedemptionResp, 0, len(list)), Total: total}
	for _, e := range list {
		res.List = append(res.List, &orderdto.CouponRedemptionResp{
			ID: e.ID, CouponID: e.CouponID, Code: e.Code,
			OrderID: e.OrderID, OrderNo: e.OrderNo,
			DiscountAmount: e.DiscountAmount,
			Currency:       e.Currency,
			UserID:         e.UserID,
			CreateTime:     utils.NewJSONTime(e.CreateTime),
		})
	}
	return res, nil
}

func (s *Service) ValidateCoupon(ctx context.Context, req *orderdto.CouponValidateReq) (res *orderdto.CouponValidateResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	code := normalizeCouponCode(req.Code)
	if code == "" {
		return nil, orderenums.Err(orderenums.ErrCouponCodeRequired)
	}
	e, err := s.coupons.GetByCode(ctx, req.ProjectID, code)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, orderenums.Err(orderenums.ErrCouponNotFound)
	}
	currencyReq := &orderdto.CreateOrderReq{Currency: req.Currency}
	if err := s.validateOrderCurrency(ctx, currencyReq); err != nil {
		return nil, err
	}
	fx, err := s.orderFXSnapshot(ctx, req.ProjectID, orderCurrencyOf(currencyReq), orderCurrency())
	if err != nil {
		return nil, err
	}
	var rate *big.Rat
	if fx != nil {
		if parsed, ok := new(big.Rat).SetString(strings.TrimSpace(fx.Rate)); ok && parsed.Sign() > 0 {
			rate = new(big.Rat).Inv(parsed)
		}
	}
	subtotal := max(int64(0), req.Subtotal)
	var items []*ordermodel.OrderItemEntity
	if len(req.Items) > 0 {
		create := &orderdto.CreateOrderReq{ProjectID: req.ProjectID, Items: req.Items, RequirePublished: true}
		items, subtotal, err = s.buildOrderItems(ctx, create, req.ProjectID, time.Now())
		if err != nil {
			return nil, err
		}
	}
	assessment, err := assessCoupon(e, couponScope{Country: req.Country, Province: req.Province, SiteID: req.SiteID, AuthenticatedUserID: &req.UserID, Items: items, Subtotal: subtotal, Email: req.CustomerEmail, Authenticated: req.UserID > 0, Rate: rate}, time.Now())
	if err != nil {
		return nil, err
	}
	res = &orderdto.CouponValidateResp{CouponID: e.ID, Code: e.Code, Name: e.Name, DiscountType: e.DiscountType, DiscountValue: e.DiscountValue, Subtotal: subtotal, Total: subtotal, EligibleSubtotal: assessment.Subtotal, EligibleQuantity: assessment.Quantity}
	if assessment.Reason != "" {
		res.Message = assessment.Reason
		return res, nil
	}
	if e.PerUserLimit > 0 && req.UserID > 0 {
		used, err := s.coupons.CountRedemptions(ctx, e.ProjectID, e.ID, &req.UserID)
		if err != nil {
			return nil, err
		}
		if used >= int64(e.PerUserLimit) {
			res.Message = orderenums.ErrCouponUserLimit
			return res, nil
		}
	}
	res.Usable = true
	res.DiscountAmount = assessment.Discount
	res.Total = subtotal - assessment.Discount
	return res, nil
}

func toCouponResp(e *ordermodel.CouponEntity, now time.Time) (*orderdto.CouponResp, error) {
	if e == nil {
		return nil, nil
	}
	rules, err := couponEligibilityOf(e)
	if err != nil {
		return nil, err
	}
	state := couponState(e, now)
	key, fallback := orderenums.CouponStateLabel(state)
	nextStatus := ordermodel.CouponStatusDisabled
	if e.Status == ordermodel.CouponStatusDisabled {
		nextStatus = ordermodel.CouponStatusEnabled
	}
	return &orderdto.CouponResp{CouponEligibility: rules, AutoApply: e.AutoApply, ProductNames: map[string]string{}, VariantNames: map[string]string{},
		BaseCurrency: orderCurrency(),
		CanToggle:    e.Status == ordermodel.CouponStatusEnabled || e.Status == ordermodel.CouponStatusDisabled,
		NextStatus:   nextStatus,
		TimeZone:     couponWindowLocation.String(),
		ID:           e.ID, ProjectID: e.ProjectID,
		Code: e.Code, Name: e.Name,
		DiscountType: e.DiscountType, DiscountValue: e.DiscountValue,
		MinSubtotal:  e.MinSubtotal,
		MaxUses:      e.MaxUses,
		UsedCount:    e.UsedCount,
		PerUserLimit: e.PerUserLimit,
		StartsAt:     utils.NewJSONTimePtr(e.StartsAt),
		EndsAt:       utils.NewJSONTimePtr(e.EndsAt),
		Status:       e.Status,
		State:        state,
		StateLabel:   orderdto.StatusLabelFact{Key: key, Fallback: fallback},
		Remark:       e.Remark,
		CreateTime:   utils.NewJSONTime(e.CreateTime),
		UpdateTime:   utils.NewJSONTime(e.UpdateTime),
	}, nil
}

const (
	maxCouponCodeLen = 64

	maxCouponNameLen = 120

	maxCouponRemarkLen = 255
)

func normalizeCouponCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

var couponTimeLayouts = []string{
	"2006-01-02T15:04:05", "2006-01-02T15:04",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

var couponWindowLocation = time.UTC

func parseCouponTime(raw string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	for _, layout := range couponTimeLayouts {
		if t, err := time.ParseInLocation(layout, s, couponWindowLocation); err == nil {

			u := t.UTC()
			return &u, nil
		}
	}
	return nil, orderenums.Err(orderenums.ErrCouponWindowInvalid)
}

func validateCouponRule(e *ordermodel.CouponEntity) error {
	if strings.TrimSpace(e.ProjectID) == "" {
		return orderenums.Err(orderenums.ErrProjectRequired)
	}
	if e.Code == "" {
		return orderenums.Err(orderenums.ErrCouponCodeRequired)
	}
	if len(e.Code) > maxCouponCodeLen || len(e.Name) > maxCouponNameLen || len(e.Remark) > maxCouponRemarkLen {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	switch e.DiscountType {
	case ordermodel.CouponTypePercent:
		if e.DiscountValue <= 0 || e.DiscountValue > 100 {
			return orderenums.Err(orderenums.ErrCouponValueInvalid)
		}
	case ordermodel.CouponTypeFixed:
		if e.DiscountValue <= 0 {
			return orderenums.Err(orderenums.ErrCouponValueInvalid)
		}
	default:
		return orderenums.Err(orderenums.ErrCouponTypeInvalid)
	}
	if e.MinSubtotal < 0 {
		return orderenums.Err(orderenums.ErrCouponValueInvalid)
	}
	if e.MaxUses < 0 || e.PerUserLimit < 0 {
		return orderenums.Err(orderenums.ErrCouponValueInvalid)
	}
	if e.StartsAt != nil && e.EndsAt != nil && !e.EndsAt.After(*e.StartsAt) {

		return orderenums.Err(orderenums.ErrCouponWindowInvalid)
	}
	if e.Status != ordermodel.CouponStatusEnabled && e.Status != ordermodel.CouponStatusDisabled {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	return nil
}

func couponDiscount(e *ordermodel.CouponEntity, subtotal int64) int64 {
	return couponDiscountWithRate(e, subtotal, nil)
}

func couponDiscountWithRate(e *ordermodel.CouponEntity, subtotal int64, toOrderRate *big.Rat) int64 {
	if e == nil || subtotal <= 0 {
		return 0
	}
	var d int64
	switch e.DiscountType {
	case ordermodel.CouponTypePercent:
		d = mulDivInt64(subtotal, e.DiscountValue, 100)
	case ordermodel.CouponTypeFixed:
		d = e.DiscountValue
		if toOrderRate != nil && toOrderRate.Sign() > 0 {
			d = convertCents(d, toOrderRate)
		}
	default:
		return 0
	}
	if d > subtotal {

		d = subtotal
	}
	if d < 0 {
		d = 0
	}
	return d
}

func couponRuleCheck(e *ordermodel.CouponEntity, subtotal int64, now time.Time) string {
	return couponRuleCheckWithRate(e, subtotal, now, nil)
}

func couponRuleCheckWithRate(e *ordermodel.CouponEntity, subtotal int64, now time.Time, toOrderRate *big.Rat) string {
	if e == nil {
		return orderenums.ErrCouponNotFound
	}
	minSubtotal := e.MinSubtotal
	if toOrderRate != nil && toOrderRate.Sign() > 0 && minSubtotal > 0 {
		minSubtotal = convertCents(minSubtotal, toOrderRate)
	}
	switch couponState(e, now) {
	case orderenums.CouponStateDisabled:
		return orderenums.ErrCouponDisabled
	case orderenums.CouponStateNotStarted:
		return orderenums.ErrCouponNotStarted
	case orderenums.CouponStateExpired:
		return orderenums.ErrCouponExpired
	case orderenums.CouponStateExhausted:
		return orderenums.ErrCouponExhausted
	}
	if subtotal < minSubtotal {
		return orderenums.ErrCouponMinSubtotal
	}
	return ""
}

func couponState(e *ordermodel.CouponEntity, now time.Time) string {
	if e == nil {
		return ""
	}
	switch {
	case e.Status != ordermodel.CouponStatusEnabled:
		return orderenums.CouponStateDisabled
	case e.EndsAt != nil && now.After(*e.EndsAt):
		return orderenums.CouponStateExpired
	case e.StartsAt != nil && now.Before(*e.StartsAt):
		return orderenums.CouponStateNotStarted
	case e.MaxUses > 0 && e.UsedCount >= e.MaxUses:
		return orderenums.CouponStateExhausted
	}
	return orderenums.CouponStateEnabled
}

func (s *Service) redeemCouponTx(ctx context.Context, tx *gorm.DB, d *orderDraft) error {
	e := d.appliedCoupon
	if e == nil {
		return nil
	}
	orderID, orderNo, discount, userID, now := d.head.ID, d.head.OrderNo, d.couponDiscount, d.head.UserID, d.now

	locked, lerr := s.coupons.LockByIDTx(ctx, tx, e.ProjectID, e.ID)
	if lerr != nil {
		return lerr
	}
	if locked == nil {
		return orderenums.Err(orderenums.ErrCouponNotFound)
	}
	e = locked
	checked, err := assessCoupon(e, d.couponScope, now)
	if err != nil {
		return err
	}
	if checked.Reason != "" {
		return orderenums.Err(checked.Reason)
	}
	if d.couponAssessment == nil || checked.Discount != discount || !reflect.DeepEqual(checked.Eligible, d.couponAssessment.Eligible) || !reflect.DeepEqual(checked.Rules, d.couponAssessment.Rules) {
		return orderenums.Err(orderenums.ErrPurchaseChanged)
	}
	if e.PerUserLimit > 0 && userID != nil {
		used, cerr := s.coupons.CountRedemptionsTx(ctx, tx, e.ProjectID, e.ID, userID)
		if cerr != nil {
			return cerr
		}
		if used >= int64(e.PerUserLimit) {
			return orderenums.Err(orderenums.ErrCouponUserLimit)
		}
	}
	inserted, ierr := s.coupons.InsertRedemptionTx(ctx, tx, &ordermodel.CouponRedemptionEntity{
		CouponID:       e.ID,
		ProjectID:      e.ProjectID,
		Code:           e.Code,
		OrderID:        orderID,
		OrderNo:        orderNo,
		DiscountAmount: discount,
		UserID:         userID,
		CreateTime:     now,
	})
	if ierr != nil {
		return ierr
	}
	if !inserted {

		return nil
	}
	ok, uerr := s.coupons.IncrementUsedTx(ctx, tx, e.ID)
	if uerr != nil {
		return uerr
	}
	if !ok {

		return orderenums.Err(orderenums.ErrCouponExhausted)
	}
	return nil
}

func (s *Service) auditProjectIDs(ctx context.Context, explicit string) ([]string, error) {
	if pid := strings.TrimSpace(explicit); pid != "" {
		return []string{pid}, nil
	}
	return s.projectIDs(ctx)
}

func (s *Service) AuditCouponCounts(ctx context.Context, req *orderdto.CouponCountAuditReq) (res *orderdto.CouponCountAuditResp, err error) {
	if s == nil || s.coupons == nil {
		return &orderdto.CouponCountAuditResp{Items: []orderdto.CouponCountMismatch{}}, nil
	}
	projectID := ""
	limit := 100
	if req != nil {
		projectID = strings.TrimSpace(req.ProjectID)
		if req.Limit > 0 {
			limit = req.Limit
		}
	}

	projects, perr := s.auditProjectIDs(ctx, projectID)
	if perr != nil {
		return nil, perr
	}
	res = &orderdto.CouponCountAuditResp{Items: make([]orderdto.CouponCountMismatch, 0)}
	for _, pid := range projects {
		if ctx.Err() != nil {
			break
		}
		checked, cerr := s.coupons.CountCoupons(ctx, pid)
		if cerr != nil {
			return nil, cerr
		}

		rows, lerr := s.coupons.ListCountMismatches(ctx, pid, limit)
		if lerr != nil {
			return nil, lerr
		}
		res.Checked += int(checked)
		res.Mismatched += len(rows)
		for _, row := range rows {
			res.Items = append(res.Items, orderdto.CouponCountMismatch{
				CouponID: row.CouponID, ProjectID: row.ProjectID, Code: row.Code,
				UsedCount: row.UsedCount, ActualCount: row.ActualCount,
				Diff: row.UsedCount - row.ActualCount,
			})
		}
	}
	if len(res.Items) > 0 {

		logger.Scene("order").With("mismatched", len(res.Items)).With("checked", res.Checked).
			Warn("券计数与核销明细不一致（只报告，不自动修正）")
	}
	return res, nil
}
