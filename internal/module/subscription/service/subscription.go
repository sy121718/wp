package subscriptionservice

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	dto "go_wp/internal/module/subscription/dto"
	enums "go_wp/internal/module/subscription/enums"
	model "go_wp/internal/module/subscription/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils/money"
	"gorm.io/gorm"
	"strings"
	"time"
)

type ProjectPort = projectcontract.FeatureScopes

type Service struct {
	products productcontract.VariantSnapshotPort
	payments paymentcontract.ManualPaymentReader
	db       *gorm.DB
	model    *model.Model
	orders   ordercontract.LifecycleOrderPort
	sites    projectcontract.SiteReader
	projects ProjectPort
}

func NewService(db *gorm.DB, orders ordercontract.LifecycleOrderPort, sites projectcontract.SiteReader, projects ProjectPort, payments paymentcontract.ManualPaymentReader, products productcontract.VariantSnapshotPort) *Service {
	return &Service{db: db, model: model.NewModel(db), orders: orders, sites: sites, projects: projects, payments: payments, products: products}
}

type ContractActions struct{ CanPause, CanResume, CanCancel, CanRetry bool }

type View struct {
	PeriodPayments    map[string]*paymentcontract.ManualPaymentInstructions
	PlanSources       map[string][]ordercontract.LifecycleSourceItem
	Actions           map[string]ContractActions
	Sources           []ordercontract.LifecycleSourceItem
	Projects          []projectcontract.ProjectResp
	Sites             []projectcontract.SiteResp
	ProjectID, SiteID string
	Plans             []model.Plan
	Contracts         []model.Contract
	Periods           []model.Period
	EnrollmentID      string
}

func (s *Service) site(ctx context.Context, project, site string, buying bool) error {
	if project == "" || site == "" || !s.projects.Features(project, site).Has(projectcontract.FeatureSubscription) {
		return enums.Err(enums.ErrScope)
	}
	v, err := s.sites.GetSite(ctx, project, site)
	if err != nil {
		return err
	}
	if v == nil || v.ID != site || v.Status != "active" || v.ProjectID != project {
		return enums.Err(enums.ErrScope)
	}
	if buying {
		var settings struct {
			SalesMode string `json:"salesMode"`
		}
		if len(v.Settings) > 0 {
			if err := json.Unmarshal(v.Settings, &settings); err != nil {
				return err
			}
		}
		if settings.SalesMode == "showcase" {
			return enums.Err(enums.ErrScope)
		}
	}
	return nil
}
func (s *Service) Admin(ctx context.Context, r *dto.ListReq) (*View, error) {
	if r.ProjectID != "" && !s.projects.Features(r.ProjectID, r.SiteID).Has(projectcontract.FeatureSubscription) {
		return nil, enums.Err(enums.ErrScope)
	}
	projects, err := s.projects.ListFeatureProjects(ctx, projectcontract.FeatureSubscription)
	if err != nil {
		return nil, err
	}
	project := projectcontract.PickSelected(r.ProjectID, projects)
	v := &View{ProjectID: project, Projects: projects}
	if project == "" {
		return v, nil
	}
	sites, err := s.projects.ListFeatureSites(ctx, project, projectcontract.FeatureSubscription)
	if err != nil {
		return nil, err
	}
	site := r.SiteID
	if site == "" && len(sites) > 0 {
		site = sites[0].ID
	}
	found := site == ""
	for _, row := range sites {
		if row.ID == site {
			found = true
		}
	}
	if !found {
		return nil, enums.Err(enums.ErrScope)
	}
	v.SiteID, v.Sites = site, sites
	if site == "" {
		return v, nil
	}
	err = rls.InProjectScope(ctx, s.db, project, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		var err error
		v.Plans, err = s.model.Plans(ctx, project, site)
		if err != nil {
			return err
		}
		v.Contracts, err = s.model.Contracts(ctx, project, site, 0)
		return err
	})
	return v, err
}

