package loyaltyservice

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	loyaltydto "go_wp/internal/module/loyalty/dto"
	loyaltyenums "go_wp/internal/module/loyalty/enums"
	loyaltymodel "go_wp/internal/module/loyalty/model"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"gorm.io/gorm"
	"math/big"
	"strings"
	"time"
)

type ProjectPort = projectcontract.FeatureScopes
type Service struct {
	m        *loyaltymodel.Model
	orders   ordercontract.RewardOrderPort
	projects ProjectPort
	sites    projectcontract.SiteReader
}

func NewService(db *gorm.DB, orders ordercontract.RewardOrderPort, projects ProjectPort, sites projectcontract.SiteReader) *Service {
	return &Service{m: loyaltymodel.NewModel(db), orders: orders, projects: projects, sites: sites}
}

type Workspace struct {
	ProjectID, SiteID string
	Projects          []projectcontract.ProjectResp
	Sites             []projectcontract.SiteResp
	Policy            *loyaltymodel.Policy
	Account           *loyaltymodel.Account
	Entries           []loyaltymodel.Entry
	Redemptions       []loyaltymodel.Redemption
	RedemptionID      string
	UserID            uint64
}

func defaultPolicy(project, site string) *loyaltymodel.Policy {
	return &loyaltymodel.Policy{ProjectID: project, SiteID: site, Currency: "CNY", EarnPer100: 1, MaxOrderPoints: 10000, MaxBalance: 100000, ExpiryDays: 365, RedeemMin: 100, RedeemMax: 10000, CentsPerPoint: 1, CouponDays: 30}
}
func (s *Service) scope(ctx context.Context, project, site string) (string, string, error) {
	if project == "" || site == "" || !s.projects.Features(project, site).Has(projectcontract.FeatureLoyalty) {
		return "", "", loyaltyenums.Err(loyaltyenums.Unavailable)
	}
	row, err := s.sites.GetSite(ctx, project, site)
	if err != nil {
		return "", "", err
	}
	if row == nil || row.ProjectID != project || row.ID != site || row.Status != "active" {
		return "", "", loyaltyenums.Err(loyaltyenums.Invalid)
	}
	return project, site, nil
}
func (s *Service) Workspace(ctx context.Context, req *loyaltydto.ScopeReq, user uint64, admin bool) (*Workspace, error) {
	out := &Workspace{ProjectID: req.ProjectID, SiteID: req.SiteID, UserID: user, RedemptionID: uuid.NewString()}
	var err error
	if admin {
		if out.ProjectID != "" && !s.projects.Features(out.ProjectID, out.SiteID).Has(projectcontract.FeatureLoyalty) {
			return nil, loyaltyenums.Err(loyaltyenums.Unavailable)
		}
		out.Projects, err = s.projects.ListFeatureProjects(ctx, projectcontract.FeatureLoyalty)
		if err != nil {
			return nil, err
		}
		if out.ProjectID == "" && len(out.Projects) > 0 {
			out.ProjectID = out.Projects[0].ID
		}
		if out.ProjectID != "" {
			out.Sites, err = s.projects.ListFeatureSites(ctx, out.ProjectID, projectcontract.FeatureLoyalty)
			if err != nil {
				return nil, err
			}
		}
		if out.SiteID == "" && len(out.Sites) > 0 {
			out.SiteID = out.Sites[0].ID
		}
		if out.SiteID == "" {
			return out, nil
		}
	} else if user == 0 || out.ProjectID == "" || out.SiteID == "" {
		return nil, loyaltyenums.Err(loyaltyenums.Login)
	}
	project, site, err := s.scope(ctx, out.ProjectID, out.SiteID)
	if err != nil {
		return nil, err
	}
	err = s.m.Transaction(ctx, project, func(tx *gorm.DB) error {
		var e error
		out.Policy, e = s.m.PolicyTx(ctx, tx, project, site, false)
		return e
	})
	if err != nil {
		return nil, err
	}
	if out.Policy == nil {
		out.Policy = defaultPolicy(project, site)
	}
	out.Account, out.Entries, out.Redemptions, err = s.m.Read(ctx, project, site, user)
	return out, err
}
func (s *Service) SavePolicy(ctx context.Context, req *loyaltydto.PolicyReq) error {
	if req.ProjectID == "" || req.SiteID == "" {
		return loyaltyenums.Err(loyaltyenums.Invalid)
	}
	project, site, err := s.scope(ctx, req.ProjectID, req.SiteID)
	if err != nil {
		return err
	}
	if req.RedeemMin > req.RedeemMax || req.MaxOrderPoints > req.MaxBalance {
		return loyaltyenums.Err(loyaltyenums.Invalid)
	}
	return s.m.Transaction(ctx, project, func(tx *gorm.DB) error {
		old, err := s.m.PolicyTx(ctx, tx, project, site, true)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		row := defaultPolicy(project, site)
		if old != nil {
			row = old
			if row.Currency != strings.ToUpper(req.Currency) {
				return loyaltyenums.Err(loyaltyenums.Conflict)
			}
		}
		if req.Enabled && !row.Enabled {
			row.EnabledAt = &now
		}
		row.Enabled = req.Enabled
		row.Currency = strings.ToUpper(req.Currency)
		row.EarnPer100 = req.EarnPer100
		row.MaxOrderPoints = req.MaxOrderPoints
		row.MaxBalance = req.MaxBalance
		row.ExpiryDays = req.ExpiryDays
		row.RedeemMin = req.RedeemMin
		row.RedeemMax = req.RedeemMax
		row.CentsPerPoint = req.CentsPerPoint
		row.CouponDays = req.CouponDays
		row.UpdateTime = now
		if row.CreateTime.IsZero() {
			row.CreateTime = now
		}
		return s.m.SavePolicyTx(ctx, tx, row)
	})
}
func ratio(value, numerator, denominator int64) int64 {
	if value <= 0 || numerator <= 0 || denominator <= 0 {
		return 0
	}
	x := new(big.Int).Mul(big.NewInt(value), big.NewInt(numerator))
	x.Quo(x, big.NewInt(denominator))
	if !x.IsInt64() {
		return 1000000000
	}
	return x.Int64()
}
func (s *Service) entryTx(ctx context.Context, tx *gorm.DB, a *loyaltymodel.Account, kind, source string, delta int64, now time.Time) error {
	next := new(big.Int).Add(big.NewInt(a.Balance), big.NewInt(delta))
	if !next.IsInt64() {
		return loyaltyenums.Err(loyaltyenums.Conflict)
	}
	a.Balance = next.Int64()
	a.UpdateTime = now
	if err := s.m.CreateEntryTx(ctx, tx, &loyaltymodel.Entry{ProjectID: a.ProjectID, SiteID: a.SiteID, UserID: a.UserID, Kind: kind, SourceID: source, Delta: delta, BalanceAfter: a.Balance, CreateTime: now, UpdateTime: now}); err != nil {
		return err
	}
	return s.m.ReplaceAccountTx(ctx, tx, a)
}
func (s *Service) expireTx(ctx context.Context, tx *gorm.DB, a *loyaltymodel.Account, lots []loyaltymodel.Lot, now time.Time) error {
	for i := range lots {
		lot := &lots[i]
		remain := lot.Granted - lot.DebtOffset - lot.Reversed - lot.Spent - lot.Expired
		if remain > 0 && !now.Before(lot.ExpiresAt) {
			lot.Expired += remain
			lot.UpdateTime = now
			if err := s.m.ReplaceLotTx(ctx, tx, lot); err != nil {
				return err
			}
			if err := s.entryTx(ctx, tx, a, "expire", lot.ID, -remain, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// ApplyOrder 用订单原币净商品基数奖励；退款按累计已退/原实付比例取整，取消/全退撤销全部奖励。
func (s *Service) ApplyOrder(ctx context.Context, f ordercontract.BenefitOrderFact) error {
	if !projectcontract.FeatureSet(f.ConsumerMask).Has(projectcontract.FeatureLoyalty) || f.AuthenticatedUserID == 0 || f.SourceSiteID == "" || f.PaidAt == nil {
		return nil
	}
	if !s.projects.Features(f.ProjectID, f.SourceSiteID).Has(projectcontract.FeatureLoyalty) {
		return loyaltyenums.Err(loyaltyenums.Unavailable)
	}
	return s.m.Transaction(ctx, f.ProjectID, func(tx *gorm.DB) error { return s.applyOrderTx(ctx, tx, f) })
}
func (s *Service) applyOrderTx(ctx context.Context, tx *gorm.DB, f ordercontract.BenefitOrderFact) error {

	if !projectcontract.FeatureSet(f.ConsumerMask).Has(projectcontract.FeatureLoyalty) || f.AuthenticatedUserID == 0 || f.SourceSiteID == "" || f.PaidAt == nil {
		return nil
	}

	p, err := s.m.PolicyTx(ctx, tx, f.ProjectID, f.SourceSiteID, true)
	if err != nil {
		return err
	}
	a, err := s.m.LockAccountTx(ctx, tx, f.ProjectID, f.SourceSiteID, f.AuthenticatedUserID)
	if err != nil {
		return err
	}
	lots, err := s.m.LotsTx(ctx, tx, f.ProjectID, f.SourceSiteID, f.AuthenticatedUserID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := s.expireTx(ctx, tx, a, lots, now); err != nil {
		return err
	}
	var lot *loyaltymodel.Lot
	for i := range lots {
		if lots[i].OrderID == f.OrderID {
			lot = &lots[i]
			break
		}
	}
	if lot == nil {
		if p == nil || !p.Enabled || p.EnabledAt == nil || f.PaidAt.Before(*p.EnabledAt) || f.Currency != p.Currency || f.Basis <= 0 || f.Total <= 0 {
			return nil
		}
		grant := min(ratio(f.Basis, p.EarnPer100, 100), p.MaxOrderPoints, max(int64(0), p.MaxBalance-a.Balance))
		lot = &loyaltymodel.Lot{ID: uuid.NewString(), ProjectID: f.ProjectID, SiteID: f.SourceSiteID, UserID: f.AuthenticatedUserID, OrderID: f.OrderID, Currency: f.Currency, OriginalBasis: f.Basis, OriginalTotal: f.Total, Granted: grant, DebtOffset: min(grant, max(int64(0), -a.Balance)), ExpiresAt: f.PaidAt.AddDate(0, 0, p.ExpiryDays), CreateTime: now, UpdateTime: now}
		if err := s.m.CreateLotTx(ctx, tx, lot); err != nil {
			return err
		}
		if err := s.entryTx(ctx, tx, a, "earn", fmt.Sprint(f.OrderID), grant, now); err != nil {
			return err
		}
	}
	if f.Revision <= lot.FactRevision {
		return nil
	}
	reversed := ratio(lot.Granted, min(f.Refunded, lot.OriginalTotal), lot.OriginalTotal)
	if f.Status == "cancelled" || f.Status == "refunded" || f.Status == "failed" {
		reversed = lot.Granted
	}
	reversed = min(reversed, lot.Granted-lot.Expired)
	delta := max(int64(0), reversed-lot.Reversed)
	lot.Reversed += delta
	lot.FactRevision = f.Revision
	lot.UpdateTime = now
	if err := s.m.ReplaceLotTx(ctx, tx, lot); err != nil {
		return err
	}
	if delta > 0 {
		if err := s.entryTx(ctx, tx, a, "refund", fmt.Sprintf("%d:%d", f.OrderID, f.Revision), -delta, now); err != nil {
			return err
		}
	}
	return s.expireTx(ctx, tx, a, []loyaltymodel.Lot{*lot}, now)
}

func (s *Service) SyncPending(ctx context.Context, project string) error {
	if !s.projects.Features(project, "").Has(projectcontract.FeatureLoyalty) {
		return nil
	}
	facts, err := s.orders.PendingBenefitFacts(ctx, project, ordercontract.BenefitLoyalty, 100)
	if err != nil {
		return err
	}
	if len(facts) == 0 {
		return nil
	}
	versions := make([]ordercontract.BenefitRevision, 0, len(facts))
	for _, f := range facts {
		if err := s.ApplyOrder(ctx, f); err != nil {
			return err
		}
		versions = append(versions, ordercontract.BenefitRevision{OrderID: f.OrderID, Revision: f.Revision})
	}
	return s.orders.ConfirmBenefitFacts(ctx, project, ordercontract.BenefitLoyalty, versions)
}
func (s *Service) Redeem(ctx context.Context, project, site string, user uint64, req *loyaltydto.RedeemReq) error {
	if user == 0 || project == "" || site == "" {
		return loyaltyenums.Err(loyaltyenums.Login)
	}
	if _, err := uuid.Parse(req.ID); err != nil {
		return loyaltyenums.Err(loyaltyenums.Invalid)
	}
	if _, _, err := s.scope(ctx, project, site); err != nil {
		return err
	}
	return s.m.Transaction(ctx, project, func(tx *gorm.DB) error {
		p, err := s.m.PolicyTx(ctx, tx, project, site, true)
		if err != nil {
			return err
		}
		a, err := s.m.LockAccountTx(ctx, tx, project, site, user)
		if err != nil {
			return err
		}
		old, err := s.m.RedemptionTx(ctx, tx, req.ID)
		if err != nil {
			return err
		}
		if old != nil {
			if old.ProjectID == project && old.SiteID == site && old.UserID == user && old.Points == req.Points {
				return nil
			}
			return loyaltyenums.Err(loyaltyenums.Conflict)
		}
		if p == nil || !p.Enabled || req.Points < p.RedeemMin || req.Points > p.RedeemMax {
			return loyaltyenums.Err(loyaltyenums.Unavailable)
		}
		lots, err := s.m.LotsTx(ctx, tx, project, site, user)
		if err != nil {
			return err
		}
		ids := make([]uint64, len(lots))
		for i := range lots {
			ids[i] = lots[i].OrderID
		}
		facts, err := s.orders.LockBenefitFactsTx(ctx, tx, project, ids)
		if err != nil {
			return err
		}
		if len(facts) != len(ids) {
			return loyaltyenums.Err(loyaltyenums.Conflict)
		}
		for _, fact := range facts {
			if fact.SourceSiteID != site || fact.AuthenticatedUserID != user {
				return loyaltyenums.Err(loyaltyenums.Conflict)
			}
			if err := s.applyOrderTx(ctx, tx, fact); err != nil {
				return err
			}
		}
		a, err = s.m.LockAccountTx(ctx, tx, project, site, user)
		if err != nil {
			return err
		}
		lots, err = s.m.LotsTx(ctx, tx, project, site, user)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := s.expireTx(ctx, tx, a, lots, now); err != nil {
			return err
		}
		if a.Balance < req.Points {
			return loyaltyenums.Err(loyaltyenums.Unavailable)
		}
		remaining := req.Points
		for i := range lots {
			lot := &lots[i]
			available := max(int64(0), lot.Granted-lot.DebtOffset-lot.Reversed-lot.Spent-lot.Expired)
			take := min(remaining, available)
			if take == 0 {
				continue
			}
			lot.Spent += take
			lot.UpdateTime = now
			if err := s.m.ReplaceLotTx(ctx, tx, lot); err != nil {
				return err
			}
			remaining -= take
			if remaining == 0 {
				break
			}
		}
		if remaining != 0 {
			return loyaltyenums.Err(loyaltyenums.Conflict)
		}
		amount := req.Points * p.CentsPerPoint
		expires := now.AddDate(0, 0, p.CouponDays)
		coupon, err := s.orders.IssueCustomerRewardCouponTx(ctx, tx, &ordercontract.CustomerRewardCouponReq{ProjectID: project, SiteID: site, AuthenticatedUserID: user, Code: "POINTS-" + strings.ToUpper(strings.ReplaceAll(req.ID, "-", "")), Amount: amount, ExpiresAt: expires})
		if err != nil {
			return err
		}
		if coupon == nil {
			return loyaltyenums.Err(loyaltyenums.Conflict)
		}
		if err := s.m.CreateRedemptionTx(ctx, tx, &loyaltymodel.Redemption{ID: req.ID, ProjectID: project, SiteID: site, UserID: user, Points: req.Points, Amount: amount, CouponID: coupon.ID, CouponCode: coupon.Code, ExpiresAt: coupon.ExpiresAt, CreateTime: now, UpdateTime: now}); err != nil {
			return err
		}
		return s.entryTx(ctx, tx, a, "redeem", req.ID, -req.Points, now)
	})
}

// ExpireDue 独立消费到期批次，不依赖订单是否发生新的版本变化。
func (s *Service) ExpireDue(ctx context.Context, project string) error {
	now := time.Now().UTC()
	sites := s.projects.FeatureSites(project, projectcontract.FeatureLoyalty)
	if len(sites) == 0 {
		return nil
	}
	accounts, err := s.m.DueAccounts(ctx, project, sites, now, 100)
	if err != nil {
		return err
	}
	for _, row := range accounts {
		if !s.projects.Features(project, row.SiteID).Has(projectcontract.FeatureLoyalty) {
			continue
		}
		if err := s.m.Transaction(ctx, project, func(tx *gorm.DB) error {
			account, err := s.m.LockAccountTx(ctx, tx, project, row.SiteID, row.UserID)
			if err != nil {
				return err
			}
			lots, err := s.m.LotsTx(ctx, tx, project, row.SiteID, row.UserID)
			if err != nil {
				return err
			}
			return s.expireTx(ctx, tx, account, lots, now)
		}); err != nil {
			return err
		}
	}
	return nil
}
