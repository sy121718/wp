package funnelservice

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	dto "go_wp/internal/module/funnel/dto"
	enums "go_wp/internal/module/funnel/enums"
	model "go_wp/internal/module/funnel/model"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/risk"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"time"
)

type ProjectPort = projectcontract.FeatureScopes

type Service struct {
	payments paymentcontract.ManualPaymentReader
	db       *gorm.DB
	model    *model.Model
	orders   ordercontract.LifecycleOrderPort
	product  productcontract.PurchaseQuotePort
	sites    projectcontract.SiteReader
	projects ProjectPort
}

func NewService(db *gorm.DB, orders ordercontract.LifecycleOrderPort, product productcontract.PurchaseQuotePort, sites projectcontract.SiteReader, projects ProjectPort, payments paymentcontract.ManualPaymentReader) *Service {
	return &Service{db: db, model: model.NewModel(db), orders: orders, product: product, sites: sites, projects: projects, payments: payments}
}

type ConversionStatistics struct {
	MainPaidPercent, PostPaidPercent float64
	model.Statistics
	MainPaidBasisPoints, PostPaidBasisPoints int64
}

type CampaignVersion struct{ MainVariantID, BumpVariantID, PostVariantID, MainName, BumpName, PostName string }

type Campaign struct {
	model.Campaign
	Variants *CampaignVersion
}

type View struct {
	Payment, PostPayment                *paymentcontract.ManualPaymentInstructions
	OrderNeedsPayment, PostNeedsPayment bool

	Statistics                                           []ConversionStatistics
	Projects                                             []projectcontract.ProjectResp
	Sites                                                []projectcontract.SiteResp
	ProjectID, SiteID                                    string
	Campaigns                                            []Campaign
	Runs                                                 []model.Run
	Version                                              *model.Version
	Run                                                  *model.Run
	Quote                                                *ordercontract.CheckoutQuote
	Order, PostOrder                                     *ordercontract.LifecycleOrder
	CanConfirm, CanPostQuote, CanConfirmPost, CanDecline bool
}