// Plan 在授权工程和站点内读取单个订阅计划，保存时仍锁定并重验版本。
func (s *Service) Plan(ctx context.Context, r *dto.PlanQueryReq) (*model.Plan, error) {
	if err := s.site(ctx, r.ProjectID, r.SiteID, true); err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, r.ProjectID, func(tx *gorm.DB) (*model.Plan, error) {
		plan, err := s.model.Plan(tx.Statement.Context, r.ProjectID, r.SiteID, r.ID)
		if err != nil {
			return nil, err
		}
		if plan == nil {
			return nil, enums.Err(enums.ErrMissing)
		}
		return plan, nil
	})
}
func (s *Service) SavePlan(ctx context.Context, r *dto.PlanSaveReq) error {
	if err := s.site(ctx, r.ProjectID, r.SiteID, true); err != nil {
		return err
	}
	if r.IntervalCount < 1 || r.IntervalCount > 36 || !validUnit(r.IntervalUnit) || strings.TrimSpace(r.Name) == "" {
		return enums.Err(enums.ErrConsent)
	}
	variants, err := s.products.VariantSnapshots(ctx, []string{r.VariantID}, r.ProjectID)
	if err != nil {
		return err
	}
	if len(variants) != 1 || variants[0].VariantID != r.VariantID || variants[0].ProjectID != r.ProjectID || r.Enabled && (!variants[0].Enabled || !variants[0].Published) {
		return enums.Err(enums.ErrMissing)
	}
	if r.Enabled {
		banks, err := s.payments.BankTransferInstructions(ctx, &paymentcontract.AvailableQuery{ProjectID: r.ProjectID})
		if err != nil {
			return err
		}
		if len(banks) == 0 {
			return enums.Err(enums.ErrPayment)
		}
	}
	return rls.InProjectScope(ctx, s.db, r.ProjectID, func(tx *gorm.DB) error {
		now := time.Now().UTC()
		if r.ID == "" {
			return s.model.CreatePlanTx(tx, &model.Plan{ID: uuid.NewString(), ProjectID: r.ProjectID, SiteID: r.SiteID, Name: strings.TrimSpace(r.Name), VariantID: r.VariantID, IntervalUnit: r.IntervalUnit, IntervalCount: r.IntervalCount, Enabled: r.Enabled, Version: 1, CreateTime: now, UpdateTime: now})
		}
		p, err := s.model.PlanTx(tx, r.ProjectID, r.ID)
		if err != nil {
			return err
		}
		if p == nil || p.SiteID != r.SiteID {
			return enums.Err(enums.ErrMissing)
		}
		if p.Version != r.Version {
			return enums.Err(enums.ErrChanged)
		}
		p.Name, p.VariantID, p.IntervalUnit, p.IntervalCount, p.Enabled = strings.TrimSpace(r.Name), r.VariantID, r.IntervalUnit, r.IntervalCount, r.Enabled
		p.Version++
		p.UpdateTime = now
		return s.model.ReplacePlanTx(tx, p)
	})
}
func validUnit(unit string) bool { return unit == "day" || unit == "week" || unit == "month" }

