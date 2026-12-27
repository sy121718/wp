package orderservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"math/big"
	"net/mail"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
)

const automaticCouponBatchSize = 200

type couponScope struct {
	Country, Province, SiteID string
	AuthenticatedUserID       *uint64
	Items                     []*ordermodel.OrderItemEntity
	Subtotal                  int64
	Email                     string
	Authenticated             bool
	UserID                    *uint64
	Rate                      *big.Rat
}
type couponAssessment struct {
	Coupon    *ordermodel.CouponEntity
	Rules     orderdto.CouponEligibility
	Eligible  map[int]bool
	Subtotal  int64
	Quantity  int
	Discount  int64
	Automatic bool
	Reason    string
}

func couponTokens(values []string) []string {
	out := []string{}
	for _, value := range values {
		out = append(out, strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' ' })...)
	}
	return out
}
func normalizeCouponEligibility(in orderdto.CouponEligibility) (orderdto.CouponEligibility, error) {
	out := in
	if in.MinimumQuantity < 0 || in.MinimumQuantity > 100000 {
		return out, orderenums.Err(orderenums.ErrInvalidParam)
	}
	normalizeIDs := func(values []string) ([]string, error) {
		seen := map[string]bool{}
		result := []string{}
		for _, value := range couponTokens(values) {
			id, err := uuid.Parse(value)
			if err != nil {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			key := id.String()
			if !seen[key] {
				seen[key] = true
				result = append(result, key)
			}
		}
		if len(result) > 200 {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		sort.Strings(result)
		return result, nil
	}
	normalizeEmails := func(values []string) ([]string, error) {
		seen := map[string]bool{}
		result := []string{}
		for _, value := range couponTokens(values) {
			key := strings.ToLower(value)
			parsed, err := mail.ParseAddress(key)
			if err != nil || parsed.Address != key || len(key) > 254 {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			if !seen[key] {
				seen[key] = true
				result = append(result, key)
			}
		}
		if len(result) > 200 {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		sort.Strings(result)
		return result, nil
	}
	var err error
	if out.ProductIDs, err = normalizeIDs(in.ProductIDs); err != nil {
		return out, err
	}
	if out.ExcludedProductIDs, err = normalizeIDs(in.ExcludedProductIDs); err != nil {
		return out, err
	}
	if out.VariantIDs, err = normalizeIDs(in.VariantIDs); err != nil {
		return out, err
	}
	if out.ExcludedVariantIDs, err = normalizeIDs(in.ExcludedVariantIDs); err != nil {
		return out, err
	}
	if out.AllowedEmails, err = normalizeEmails(in.AllowedEmails); err != nil {
		return out, err
	}
	if out.ExcludedEmails, err = normalizeEmails(in.ExcludedEmails); err != nil {
		return out, err
	}
	if out.SiteIDs, err = normalizeIDs(in.SiteIDs); err != nil {
		return out, err
	}
	normalizeRegions := func(values []string, province bool) ([]string, error) {
		seen := map[string]bool{}
		result := []string{}
		for _, value := range regionTokens(values) {
			country := !province
			if province {
				parts := strings.SplitN(value, ":", 2)
				if len(parts) != 2 {
					return nil, orderenums.Err(orderenums.ErrCouponEligibility)
				}
				c, e := regionCode(parts[0], true)
				if e != nil || c == "*" {
					return nil, orderenums.Err(orderenums.ErrCouponEligibility)
				}
				p, e := regionCode(parts[1], false)
				if e != nil || p == "*" {
					return nil, orderenums.Err(orderenums.ErrCouponEligibility)
				}
				value = c + ":" + p
			} else {
				v, e := regionCode(value, country)
				if e != nil || v == "*" {
					return nil, orderenums.Err(orderenums.ErrCouponEligibility)
				}
				value = v
			}
			if !seen[value] {
				seen[value] = true
				result = append(result, value)
			}
		}
		if len(result) > 200 {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		sort.Strings(result)
		return result, nil
	}
	if out.Countries, err = normalizeRegions(in.Countries, false); err != nil {
		return out, err
	}
	if out.ExcludedCountries, err = normalizeRegions(in.ExcludedCountries, false); err != nil {
		return out, err
	}
	if out.Provinces, err = normalizeRegions(in.Provinces, true); err != nil {
		return out, err
	}
	if out.ExcludedProvinces, err = normalizeRegions(in.ExcludedProvinces, true); err != nil {
		return out, err
	}
	seenUsers := map[uint64]bool{}
	out.AuthenticatedUserIDs = []uint64{}
	for _, id := range in.AuthenticatedUserIDs {
		if id == 0 {
			return out, orderenums.Err(orderenums.ErrInvalidParam)
		}
		if !seenUsers[id] {
			out.AuthenticatedUserIDs = append(out.AuthenticatedUserIDs, id)
			seenUsers[id] = true
		}
	}
	if len(out.AuthenticatedUserIDs) > 200 {
		return out, orderenums.Err(orderenums.ErrInvalidParam)
	}
	sort.Slice(out.AuthenticatedUserIDs, func(i, j int) bool { return out.AuthenticatedUserIDs[i] < out.AuthenticatedUserIDs[j] })
	return out, nil
}
func couponEligibilityOf(e *ordermodel.CouponEntity) (orderdto.CouponEligibility, error) {
	var rules orderdto.CouponEligibility
	if len(e.Eligibility) > 0 {
		if err := json.Unmarshal(e.Eligibility, &rules); err != nil {
			return rules, err
		}
	}
	return normalizeCouponEligibility(rules)
}
func couponContains(values []string, key string) bool {
	n := sort.SearchStrings(values, key)
	return n < len(values) && values[n] == key
}
func couponNeedsItems(r orderdto.CouponEligibility) bool {
	return r.MinimumQuantity > 0 || len(r.ProductIDs)+len(r.VariantIDs)+len(r.ExcludedProductIDs)+len(r.ExcludedVariantIDs) > 0
}
func assessCoupon(e *ordermodel.CouponEntity, scope couponScope, now time.Time) (*couponAssessment, error) {
	rules, err := couponEligibilityOf(e)
	if err != nil {
		return nil, err
	}
	result := &couponAssessment{Coupon: e, Rules: rules, Eligible: map[int]bool{}}
	if len(scope.Items) == 0 && couponNeedsItems(rules) {
		result.Reason = orderenums.ErrCouponContext
		return result, nil
	}
	region := strings.ToUpper(strings.TrimSpace(scope.Country)) + ":" + strings.ToUpper(strings.TrimSpace(scope.Province))
	country := strings.ToUpper(strings.TrimSpace(scope.Country))
	if len(rules.SiteIDs) > 0 && !couponContains(rules.SiteIDs, scope.SiteID) || couponContains(rules.ExcludedCountries, country) || couponContains(rules.ExcludedProvinces, region) || len(rules.Countries) > 0 && !couponContains(rules.Countries, country) || len(rules.Provinces) > 0 && !couponContains(rules.Provinces, region) {
		result.Reason = orderenums.ErrCouponEligibility
		return result, nil
	}
	if len(rules.AuthenticatedUserIDs) > 0 {
		matched := false
		if scope.AuthenticatedUserID != nil {
			for _, id := range rules.AuthenticatedUserIDs {
				if id == *scope.AuthenticatedUserID {
					matched = true
				}
			}
		}
		if !matched {
			result.Reason = orderenums.ErrCouponEligibility
			return result, nil
		}
	}
	email := strings.ToLower(strings.TrimSpace(scope.Email))
	if rules.RegisteredOnly && !scope.Authenticated || len(rules.AllowedEmails) > 0 && !couponContains(rules.AllowedEmails, email) || couponContains(rules.ExcludedEmails, email) {
		result.Reason = orderenums.ErrCouponEligibility
		return result, nil
	}
	if len(scope.Items) == 0 {
		if couponNeedsItems(rules) {
			result.Reason = orderenums.ErrCouponContext
			return result, nil
		}
		result.Subtotal = scope.Subtotal
	} else {
		for i, line := range scope.Items {
			if line == nil || line.ParentItemID != nil || line.Quantity < 1 || line.LineSubtotal < 0 {
				continue
			}
			if couponContains(rules.ExcludedProductIDs, line.ProductID) || couponContains(rules.ExcludedVariantIDs, line.VariantID) {
				continue
			}
			if len(rules.ProductIDs)+len(rules.VariantIDs) > 0 && !couponContains(rules.ProductIDs, line.ProductID) && !couponContains(rules.VariantIDs, line.VariantID) {
				continue
			}
			if line.LineSubtotal > math.MaxInt64-result.Subtotal || line.Quantity > math.MaxInt-result.Quantity {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			result.Subtotal += line.LineSubtotal
			result.Quantity += line.Quantity
			result.Eligible[i] = true
		}
		if len(result.Eligible) == 0 {
			result.Reason = orderenums.ErrCouponEligibility
			return result, nil
		}
	}
	if result.Quantity < rules.MinimumQuantity {
		result.Reason = orderenums.ErrCouponEligibility
		return result, nil
	}
	if reason := couponRuleCheckWithRate(e, result.Subtotal, now, scope.Rate); reason != "" {
		result.Reason = reason
		return result, nil
	}
	result.Discount = couponDiscountWithRate(e, result.Subtotal, scope.Rate)
	return result, nil
}

// resolveOrderCoupon 保持单券核销域：显式券优先；自动券只选择实际折扣最大的一张，同额按ID确定。
func (s *Service) resolveOrderCoupon(ctx context.Context, req *orderdto.CreateOrderReq, items []*ordermodel.OrderItemEntity, subtotal int64, userID *uint64, rate *big.Rat, automatic bool) (*couponAssessment, error) {
	code := normalizeCouponCode(req.CouponCode)
	var candidates []*ordermodel.CouponEntity
	if code != "" {
		var e *ordermodel.CouponEntity
		var err error
		if tx, _, ok := database.ActiveTx(ctx); ok {
			e, err = s.coupons.GetByCodeTx(ctx, tx, req.ProjectID, code)
		} else {
			e, err = s.coupons.GetByCode(ctx, req.ProjectID, code)
		}
		if err != nil {
			return nil, err
		}
		if e == nil {
			return nil, orderenums.Err(orderenums.ErrCouponNotFound)
		}
		candidates = append(candidates, e)
	}
	var best *couponAssessment
	scope := couponScope{Country: req.Shipping.Country, Province: req.Shipping.Province, SiteID: req.SourceSiteID, AuthenticatedUserID: req.AuthenticatedUserID, Items: items, Subtotal: subtotal, Email: req.CustomerEmail, Authenticated: req.AuthenticatedUserID != nil && *req.AuthenticatedUserID > 0, UserID: userID, Rate: rate}
	uid := uint64(0)
	if userID != nil {
		uid = *userID
	}
	now := time.Now()
	after := uint64(0)
	for {
		if code == "" {
			if !automatic {
				return nil, nil
			}
			var err error
			candidates, err = s.coupons.AutomaticCandidates(ctx, req.ProjectID, after, automaticCouponBatchSize, now)
			if err != nil {
				return nil, err
			}
		}
		if len(candidates) == 0 {
			break
		}
		ids := make([]uint64, 0, len(candidates))
		for _, e := range candidates {
			ids = append(ids, e.ID)
		}
		counts, err := s.coupons.RedemptionCountsForUser(ctx, req.ProjectID, ids, uid)
		if err != nil {
			return nil, err
		}
		for _, e := range candidates {
			candidate, err := assessCoupon(e, scope, now)
			if err != nil {
				return nil, err
			}
			if e.PerUserLimit > 0 && counts[e.ID] >= int64(e.PerUserLimit) {
				candidate.Reason = orderenums.ErrCouponUserLimit
			}
			if candidate.Reason != "" {
				if code != "" {
					return nil, orderenums.Err(candidate.Reason)
				}
				continue
			}
			candidate.Automatic = code == ""
			if candidate.Automatic && candidate.Discount <= 0 {
				continue
			}
			if best == nil || candidate.Discount > best.Discount || candidate.Discount == best.Discount && e.ID < best.Coupon.ID {
				best = candidate
			}
		}
		if code != "" || len(candidates) < automaticCouponBatchSize {
			break
		}
		after = candidates[len(candidates)-1].ID
	}
	return best, nil
}

// couponLineSnapshot 仅冻结安全的行资格与金额，规则名单只保留指纹。
type couponLineSnapshot struct {
	CouponID         uint64 `json:"couponId"`
	Code             string `json:"code,omitempty"`
	Automatic        bool   `json:"automatic"`
	EligibleSubtotal int64  `json:"eligibleSubtotal"`
	Quantity         int    `json:"quantity"`
	Discount         int64  `json:"discount"`
	RuleFingerprint  string `json:"ruleFingerprint"`
}

func allocateCouponDiscounts(items []*ordermodel.OrderItemEntity, assessment *couponAssessment, couponAmount int64) error {
	for _, line := range items {
		line.CouponDiscount = 0
		line.CouponSnapshot = json.RawMessage("{}")
		line.LineDiscount = 0
		line.LineTotal = line.LineSubtotal
	}
	if assessment != nil {
		selected := []*ordermodel.OrderItemEntity{}
		for i, line := range items {
			if assessment.Eligible[i] {
				selected = append(selected, line)
			}
		}
		allocateLineDiscounts(selected, assessment.Subtotal, couponAmount)
		for i, line := range items {
			if !assessment.Eligible[i] {
				continue
			}
			line.CouponDiscount = line.LineDiscount
			raw, err := json.Marshal(assessment.Rules)
			if err != nil {
				return err
			}
			digest := sha256.Sum256(raw)
			code := assessment.Coupon.Code
			if assessment.Automatic {
				code = ""
			}
			snapshot := couponLineSnapshot{assessment.Coupon.ID, code, assessment.Automatic, line.LineSubtotal, line.Quantity, line.CouponDiscount, hex.EncodeToString(digest[:])}
			line.CouponSnapshot, err = json.Marshal(snapshot)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Service) attachCouponNames(ctx context.Context, resp *orderdto.CouponResp) error {
	resp.ProductNames = map[string]string{}
	resp.VariantNames = map[string]string{}
	products := append(append([]string{}, resp.ProductIDs...), resp.ExcludedProductIDs...)
	variants := append(append([]string{}, resp.VariantIDs...), resp.ExcludedVariantIDs...)
	if reader, ok := s.product.(interface {
		ByIDs(context.Context, string, []string) (map[string]*productcontract.ProductBasic, error)
	}); ok && len(products) > 0 {
		rows, err := reader.ByIDs(ctx, resp.ProjectID, products)
		if err != nil {
			return err
		}
		for id, row := range rows {
			if row != nil {
				resp.ProductNames[id] = row.Name
			}
		}
	}
	if len(variants) > 0 && s.product != nil {
		rows, err := s.product.VariantSnapshots(ctx, variants, resp.ProjectID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			name := row.VariantLabel
			if name == "" {
				name = row.SKU
			}
			if name == "" {
				name = row.ProductName
			}
			resp.VariantNames[row.VariantID] = name
		}
	}
	return nil
}

func regionTokens(values []string) []string {
	out := []string{}
	for _, value := range values {
		for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
			if v := strings.TrimSpace(part); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}
