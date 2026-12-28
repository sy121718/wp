package affiliateservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/google/uuid"
	affiliatedto "go_wp/internal/module/affiliate/dto"
	affiliateenums "go_wp/internal/module/affiliate/enums"
	affiliatemodel "go_wp/internal/module/affiliate/model"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/web/actor"
	"gorm.io/gorm"
	"math/big"
	"strings"
	"time"
)

type ProjectPort = projectcontract.FeatureScopes
type Service struct {
	m        *affiliatemodel.Model
	orders   ordercontract.BenefitConsumerPort
	projects ProjectPort
	sites    projectcontract.SiteReader
}

func NewService(db *gorm.DB, orders ordercontract.BenefitConsumerPort, projects ProjectPort, sites projectcontract.SiteReader) *Service {
	return &Service{m: affiliatemodel.NewModel(db), orders: orders, projects: projects, sites: sites}
}

type CommissionFact struct {
	affiliatemodel.Commission
	Payable   int64
	Confirmed bool
}
type SettlementBalance struct {
	affiliatemodel.Balance
	RequestID string
	CanSettle bool
}
type Workspace struct {
	ProjectID, SiteID string
	Projects          []projectcontract.ProjectResp
	Sites             []projectcontract.SiteResp
	Program           *affiliatemodel.Program
	Members           []affiliatemodel.Member
	Commissions       []CommissionFact
	Settlements       []affiliatemodel.Settlement
	Events            []affiliatemodel.CommissionEvent
	RequestID         string
	UserID            uint64
	Balances          []SettlementBalance
}