func (s *Service) site(ctx context.Context, project, site string, buying bool) error {
	if project == "" || site == "" || !s.projects.Features(project, site).Has(projectcontract.FeatureFunnel) {
		return enums.Err(enums.ErrScope)
	}
	v, err := s.sites.GetSite(ctx, project, site)
	if err != nil {
		return err
	}
	if v == nil || v.ProjectID != project || v.Status != "active" {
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
	if r.ProjectID != "" && !s.projects.Features(r.ProjectID, r.SiteID).Has(projectcontract.FeatureFunnel) {
		return nil, enums.Err(enums.ErrScope)
	}
	projects, err := s.projects.ListFeatureProjects(ctx, projectcontract.FeatureFunnel)
	if err != nil {
		return nil, err
	}
	project := projectcontract.PickSelected(r.ProjectID, projects)
	v := &View{ProjectID: project, Projects: projects}
	if project == "" {
		return v, nil
	}
	sites, err := s.projects.ListFeatureSites(ctx, project, projectcontract.FeatureFunnel)
	if err != nil {
		return nil, err
	}
	site := r.SiteID
	if site == "" && len(sites) > 0 {
		site = sites[0].ID
	}
	found := site == ""
	for _, row := range sites {
		if row.ID == site && row.ProjectID == project {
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
		campaigns, err := s.model.Campaigns(ctx, project, site)
		if err != nil {
			return err
		}
		// 只为当前站点下明确选中的活动读取编辑版本，不在列表预加载每行规格。
		selected := -1
		for _, campaign := range campaigns {
			if campaign.ID == r.Edit {
				selected = len(v.Campaigns)
			}
			v.Campaigns = append(v.Campaigns, Campaign{Campaign: campaign})
		}
		if r.Edit != "" {
			if selected < 0 {
				return enums.Err(enums.ErrScope)
			}
			campaign := &v.Campaigns[selected]
			row, err := s.model.VersionTx(tx, project, campaign.ID, campaign.Version)
			if err != nil {
				return err
			}
			if row == nil {
				return enums.Err(enums.ErrScope)
			}
			fact := CampaignVersion{MainVariantID: row.MainVariantID, MainName: row.MainName, BumpName: row.BumpName, PostName: row.PostName}
			if row.BumpVariantID != nil {
				fact.BumpVariantID = *row.BumpVariantID
			}
			if row.PostVariantID != nil {
				fact.PostVariantID = *row.PostVariantID
			}
			campaign.Variants = &fact
		}
		v.Runs, err = s.model.Runs(ctx, project, site, 0)
		if err != nil {
			return err
		}
		stats, err := s.model.Statistics(ctx, project, site)
		if err != nil {
			return err
		}
		for _, row := range stats {
			mainRate, postRate := RateBasisPoints(row.MainPaid, row.Orders), RateBasisPoints(row.PostPaid, row.PostOrders)
			v.Statistics = append(v.Statistics, ConversionStatistics{Statistics: row, MainPaidBasisPoints: mainRate, PostPaidBasisPoints: postRate, MainPaidPercent: float64(mainRate) / 100, PostPaidPercent: float64(postRate) / 100})
		}
		return nil
	})
	return v, err
}
func (s *Service) SaveCampaign(ctx context.Context, r *dto.CampaignSaveReq) error {
	if err := s.site(ctx, r.ProjectID, r.SiteID, true); err != nil {
		return err
	}
	if strings.TrimSpace(r.Name) == "" {
		return enums.Err(enums.ErrConsent)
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
		ctx := tx.Statement.Context
		requests := []productcontract.PurchaseLineReq{{VariantID: r.MainVariantID, Quantity: 1}}
		if r.BumpVariantID != "" {
			requests = append(requests, productcontract.PurchaseLineReq{VariantID: r.BumpVariantID, Quantity: 1})
		}
		if r.PostVariantID != "" {
			requests = append(requests, productcontract.PurchaseLineReq{VariantID: r.PostVariantID, Quantity: 1})
		}
		quote, err := s.product.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: r.ProjectID, SiteID: r.SiteID, PublishedOnly: true}, requests)
		if err != nil {
			return err
		}
		if quote == nil || len(quote.Lines) != len(requests) {
			return enums.Err(enums.ErrMissing)
		}
		names := map[string]string{}
		for _, line := range quote.Lines {
			if line.Variant == nil || !line.PriceValid {
				return enums.Err(enums.ErrMissing)
			}
			names[line.Variant.VariantID] = line.Variant.ProductName
		}
		now := time.Now().UTC()
		var c *model.Campaign
		if r.ID == "" {
			c = &model.Campaign{ID: uuid.NewString(), ProjectID: r.ProjectID, SiteID: r.SiteID, Name: r.Name, Enabled: r.Enabled, Version: 1, CreateTime: now, UpdateTime: now}
			if err = s.model.CreateCampaignTx(tx, c); err != nil {
				return err
			}
		} else {
			c, err = s.model.CampaignTx(tx, r.ProjectID, r.ID)
			if err != nil {
				return err
			}
			if c == nil || c.SiteID != r.SiteID {
				return enums.Err(enums.ErrMissing)
			}
			if c.Version != r.Version {
				return enums.Err(enums.ErrChanged)
			}
			c.Version++
			c.Name, c.Enabled, c.UpdateTime = r.Name, r.Enabled, now
			if err = s.model.ReplaceCampaignTx(tx, c); err != nil {
				return err
			}
		}
		version := &model.Version{ID: uuid.NewString(), ProjectID: r.ProjectID, CampaignID: c.ID, Version: c.Version, Name: c.Name, MainVariantID: r.MainVariantID, MainName: names[r.MainVariantID], BumpName: names[r.BumpVariantID], PostName: names[r.PostVariantID], CreateTime: now}
		if r.BumpVariantID != "" {
			version.BumpVariantID = &r.BumpVariantID
		}
		if r.PostVariantID != "" {
			version.PostVariantID = &r.PostVariantID
		}
		return s.model.CreateVersionTx(tx, version)
	})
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
		if r.RunID != "" {
			run, err := s.ownedRunTx(tx, r.Scope, r.RunID)
			if err != nil {
				return nil, err
			}
			return s.runViewTx(ctx, tx, run)
		}
		if r.CampaignID == "" {
			campaigns, err := s.model.Campaigns(ctx, r.ProjectID, r.SiteID)
			if err != nil {
				return nil, err
			}
			enabled := []Campaign{}
			for _, c := range campaigns {
				if c.Enabled {
					enabled = append(enabled, Campaign{Campaign: c})
				}
			}
			runs, err := s.model.Runs(ctx, r.ProjectID, r.SiteID, r.UserID)
			return &View{ProjectID: r.ProjectID, SiteID: r.SiteID, Campaigns: enabled, Runs: runs}, err
		}
		c, err := s.model.CampaignTx(tx, r.ProjectID, r.CampaignID)
		if err != nil {
			return nil, err
		}
		if c == nil || !c.Enabled || c.SiteID != r.SiteID {
			return nil, enums.Err(enums.ErrMissing)
		}
		v, err := s.model.VersionTx(tx, r.ProjectID, c.ID, c.Version)
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, enums.Err(enums.ErrMissing)
		}
		return &View{ProjectID: r.ProjectID, SiteID: r.SiteID, Version: v}, nil
	})
}
func (s *Service) Quote(ctx context.Context, r *dto.QuoteReq) (*View, error) {
	if r.UserID == 0 {
		return nil, enums.Err(enums.ErrScope)
	}
	if err := s.site(ctx, r.ProjectID, r.SiteID, true); err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, r.ProjectID, func(tx *gorm.DB) (*View, error) {
		ctx := tx.Statement.Context
		c, err := s.model.CampaignTx(tx, r.ProjectID, r.CampaignID)
		if err != nil {
			return nil, err
		}
		if c == nil || !c.Enabled || c.SiteID != r.SiteID {
			return nil, enums.Err(enums.ErrMissing)
		}
		if c.Version != r.Version {
			return nil, enums.Err(enums.ErrChanged)
		}
		v, err := s.model.VersionTx(tx, r.ProjectID, c.ID, c.Version)
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, enums.Err(enums.ErrMissing)
		}
		items := []ordercontract.OrderItemReq{{VariantID: v.MainVariantID, Quantity: 1}}
		if r.BumpAccepted {
			if v.BumpVariantID == nil {
				return nil, enums.Err(enums.ErrConsent)
			}
			items = append(items, ordercontract.OrderItemReq{VariantID: *v.BumpVariantID, Quantity: 1})
		}
		id := uuid.NewString()
		no := false
		user := r.UserID
		address := ordercontract.OrderAddress{Name: r.Name, Phone: r.Phone, Country: strings.ToUpper(r.Country), Province: r.Province, City: r.City, Address: r.Address, Zip: r.Zip}
		req := &ordercontract.CreateOrderReq{ProjectID: r.ProjectID, SourceSiteID: r.SiteID, SourceDomain: r.Domain, CustomerEmail: r.Email, CustomerName: r.Name, CustomerPhone: r.Phone, Items: items, Shipping: address, Billing: address, PaymentMethod: "bacs", RequestID: "funnel:" + id, UserID: &user, AuthenticatedUserID: &user, PricingUserID: &user, PricingIdentityFrozen: true, CheckoutActorKey: fmt.Sprintf("funnel:%d", user), AutomaticShipping: true, RequirePublished: true, ProvisionGuestAccount: &no}
		quote, bank, err := s.quoteManual(ctx, req, true)
		if err != nil {
			return nil, err
		}
		req.Currency = quote.Currency
		encoded, err := json.Marshal(req)
		if err != nil {
			return nil, err
		}
		basis, err := json.Marshal(quote)
		if err != nil {
			return nil, err
		}
		now := time.Now().UTC()
		bankJSON := []byte{}
		if bank != nil {
			bankJSON, err = json.Marshal(bank)
			if err != nil {
				return nil, err
			}
		}
		run := &model.Run{PaymentInstructions: string(bankJSON), ID: id, ProjectID: r.ProjectID, SiteID: r.SiteID, CampaignID: c.ID, VersionID: v.ID, UserID: user, State: "quoted", Currency: quote.Currency, BumpAccepted: r.BumpAccepted, OrderRequest: string(encoded), CheckoutQuote: string(basis), ExpiresAt: now.Add(10 * time.Minute), CreateTime: now, UpdateTime: now}
		if err = s.model.CreateRunTx(tx, run); err != nil {
			return nil, err
		}
		return &View{ProjectID: r.ProjectID, SiteID: r.SiteID, Version: v, Run: run, Quote: quote, CanConfirm: true}, nil
	})
}
func (s *Service) ownedRunTx(tx *gorm.DB, scope dto.Scope, id string) (*model.Run, error) {
	run, err := s.model.RunTx(tx, scope.ProjectID, id)
	if err != nil {
		return nil, err
	}
	if run == nil || scope.UserID == 0 || run.UserID != scope.UserID || run.SiteID != scope.SiteID {
		return nil, enums.Err(enums.ErrMissing)
	}
	return run, nil
}
func paid(status string) bool {
	return status == "paid" || status == "ready_to_ship" || status == "partial_shipped" || status == "shipped" || status == "completed"
}
func (s *Service) runViewTx(ctx context.Context, tx *gorm.DB, run *model.Run) (*View, error) {
	v, err := s.model.RunVersionTx(tx, run.ProjectID, run.VersionID)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, enums.Err(enums.ErrMissing)
	}
	out := &View{ProjectID: run.ProjectID, SiteID: run.SiteID, Version: v, Run: run}
	if run.OrderID != nil {
		out.Order, err = s.orders.GetLifecycleOrder(ctx, run.ProjectID, run.SiteID, *run.OrderID, run.UserID)
		if err != nil {
			return nil, err
		}
	}
	if run.PostOrderID != nil {
		out.PostOrder, err = s.orders.GetLifecycleOrder(ctx, run.ProjectID, run.SiteID, *run.PostOrderID, run.UserID)
		if err != nil {
			return nil, err
		}
	}
	out.OrderNeedsPayment = out.Order != nil && out.Order.Total > 0 && (out.Order.Status == "pending" || out.Order.Status == "failed")
	out.PostNeedsPayment = out.PostOrder != nil && out.PostOrder.Total > 0 && (out.PostOrder.Status == "pending" || out.PostOrder.Status == "failed")
	if out.OrderNeedsPayment && run.PaymentInstructions != "" {
		var bank paymentcontract.ManualPaymentInstructions
		if err := json.Unmarshal([]byte(run.PaymentInstructions), &bank); err != nil {
			return nil, err
		}
		out.Payment = &bank
	}
	if out.PostNeedsPayment && run.PostPaymentInstructions != nil && *run.PostPaymentInstructions != "" {
		var bank paymentcontract.ManualPaymentInstructions
		if err := json.Unmarshal([]byte(*run.PostPaymentInstructions), &bank); err != nil {
			return nil, err
		}
		out.PostPayment = &bank
	}
	now := time.Now().UTC()
	out.CanConfirm = run.OrderID == nil && now.Before(run.ExpiresAt)
	out.CanPostQuote = out.Order != nil && paid(out.Order.Status) && v.PostVariantID != nil && run.PostOrderID == nil && run.State != "declined"
	out.CanDecline = out.CanPostQuote
	if out.CanConfirm {
		var quote ordercontract.CheckoutQuote
		if err = json.Unmarshal([]byte(run.CheckoutQuote), &quote); err != nil {
			return nil, err
		}
		out.Quote = &quote
	}
	out.CanConfirmPost = out.CanPostQuote && run.State == "post_quoted" && run.PostQuote != nil && run.PostExpiresAt != nil && now.Before(*run.PostExpiresAt)
	if out.CanConfirmPost {
		var quote ordercontract.CheckoutQuote
		if err = json.Unmarshal([]byte(*run.PostQuote), &quote); err != nil {
			return nil, err
		}
		out.Quote = &quote
	}
	return out, nil
}
func decodeRequest(raw, basis string, user uint64) (*ordercontract.CreateOrderReq, error) {
	var req ordercontract.CreateOrderReq
	var quote ordercontract.CheckoutQuote
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(basis), &quote); err != nil {
		return nil, err
	}
	req.UserID = &user
	req.AuthenticatedUserID = &user
	req.PricingUserID = &user
	req.PricingIdentityFrozen = true
	req.RequirePublished = true
	req.AutomaticShipping = true
	req.ExpectedCheckout = &quote
	return &req, nil
}
func (s *Service) Confirm(ctx context.Context, r *dto.AcceptReq, post bool) (*View, error) {
	if !r.Consent {
		return nil, enums.Err(enums.ErrConsent)
	}
	if err := s.site(ctx, r.ProjectID, r.SiteID, true); err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, r.ProjectID, func(tx *gorm.DB) (*View, error) {
		ctx := tx.Statement.Context
		run, err := s.ownedRunTx(tx, r.Scope, r.RunID)
		if err != nil {
			return nil, err
		}
		if !post && run.OrderID != nil || post && run.PostOrderID != nil {
			return s.runViewTx(ctx, tx, run)
		}
		c, err := s.model.CampaignTx(tx, run.ProjectID, run.CampaignID)
		if err != nil {
			return nil, err
		}
		if c == nil || !c.Enabled {
			return nil, enums.Err(enums.ErrMissing)
		}
		raw, basis := run.OrderRequest, run.CheckoutQuote
		if post {
			out, err := s.runViewTx(ctx, tx, run)
			if err != nil {
				return nil, err
			}
			if !out.CanConfirmPost || run.PostRequest == nil {
				return nil, enums.Err(enums.ErrExpired)
			}
			raw, basis = *run.PostRequest, *run.PostQuote
		} else if time.Now().UTC().After(run.ExpiresAt) {
			return nil, enums.Err(enums.ErrExpired)
		}
		// 已完成的重放直接返回；新确认按已锁定的活动归属执行结账检查。
		if err := risk.Check(ctx, risk.Checkout, risk.Subject{Project: run.ProjectID, Site: run.SiteID, Account: strconv.FormatUint(run.UserID, 10)}); err != nil {
			return nil, err
		}
		req, err := decodeRequest(raw, basis, r.UserID)
		if err != nil {
			return nil, err
		}
		// 持久报价保留原始JSON字节；重新计算后先逐字段序列化核对，再把新鲜对象交给原生锁内复核。
		req.ExpectedCheckout = nil
		fresh, bank, err := s.quoteManual(ctx, req, false)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(fresh)
		if err != nil {
			return nil, err
		}
		if string(encoded) != basis {
			return nil, enums.Err(enums.ErrChanged)
		}
		req.ExpectedCheckout = fresh
		order, err := s.orders.CreateOrder(ctx, req)
		if err != nil {
			return nil, err
		}
		bankJSON := []byte{}
		if bank != nil {
			bankJSON, err = json.Marshal(bank)
			if err != nil {
				return nil, err
			}
		}
		if post {
			value := string(bankJSON)
			run.PostPaymentInstructions = &value
		} else {
			run.PaymentInstructions = string(bankJSON)
		}
		if post {
			run.PostOrderID = &order.ID
			run.PostOrderNo = order.OrderNo
			run.State = "post_pending"
		} else {
			run.OrderID = &order.ID
			run.OrderNo = order.OrderNo
			run.State = "pending"
		}
		run.UpdateTime = time.Now().UTC()
		if err = s.model.ReplaceRunTx(tx, run); err != nil {
			return nil, err
		}
		return s.runViewTx(ctx, tx, run)
	})
}
func (s *Service) PostQuote(ctx context.Context, r *dto.AcceptReq) (*View, error) {
	if !r.Consent {
		return nil, enums.Err(enums.ErrConsent)
	}
	if err := s.site(ctx, r.ProjectID, r.SiteID, true); err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, r.ProjectID, func(tx *gorm.DB) (*View, error) {
		ctx := tx.Statement.Context
		run, err := s.ownedRunTx(tx, r.Scope, r.RunID)
		if err != nil {
			return nil, err
		}
		out, err := s.runViewTx(ctx, tx, run)
		if err != nil {
			return nil, err
		}
		if !out.CanPostQuote {
			return nil, enums.Err(enums.ErrChanged)
		}
		c, err := s.model.CampaignTx(tx, run.ProjectID, run.CampaignID)
		if err != nil {
			return nil, err
		}
		if c == nil || !c.Enabled {
			return nil, enums.Err(enums.ErrMissing)
		}
		req, err := decodeRequest(run.OrderRequest, run.CheckoutQuote, r.UserID)
		if err != nil {
			return nil, err
		}
		req.Items = []ordercontract.OrderItemReq{{VariantID: *out.Version.PostVariantID, Quantity: 1}}
		req.ExpectedCheckout = nil
		req.RequestID = "funnel:" + run.ID + ":post"
		quote, _, err := s.quoteManual(ctx, req, false)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(req)
		if err != nil {
			return nil, err
		}
		basis, err := json.Marshal(quote)
		if err != nil {
			return nil, err
		}
		a, b := string(raw), string(basis)
		now := time.Now().UTC()
		expires := now.Add(10 * time.Minute)
		run.PostRequest, run.PostQuote, run.PostExpiresAt = &a, &b, &expires
		run.State = "post_quoted"
		run.UpdateTime = now
		if err = s.model.ReplaceRunTx(tx, run); err != nil {
			return nil, err
		}
		return s.runViewTx(ctx, tx, run)
	})
}
func (s *Service) Decline(ctx context.Context, r *dto.AcceptReq) (*View, error) {
	if err := s.site(ctx, r.ProjectID, r.SiteID, false); err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, r.ProjectID, func(tx *gorm.DB) (*View, error) {
		ctx := tx.Statement.Context
		run, err := s.ownedRunTx(tx, r.Scope, r.RunID)
		if err != nil {
			return nil, err
		}
		out, err := s.runViewTx(ctx, tx, run)
		if err != nil {
			return nil, err
		}
		if run.State == "declined" {
			return out, nil
		}
		if !out.CanDecline {
			return nil, enums.Err(enums.ErrChanged)
		}
		run.State = "declined"
		run.UpdateTime = time.Now().UTC()
		if err = s.model.ReplaceRunTx(tx, run); err != nil {
			return nil, err
		}
		return s.runViewTx(ctx, tx, run)
	})
}