// NextCycle按原始月日锚点截到月末，二月结束不使三月永久偏移到28日。
func NextCycle(at time.Time, unit string, count, anchor int) time.Time {
	if unit == "day" {
		return at.AddDate(0, 0, count)
	}
	if unit == "week" {
		return at.AddDate(0, 0, 7*count)
	}
	first := time.Date(at.Year(), at.Month()+time.Month(count), 1, at.Hour(), at.Minute(), at.Second(), at.Nanosecond(), time.UTC)
	day := anchor
	last := first.AddDate(0, 1, -1).Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, first.Hour(), first.Minute(), first.Second(), first.Nanosecond(), time.UTC)
}
func paid(status string) bool {
	return status == "paid" || status == "ready_to_ship" || status == "partial_shipped" || status == "shipped" || status == "completed"
}
func (s *Service) Enroll(ctx context.Context, r *dto.EnrollReq) (*View, error) {
	if r.UserID == 0 || !r.Consent {
		return nil, enums.Err(enums.ErrConsent)
	}
	cap, ok := money.ParseYuanToCents(r.MaximumTotal)
	if !ok {
		return nil, enums.Err(enums.ErrCap)
	}
	if err := s.site(ctx, r.ProjectID, r.SiteID, true); err != nil {
		return nil, err
	}
	var id string
	err := rls.InProjectScope(ctx, s.db, r.ProjectID, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		p, err := s.model.PlanTx(tx, r.ProjectID, r.PlanID)
		if err != nil {
			return err
		}
		if p == nil || !p.Enabled || p.SiteID != r.SiteID {
			return enums.Err(enums.ErrMissing)
		}
		source, err := s.orders.GetLifecycleOrder(ctx, r.ProjectID, r.SiteID, r.SourceOrderID, r.UserID)
		if err != nil {
			return err
		}
		if source == nil || !paid(source.Status) {
			return enums.Err(enums.ErrConsent)
		}
		var line *ordercontract.OrderItemReq
		for _, item := range source.Items {
			if item.ID == r.SourceItemID && item.Purchase.VariantID == p.VariantID && item.Reorderable {
				v := item.Purchase
				line = &v
				break
			}
		}
		if line == nil {
			return enums.Err(enums.ErrMissing)
		}
		existing, err := s.model.EnrollmentTx(tx, r.ProjectID, p.ID, r.UserID, r.SourceItemID)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.MaximumTotal != cap {
				return enums.Err(enums.ErrChanged)
			}
			id = existing.ID
			return nil
		}
		id = uuid.NewString()
		req := renewalRequest(source, id, []ordercontract.OrderItemReq{*line})
		req.SourceDomain = r.Domain
		quote, _, err := s.quoteManual(ctx, req, true)
		if err != nil {
			return err
		}
		if quote.Currency != source.Currency || quote.Total > cap {
			return enums.Err(enums.ErrCap)
		}
		encoded, err := json.Marshal(req)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		return s.model.CreateContractTx(tx, &model.Contract{ID: id, ProjectID: r.ProjectID, SiteID: r.SiteID, PlanID: p.ID, SourceOrderID: r.SourceOrderID, SourceItemID: r.SourceItemID, UserID: r.UserID, Name: p.Name, State: "active", Version: 1, IntervalUnit: p.IntervalUnit, IntervalCount: p.IntervalCount, AnchorDay: now.Day(), Currency: quote.Currency, MaximumTotal: cap, OrderRequest: string(encoded), ConsentedAt: now, NextAt: NextCycle(now, p.IntervalUnit, p.IntervalCount, now.Day()), CreateTime: now, UpdateTime: now})
	})
	if err != nil {
		return nil, err
	}
	v, err := s.View(ctx, &dto.ViewReq{Scope: r.Scope, ID: id})
	if v != nil {
		v.EnrollmentID = id
	}
	return v, err
}
func renewalRequest(source *ordercontract.LifecycleOrder, key string, items []ordercontract.OrderItemReq) *ordercontract.CreateOrderReq {
	no := false
	user := source.UserID
	return &ordercontract.CreateOrderReq{ProjectID: source.ProjectID, SourceSiteID: source.SiteID, CustomerEmail: source.CustomerEmail, CustomerName: source.CustomerName, CustomerPhone: source.CustomerPhone, Items: items, Shipping: source.Shipping, Billing: source.Shipping, PaymentMethod: "bacs", Currency: source.Currency, RequestID: key, UserID: &user, AuthenticatedUserID: &user, CheckoutActorKey: fmt.Sprintf("subscription:%d", user), AutomaticShipping: true, RequirePublished: true, ProvisionGuestAccount: &no, PricingIdentityFrozen: true, PricingUserID: &user}
}
func (s *Service) View(ctx context.Context, r *dto.ViewReq) (*View, error) {
	if r.UserID == 0 {
		return nil, enums.Err(enums.ErrScope)
	}
	if err := s.site(ctx, r.ProjectID, r.SiteID, false); err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, r.ProjectID, func(tx *gorm.DB) (*View, error) {
		ctx := tx.Statement.Context
		p, err := s.model.Plans(ctx, r.ProjectID, r.SiteID)
		if err != nil {
			return nil, err
		}
		// 停用计划不再公开，但已授权合约保留冻结条款。
		enabled := make([]model.Plan, 0, len(p))
		for _, v := range p {
			if v.Enabled {
				enabled = append(enabled, v)
			}
		}
		c, err := s.model.Contracts(ctx, r.ProjectID, r.SiteID, r.UserID)
		if err != nil {
			return nil, err
		}
		v := &View{ProjectID: r.ProjectID, SiteID: r.SiteID, Plans: enabled, Contracts: c}
		v.Sources, err = s.orders.ListLifecycleSourceItems(ctx, r.ProjectID, r.SiteID, r.UserID)
		if err != nil {
			return nil, err
		}
		v.PlanSources = map[string][]ordercontract.LifecycleSourceItem{}
		for _, plan := range enabled {
			for _, source := range v.Sources {
				if source.VariantID == plan.VariantID {
					v.PlanSources[plan.ID] = append(v.PlanSources[plan.ID], source)
				}
			}
		}
		v.Actions = map[string]ContractActions{}
		for _, contract := range c {
			v.Actions[contract.ID] = ContractActions{CanPause: contract.State == "active" || contract.State == "attention", CanResume: contract.State == "paused", CanCancel: contract.State != "cancelled", CanRetry: contract.State == "attention" && contract.FailureCode != "order_closed"}
		}

		if r.ID != "" {
			found := false
			for _, item := range c {
				if item.ID == r.ID {
					found = true
					break
				}
			}
			if !found {
				return nil, enums.Err(enums.ErrMissing)
			}
			v.Periods, err = s.model.Periods(ctx, r.ProjectID, r.ID)
			if err != nil {
				return nil, err
			}
			ids := make([]uint64, 0, len(v.Periods))
			for _, p := range v.Periods {
				ids = append(ids, p.OrderID)
			}
			states, err := s.orders.LifecycleStatuses(ctx, r.ProjectID, r.SiteID, ids)
			if err != nil {
				return nil, err
			}
			pending := map[uint64]bool{}
			for _, state := range states {
				pending[state.ID] = (state.Status == "pending" || state.Status == "failed") && state.Total > 0
			}
			v.PeriodPayments = map[string]*paymentcontract.ManualPaymentInstructions{}
			for _, p := range v.Periods {
				if pending[p.OrderID] && p.PaymentInstructions != "" {
					var bank paymentcontract.ManualPaymentInstructions
					if err := json.Unmarshal([]byte(p.PaymentInstructions), &bank); err != nil {
						return nil, err
					}
					v.PeriodPayments[p.ID] = &bank
				}
			}

		}
		return v, nil
	})
}
func (s *Service) Control(ctx context.Context, r *dto.ControlReq) (*View, error) {
	if err := s.site(ctx, r.ProjectID, r.SiteID, false); err != nil {
		return nil, err
	}
	if r.UserID == 0 {
		return nil, enums.Err(enums.ErrScope)
	}
	err := rls.InProjectScope(ctx, s.db, r.ProjectID, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		c, err := s.model.ContractTx(tx, r.ProjectID, r.ID)
		if err != nil {
			return err
		}
		if c == nil || c.SiteID != r.SiteID || c.UserID != r.UserID {
			return enums.Err(enums.ErrMissing)
		}
		if c.Version != r.Version {
			return enums.Err(enums.ErrChanged)
		}
		now := time.Now().UTC()
		switch r.Action {
		case "pause":
			if c.State != "active" && c.State != "attention" {
				return enums.Err(enums.ErrChanged)
			}
			c.State = "paused"
		case "resume":
			if c.State != "paused" {
				return enums.Err(enums.ErrChanged)
			}
			c.State = "active"
			if c.OpenOrderID == nil && c.NextAt.Before(now) {
				c.NextAt = NextCycle(now, c.IntervalUnit, c.IntervalCount, c.AnchorDay)
			}
		case "retry":
			if c.State != "attention" {
				return enums.Err(enums.ErrChanged)
			}
			c.State = "active"
			c.FailureCode = ""
		case "cancel":
			if c.State == "cancelled" {
				return nil
			}
			if c.OpenOrderID != nil {
				order, err := s.orders.GetLifecycleOrder(ctx, c.ProjectID, c.SiteID, *c.OpenOrderID, c.UserID)
				if err != nil {
					return err
				}
				if paid(order.Status) {
					if err = s.model.SetPeriodStateTx(tx, c.ProjectID, order.ID, "paid", now); err != nil {
						return err
					}
				}
				if order.Status == "pending" || order.Status == "failed" {
					_, err = s.orders.CancelOrder(ctx, &ordercontract.CancelOrderReq{OrderID: order.ID, ProjectID: c.ProjectID, Reason: "subscription_cancelled", OperatorType: "customer", OperatorID: c.UserID})
					if err != nil {
						return err
					}
					if err = s.model.SetPeriodStateTx(tx, c.ProjectID, order.ID, "cancelled", now); err != nil {
						return err
					}
				}
			}
			c.OpenOrderID = nil
			c.State = "cancelled"
		default:
			return enums.Err(enums.ErrChanged)
		}
		c.Version++
		c.UpdateTime = now
		return s.model.ReplaceContractTx(tx, c)
	})
	if err != nil {
		return nil, err
	}
	return s.View(ctx, &dto.ViewReq{Scope: r.Scope, ID: r.ID})
}
func (s *Service) Renew(ctx context.Context, project, id string, now time.Time) error {
	if !s.projects.Features(project, "").Has(projectcontract.FeatureSubscription) {
		return nil
	}
	attemptedVersion := 0
	err := rls.InProjectScope(ctx, s.db, project, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		c, err := s.model.ContractTx(tx, project, id)
		if err != nil {
			return err
		}
		if c == nil || c.State != "active" || !s.projects.Features(project, c.SiteID).Has(projectcontract.FeatureSubscription) {
			return nil
		}
		if c.OpenOrderID != nil {
			order, err := s.orders.GetLifecycleOrder(ctx, project, c.SiteID, *c.OpenOrderID, c.UserID)
			if err != nil {
				return err
			}
			if paid(order.Status) {
				if err := s.model.SetPeriodStateTx(tx, project, order.ID, "paid", now); err != nil {
					return err
				}
				c.OpenOrderID = nil
				c.NextAt = NextCycle(c.NextAt, c.IntervalUnit, c.IntervalCount, c.AnchorDay)
				if c.NextAt.Before(now) {
					c.NextAt = NextCycle(now, c.IntervalUnit, c.IntervalCount, c.AnchorDay)
				}
			} else if order.Status == "cancelled" || order.Status == "refunded" {
				c.State = "attention"
				c.FailureCode = "order_closed"
			} else {
				c.UpdateTime = now
				return s.model.ReplaceContractTx(tx, c)
			}
			c.Version++
			c.UpdateTime = now
			return s.model.ReplaceContractTx(tx, c)
		}
		if c.NextAt.After(now) {
			return nil
		}
		attemptedVersion = c.Version
		if err := s.site(ctx, project, c.SiteID, true); err != nil {
			return err
		}
		var req ordercontract.CreateOrderReq
		if err := json.Unmarshal([]byte(c.OrderRequest), &req); err != nil {
			return err
		}
		user := c.UserID
		req.UserID = &user
		req.AuthenticatedUserID = &user
		req.PricingUserID = &user
		req.AutomaticShipping = true
		req.RequirePublished = true
		req.PricingIdentityFrozen = true
		req.RequestID = fmt.Sprintf("sub:%s:%d", c.ID, c.PeriodNumber+1)
		quote, bank, err := s.quoteManual(ctx, &req, false)
		if err != nil {
			return err
		}
		if quote.Currency != c.Currency || quote.Total > c.MaximumTotal {
			return enums.Err(enums.ErrCap)
		}
		req.ExpectedCheckout = quote
		result, err := s.orders.CreateOrder(ctx, &req)
		if err != nil {
			return err
		}
		bankJSON := []byte{}
		if bank != nil {
			bankJSON, err = json.Marshal(bank)
			if err != nil {
				return err
			}
		}
		period := &model.Period{PaymentInstructions: string(bankJSON), ID: uuid.NewString(), ProjectID: project, ContractID: c.ID, PeriodNumber: c.PeriodNumber + 1, DueAt: c.NextAt, OrderID: result.ID, OrderNo: result.OrderNo, Total: result.Total, Currency: result.Currency, State: "pending", CreateTime: now, UpdateTime: now}
		if err = s.model.CreatePeriodTx(tx, period); err != nil {
			return err
		}
		c.PeriodNumber++
		c.OpenOrderID = &result.ID
		c.FailureCode = ""
		c.Attempts++
		c.Version++
		c.UpdateTime = now
		return s.model.ReplaceContractTx(tx, c)
	})
	if err == nil {
		return nil
	}
	// 创建失败的事务已整体回滚，另记安全失败事实供本人明确重试；不自动生成另一单。
	recordErr := rls.InProjectScope(ctx, s.db, project, func(tx *gorm.DB) error {
		c, e := s.model.ContractTx(tx, project, id)
		if e != nil {
			return e
		}
		if c == nil || c.State != "active" || c.Version != attemptedVersion || c.OpenOrderID != nil {
			return nil
		}
		c.State = "attention"
		c.FailureCode = "renewal_failed"
		c.Attempts++
		c.Version++
		c.UpdateTime = time.Now().UTC()
		return s.model.ReplaceContractTx(tx, c)
	})
	return errors.Join(err, recordErr)
}
func (s *Service) RunDue(ctx context.Context, project string) error {
	sites := s.projects.FeatureSites(project, projectcontract.FeatureSubscription)
	if len(sites) == 0 {
		return nil
	}
	var ids []string
	err := rls.InProjectScope(ctx, s.db, project, func(tx *gorm.DB) error {
		var err error
		ids, err = s.model.Due(tx.Statement.Context, project, sites, time.Now().UTC())
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.Renew(ctx, project, id, time.Now().UTC()); err != nil {
			logger.Scene("subscription").With("contract_id", id).Error(err, "订阅续费生成失败")
		}
	}
	return nil
}

// quoteManual仅读手动银行渠道配置，不调用SDK、网关或发起任何扣款。
func (s *Service) quoteManual(ctx context.Context, req *ordercontract.CreateOrderReq, choose bool) (*ordercontract.CheckoutQuote, *paymentcontract.ManualPaymentInstructions, error) {
	quote, err := s.orders.QuoteCheckout(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	if quote.Total == 0 {
		return quote, nil, nil
	}
	banks, err := s.payments.BankTransferInstructions(ctx, &paymentcontract.AvailableQuery{ProjectID: req.ProjectID, Currency: quote.Currency, AmountMinor: quote.Total, Country: req.Shipping.Country})
	if err != nil {
		return nil, nil, err
	}
	if len(banks) == 0 {
		return nil, nil, enums.Err(enums.ErrPayment)
	}
	var selected *paymentcontract.ManualPaymentInstructions
	for i := range banks {
		if banks[i].Code == req.PaymentMethod {
			selected = &banks[i]
			break
		}
	}
	if selected == nil && choose {
		selected = &banks[0]
	}
	if selected == nil {
		return nil, nil, enums.Err(enums.ErrPayment)
	}
	req.PaymentMethod, req.PaymentMethodTitle = selected.Code, selected.Title
	quote, err = s.orders.QuoteCheckout(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	final, err := s.payments.BankTransferInstructions(ctx, &paymentcontract.AvailableQuery{ProjectID: req.ProjectID, Currency: quote.Currency, AmountMinor: quote.Total, Country: req.Shipping.Country})
	if err != nil {
		return nil, nil, err
	}
	for i := range final {
		if final[i].Code == selected.Code {
			return quote, &final[i], nil
		}
	}
	return nil, nil, enums.Err(enums.ErrPayment)
}