func (s *Service) validateScope(ctx context.Context, project, site string) error {
	if project == "" || site == "" {
		return affiliateenums.Err(affiliateenums.Invalid)
	}
	if !s.projects.Features(project, site).Has(projectcontract.FeatureAffiliate) {
		return affiliateenums.Err(affiliateenums.Unavailable)
	}
	row, err := s.sites.GetSite(ctx, project, site)
	if err != nil {
		return err
	}
	if row == nil || row.ProjectID != project || row.ID != site || row.Status != "active" {
		return affiliateenums.Err(affiliateenums.Invalid)
	}
	return nil
}
func (s *Service) Workspace(ctx context.Context, req *affiliatedto.ScopeReq, user uint64, admin bool) (*Workspace, error) {
	out := &Workspace{ProjectID: req.ProjectID, SiteID: req.SiteID, UserID: user, RequestID: uuid.NewString()}
	var err error
	if admin {
		if out.ProjectID != "" && !s.projects.Features(out.ProjectID, out.SiteID).Has(projectcontract.FeatureAffiliate) {
			return nil, affiliateenums.Err(affiliateenums.Unavailable)
		}
		out.Projects, err = s.projects.ListFeatureProjects(ctx, projectcontract.FeatureAffiliate)
		if err != nil {
			return nil, err
		}
		if out.ProjectID == "" && len(out.Projects) > 0 {
			out.ProjectID = out.Projects[0].ID
		}
		if out.ProjectID != "" {
			out.Sites, err = s.projects.ListFeatureSites(ctx, out.ProjectID, projectcontract.FeatureAffiliate)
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
	} else if user == 0 {
		return nil, affiliateenums.Err(affiliateenums.Login)
	}
	if err := s.validateScope(ctx, out.ProjectID, out.SiteID); err != nil {
		return nil, err
	}
	err = s.m.Transaction(ctx, out.ProjectID, func(tx *gorm.DB) error {
		var e error
		out.Program, e = s.m.ProgramTx(ctx, tx, out.ProjectID, out.SiteID, false)
		if e != nil {
			return e
		}
		if out.Program == nil {
			out.Program = &affiliatemodel.Program{ProjectID: out.ProjectID, SiteID: out.SiteID, RateBP: 500, HoldDays: 30, WindowDays: 30}
		}
		var rows []affiliatemodel.Commission
		out.Members, rows, out.Settlements, e = s.m.ReadTx(ctx, tx, out.ProjectID, out.SiteID, user)
		if e != nil {
			return e
		}
		now := time.Now().UTC()
		ids := make([]string, len(rows))
		for i, row := range rows {
			confirmed := !now.Before(row.MatureAt)
			payable := int64(0)
			if confirmed {
				payable = row.Amount - row.Settled
			}
			out.Commissions = append(out.Commissions, CommissionFact{Commission: row, Confirmed: confirmed, Payable: payable})
			ids[i] = row.ID
		}
		balances, e := s.m.BalancesTx(ctx, tx, out.ProjectID, out.SiteID, user, now)
		if e != nil {
			return e
		}
		for _, balance := range balances {
			out.Balances = append(out.Balances, SettlementBalance{Balance: balance, RequestID: uuid.NewString(), CanSettle: balance.Payable > 0})
		}
		out.Events, e = s.m.EventsTx(ctx, tx, out.ProjectID, out.SiteID, ids)
		return e
	})
	return out, err
}
func (s *Service) SaveProgram(ctx context.Context, req *affiliatedto.ProgramReq) error {
	if err := s.validateScope(ctx, req.ProjectID, req.SiteID); err != nil {
		return err
	}
	return s.m.Transaction(ctx, req.ProjectID, func(tx *gorm.DB) error {
		old, err := s.m.ProgramTx(ctx, tx, req.ProjectID, req.SiteID, true)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if old == nil {
			old = &affiliatemodel.Program{ProjectID: req.ProjectID, SiteID: req.SiteID, CreateTime: now}
		}
		if req.Enabled && !old.Enabled {
			old.EnabledAt = &now
		}
		old.Enabled = req.Enabled
		old.RateBP = req.RateBP
		old.HoldDays = req.HoldDays
		old.WindowDays = req.WindowDays
		old.UpdateTime = now
		return s.m.SaveProgramTx(ctx, tx, old)
	})
}
func (s *Service) Join(ctx context.Context, project, site string, user uint64) error {
	if user == 0 {
		return affiliateenums.Err(affiliateenums.Login)
	}
	if err := s.validateScope(ctx, project, site); err != nil {
		return err
	}
	return s.m.Transaction(ctx, project, func(tx *gorm.DB) error {
		p, err := s.m.ProgramTx(ctx, tx, project, site, true)
		if err != nil {
			return err
		}
		if p == nil || !p.Enabled {
			return affiliateenums.Err(affiliateenums.Unavailable)
		}
		old, err := s.m.MemberTx(ctx, tx, project, site, "", "", user, true)
		if err != nil || old != nil {
			return err
		}
		now := time.Now().UTC()
		return s.m.CreateMemberTx(ctx, tx, &affiliatemodel.Member{ID: uuid.NewString(), ProjectID: project, SiteID: site, UserID: user, Code: strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")), Status: "pending", CreateTime: now, UpdateTime: now})
	})
}
func (s *Service) SetMember(ctx context.Context, req *affiliatedto.MemberReq) error {
	if err := s.validateScope(ctx, req.ProjectID, req.SiteID); err != nil {
		return err
	}
	return s.m.Transaction(ctx, req.ProjectID, func(tx *gorm.DB) error {
		row, err := s.m.MemberTx(ctx, tx, req.ProjectID, req.SiteID, req.ID, "", 0, true)
		if err != nil {
			return err
		}
		if row == nil {
			return affiliateenums.Err(affiliateenums.Invalid)
		}
		now := time.Now().UTC()
		row.Status = req.Status
		row.UpdateTime = now
		if row.Status == "approved" && row.ApprovedAt == nil {
			row.ApprovedAt = &now
		}
		return s.m.UpdateMemberTx(ctx, tx, row)
	})
}
func actorHash(actor string) string {
	sum := sha256.Sum256([]byte("benefit-actor:" + actor))
	return hex.EncodeToString(sum[:])
}
func (s *Service) Track(ctx context.Context, project, site, actor, code string, user uint64) (*affiliatemodel.Attribution, error) {
	if actor == "" {
		return nil, affiliateenums.Err(affiliateenums.Login)
	}
	if err := s.validateScope(ctx, project, site); err != nil {
		return nil, err
	}
	var result *affiliatemodel.Attribution
	err := s.m.Transaction(ctx, project, func(tx *gorm.DB) error {
		p, err := s.m.ProgramTx(ctx, tx, project, site, true)
		if err != nil {
			return err
		}
		if p == nil || !p.Enabled {
			return affiliateenums.Err(affiliateenums.Unavailable)
		}
		member, err := s.m.MemberTx(ctx, tx, project, site, "", strings.ToUpper(strings.TrimSpace(code)), 0, false)
		if err != nil {
			return err
		}
		if member == nil || member.Status != "approved" || member.UserID == user {
			return affiliateenums.Err(affiliateenums.Unavailable)
		}
		hash := actorHash(actor)
		head, err := s.m.LockVisitorTx(ctx, tx, project, site, hash)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if head.AttributionID != nil {
			old, err := s.m.AttributionTx(ctx, tx, project, site, *head.AttributionID)
			if err != nil {
				return err
			}
			if old != nil && now.Before(old.ExpiresAt) {
				result = old
				return nil
			}
		}
		result = &affiliatemodel.Attribution{ID: uuid.NewString(), ProjectID: project, SiteID: site, AffiliateID: member.ID, ActorHash: hash, ExpiresAt: now.AddDate(0, 0, p.WindowDays), CreateTime: now, UpdateTime: now}
		if err := s.m.CreateAttributionTx(ctx, tx, result); err != nil {
			return err
		}
		head.AttributionID = &result.ID
		head.UpdateTime = now
		return s.m.UpdateVisitorTx(ctx, tx, head)
	})
	return result, err
}
func commission(value, numerator, denominator int64) int64 {
	if value <= 0 || numerator <= 0 || denominator <= 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(value), big.NewInt(numerator))
	n.Quo(n, big.NewInt(denominator))
	if !n.IsInt64() {
		return 0
	}
	return n.Int64()
}
func (s *Service) ApplyOrder(ctx context.Context, f ordercontract.BenefitOrderFact) error {
	if !projectcontract.FeatureSet(f.ConsumerMask).Has(projectcontract.FeatureAffiliate) || f.AuthenticatedUserID == 0 || f.SourceSiteID == "" || f.PaidAt == nil || f.AcquisitionID == "" {
		return nil
	}
	if _, err := uuid.Parse(f.AcquisitionID); err != nil {
		return nil
	}
	if !s.projects.Features(f.ProjectID, f.SourceSiteID).Has(projectcontract.FeatureAffiliate) {
		return affiliateenums.Err(affiliateenums.Unavailable)
	}
	return s.m.Transaction(ctx, f.ProjectID, func(tx *gorm.DB) error { return s.applyOrderTx(ctx, tx, f) })
}
func (s *Service) applyOrderTx(ctx context.Context, tx *gorm.DB, f ordercontract.BenefitOrderFact) error {

	if !projectcontract.FeatureSet(f.ConsumerMask).Has(projectcontract.FeatureAffiliate) || f.AuthenticatedUserID == 0 || f.SourceSiteID == "" || f.PaidAt == nil || f.AcquisitionID == "" {
		return nil
	}
	if _, err := uuid.Parse(f.AcquisitionID); err != nil {
		return nil
	}

	p, err := s.m.ProgramTx(ctx, tx, f.ProjectID, f.SourceSiteID, true)
	if err != nil {
		return err
	}
	visit, err := s.m.AttributionTx(ctx, tx, f.ProjectID, f.SourceSiteID, f.AcquisitionID)
	if err != nil {
		return err
	}
	if visit == nil || visit.ActorHash != f.ActorHash || visit.CreateTime.After(f.CreateTime) || !f.CreateTime.Before(visit.ExpiresAt) {
		return nil
	}
	member, err := s.m.MemberTx(ctx, tx, f.ProjectID, f.SourceSiteID, visit.AffiliateID, "", 0, true)
	if err != nil {
		return err
	}
	if member == nil || member.UserID == f.AuthenticatedUserID {
		return nil
	}
	row, err := s.m.CommissionTx(ctx, tx, f.ProjectID, f.SourceSiteID, f.OrderID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if row == nil {
		if p == nil || !p.Enabled || p.EnabledAt == nil || f.PaidAt.Before(*p.EnabledAt) || member.ApprovedAt == nil || f.CreateTime.Before(*member.ApprovedAt) || f.Total <= 0 {
			return nil
		}
		row = &affiliatemodel.Commission{ID: uuid.NewString(), ProjectID: f.ProjectID, SiteID: f.SourceSiteID, AffiliateID: member.ID, OrderID: f.OrderID, OrderNo: f.OrderNo, Currency: f.Currency, OriginalTotal: f.Total, Basis: f.Basis, RateBP: p.RateBP, Gross: commission(f.Basis, int64(p.RateBP), 10000), MatureAt: f.PaidAt.AddDate(0, 0, p.HoldDays), CreateTime: now, UpdateTime: now}
		if err := s.m.CreateCommissionTx(ctx, tx, row); err != nil {
			return err
		}
	}
	if f.Revision <= row.FactRevision {
		return nil
	}
	before := row.Amount
	row.Amount = commission(row.Gross, max(int64(0), row.OriginalTotal-f.Refunded), row.OriginalTotal)
	if f.Status == "cancelled" || f.Status == "refunded" || f.Status == "failed" {
		row.Amount = 0
	}
	row.FactRevision = f.Revision
	row.UpdateTime = now
	if err := s.m.ReplaceCommissionTx(ctx, tx, row); err != nil {
		return err
	}
	return s.m.CreateEventTx(ctx, tx, &affiliatemodel.CommissionEvent{ID: uuid.NewString(), ProjectID: f.ProjectID, SiteID: f.SourceSiteID, CommissionID: row.ID, OrderID: f.OrderID, Revision: f.Revision, AmountBefore: before, AmountAfter: row.Amount, Reason: f.Status, CreateTime: now, UpdateTime: now})
}

func (s *Service) SyncPending(ctx context.Context, project string) error {
	if !s.projects.Features(project, "").Has(projectcontract.FeatureAffiliate) {
		return nil
	}
	facts, err := s.orders.PendingBenefitFacts(ctx, project, ordercontract.BenefitAffiliate, 100)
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
	return s.orders.ConfirmBenefitFacts(ctx, project, ordercontract.BenefitAffiliate, versions)
}

// Settle 只登记双方确认的对账记录，不调用付款端口；以后退款的负余额留给后续结算抵扣。
func (s *Service) Settle(ctx context.Context, req *affiliatedto.SettlementReq) error {
	operator := actor.From(ctx).ID
	if !req.Confirmed || operator <= 0 {
		return affiliateenums.Err(affiliateenums.Invalid)
	}
	if err := s.validateScope(ctx, req.ProjectID, req.SiteID); err != nil {
		return err
	}
	if _, err := uuid.Parse(req.ID); err != nil {
		return affiliateenums.Err(affiliateenums.Invalid)
	}
	return s.m.Transaction(ctx, req.ProjectID, func(tx *gorm.DB) error {
		if _, err := s.m.ProgramTx(ctx, tx, req.ProjectID, req.SiteID, true); err != nil {
			return err
		}
		member, err := s.m.MemberTx(ctx, tx, req.ProjectID, req.SiteID, req.AffiliateID, "", 0, true)
		if err != nil {
			return err
		}
		if member == nil {
			return affiliateenums.Err(affiliateenums.Unavailable)
		}
		old, err := s.m.SettlementTx(ctx, tx, req.ProjectID, req.ID)
		if err != nil {
			return err
		}
		if old != nil {
			if old.SiteID == req.SiteID && old.AffiliateID == req.AffiliateID && old.Currency == req.Currency && old.Reference == strings.TrimSpace(req.Reference) {
				return nil
			}
			return affiliateenums.Err(affiliateenums.Conflict)
		}
		if member.Status != "approved" {
			return affiliateenums.Err(affiliateenums.Unavailable)
		}
		now := time.Now().UTC()
		sources, err := s.m.LockCommissionOrdersTx(ctx, tx, req.ProjectID, req.SiteID, member.ID, req.Currency, now)
		if err != nil {
			return err
		}
		facts, err := s.orders.LockBenefitFactsTx(ctx, tx, req.ProjectID, sources)
		if err != nil {
			return err
		}
		if len(facts) != len(sources) {
			return affiliateenums.Err(affiliateenums.Conflict)
		}
		for _, fact := range facts {
			if fact.SourceSiteID != req.SiteID {
				return affiliateenums.Err(affiliateenums.Conflict)
			}
			if err := s.applyOrderTx(ctx, tx, fact); err != nil {
				return err
			}
		}
		rows, err := s.m.LockPayableTx(ctx, tx, req.ProjectID, req.SiteID, member.ID, req.Currency, now)
		if err != nil {
			return err
		}
		total := new(big.Int)
		amount := int64(0)
		items := make([]affiliatemodel.SettlementItem, 0, len(rows))
		for i := range rows {
			row := &rows[i]
			delta := row.Amount - row.Settled
			total.Add(total, big.NewInt(delta))
			items = append(items, affiliatemodel.SettlementItem{ID: uuid.NewString(), ProjectID: req.ProjectID, SiteID: req.SiteID, SettlementID: req.ID, CommissionID: row.ID, Amount: delta, CreateTime: now, UpdateTime: now})
			row.Settled = row.Amount
			row.UpdateTime = now
		}
		if !total.IsInt64() {
			return affiliateenums.Err(affiliateenums.Invalid)
		}
		amount = total.Int64()
		if amount <= 0 {
			return affiliateenums.Err(affiliateenums.Unavailable)
		}
		if err := s.m.CreateSettlementTx(ctx, tx, &affiliatemodel.Settlement{ID: req.ID, ProjectID: req.ProjectID, SiteID: req.SiteID, AffiliateID: member.ID, Currency: req.Currency, Amount: amount, Reference: strings.TrimSpace(req.Reference), OperatorID: uint64(operator), CreateTime: now, UpdateTime: now}, items); err != nil {
			return err
		}
		for i := range rows {
			if err := s.m.ReplaceCommissionTx(ctx, tx, &rows[i]); err != nil {
				return err
			}
		}
		return nil
	})
}