// RateBasisPoints给出明确分母口径；0分母交付合法零，模板仅格式化。
func RateBasisPoints(n, d int64) int64 {
	if d <= 0 {
		return 0
	}
	return n * 10000 / d
}
func (s *Service) Reconcile(ctx context.Context, project string) error {
	before := time.Now().UTC().Truncate(time.Microsecond)
	for batch := 0; batch < 10; batch++ {
		sites := s.projects.FeatureSites(project, projectcontract.FeatureFunnel)
		if len(sites) == 0 {
			return nil
		}
		var rows []model.Run
		err := rls.InProjectScope(ctx, s.db, project, func(tx *gorm.DB) error {
			var e error
			rows, e = s.model.ReconcileCandidates(tx.Statement.Context, project, sites, before)
			return e
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		ids := make([]uint64, 0, len(rows)*2)
		for _, row := range rows {
			if row.OrderID != nil {
				ids = append(ids, *row.OrderID)
			}
			if row.PostOrderID != nil {
				ids = append(ids, *row.PostOrderID)
			}
		}
		facts, err := s.orders.LifecycleStatuses(ctx, project, "", ids)
		if err != nil {
			return err
		}
		byID := make(map[uint64]ordercontract.LifecycleStatus, len(facts))
		for _, f := range facts {
			byID[f.ID] = f
		}
		err = rls.InProjectScope(ctx, s.db, project, func(tx *gorm.DB) error {
			for _, candidate := range rows {
				if !s.projects.Features(project, candidate.SiteID).Has(projectcontract.FeatureFunnel) {
					continue
				}
				run, e := s.model.RunTx(tx, project, candidate.ID)
				if e != nil {
					return e
				}
				if run == nil || run.OrderID == nil {
					continue
				}
				main, ok := byID[*run.OrderID]
				if !ok || main.SiteID != run.SiteID {
					return enums.Err(enums.ErrMissing)
				}
				run.MainPaid = main.PaidAt != nil
				run.MainRefunded = main.Status == "refunded" || main.Refunded > 0 && main.Refunded >= main.Total
				run.MainNet = 0
				if run.MainPaid {
					run.MainNet = main.Total - main.Refunded
				}
				if run.State == "pending" && run.MainPaid {
					run.State = "converted"
				}
				if run.PostOrderID != nil {
					post, ok := byID[*run.PostOrderID]
					if !ok || post.SiteID != run.SiteID {
						return enums.Err(enums.ErrMissing)
					}
					run.PostPaid = post.PaidAt != nil
					run.PostRefunded = post.Status == "refunded" || post.Refunded > 0 && post.Refunded >= post.Total
					run.PostNet = 0
					if run.PostPaid {
						run.PostNet = post.Total - post.Refunded
					}
					if run.State == "post_pending" && run.PostPaid {
						run.State = "post_converted"
					}
				}
				now := time.Now().UTC()
				run.FactsAt = &now
				if e = s.model.ReplaceFactsTx(tx, run); e != nil {
					return e
				}
			}
			return nil
		})
		if err != nil {
			return err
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
