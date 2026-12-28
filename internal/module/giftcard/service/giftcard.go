package giftcardservice

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	giftcardcontract "go_wp/internal/module/giftcard/contract"
	giftcarddto "go_wp/internal/module/giftcard/dto"
	giftcardenums "go_wp/internal/module/giftcard/enums"
	giftcardmodel "go_wp/internal/module/giftcard/model"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils/money"
)

type Projects interface {
	projectcontract.ProjectLister
	projectcontract.FeatureReader
}
type Service struct {
	m        *giftcardmodel.Model
	projects Projects
	sites    projectcontract.SiteReader
	users    usercontract.BasicCustomerReader
}

func NewService(db *gorm.DB, projects Projects, sites projectcontract.SiteReader, users usercontract.BasicCustomerReader) *Service {
	return &Service{m: giftcardmodel.NewModel(db), projects: projects, sites: sites, users: users}
}

var currencies = []string{"CNY", "USD", "EUR", "GBP", "HKD", "CAD", "AUD", "SGD", "NZD", "CHF", "INR", "THB", "MYR", "PHP", "MXN", "BRL", "AED", "SAR", "ZAR"}

type Card struct {
	giftcardmodel.Card
	Suffix                      string
	Expired, CanSpend, CanTopUp bool
	ChangeID                    string
}
type Movement struct {
	giftcardmodel.Entry
	Name, Currency string
}
type Summary struct {
	giftcardmodel.Summary
	TopUps int64
}
type Workspace struct {
	Summary                            []Summary
	ProjectID, SiteID, IssueID, CardID string
	Projects                           []projectcontract.ProjectResp
	Sites                              []projectcontract.SiteResp
	Currencies                         []string
	UserID                             uint64
	Cards                              []Card
	Entries                            []Movement
	Pagination                         pagination.Page
}

func (s *Service) Admin(ctx context.Context, q *giftcarddto.Query) (*Workspace, error) {
	projects, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	projects = slices.DeleteFunc(slices.Clone(projects), func(v projectcontract.ProjectResp) bool { return !s.enabled(v.ID, "") })
	out := &Workspace{Projects: projects, ProjectID: q.ProjectID, SiteID: q.SiteID, UserID: q.UserID, CardID: q.CardID, Currencies: slices.Clone(currencies), IssueID: uuid.NewString()}
	if out.ProjectID == "" && len(projects) > 0 {
		out.ProjectID = projects[0].ID
	}
	if out.ProjectID == "" {
		return out, nil
	}
	if !slices.ContainsFunc(projects, func(p projectcontract.ProjectResp) bool { return p.ID == out.ProjectID }) {
		return nil, giftcardenums.Err(giftcardenums.Missing)
	}
	out.Sites, err = s.sites.ListSites(ctx, out.ProjectID)
	if err != nil {
		return nil, err
	}
	out.Sites = slices.DeleteFunc(slices.Clone(out.Sites), func(v projectcontract.SiteResp) bool { return !s.enabled(out.ProjectID, v.ID) })
	if out.SiteID == "" && len(out.Sites) > 0 {
		out.SiteID = out.Sites[0].ID
	}
	if out.SiteID == "" {
		return out, nil
	}
	if !slices.ContainsFunc(out.Sites, func(p projectcontract.SiteResp) bool { return p.ID == out.SiteID }) {
		return nil, giftcardenums.Err(giftcardenums.Missing)
	}
	return s.overview(ctx, out, q.Page, 20)
}
func (s *Service) enabled(project, site string) bool {
	return s.projects != nil && s.projects.Features(project, site).Has(projectcontract.FeatureGiftCard)
}
func (s *Service) Account(ctx context.Context, project, site string, user uint64) (*Workspace, error) {
	if user == 0 || project == "" || site == "" {
		return nil, giftcardenums.Err(giftcardenums.Login)
	}
	if !s.enabled(project, site) {
		return nil, giftcardenums.Err(giftcardenums.Missing)
	}
	return s.overview(ctx, &Workspace{ProjectID: project, SiteID: site, UserID: user}, 1, 100)
}
func (s *Service) overview(ctx context.Context, out *Workspace, page, size int) (*Workspace, error) {
	f := giftcardmodel.Filter{ProjectID: out.ProjectID, SiteID: out.SiteID, UserID: out.UserID, CardID: out.CardID}
	now := time.Now().UTC()
	data, err := s.m.Overview(ctx, f, now, out.IssueID != "", func(total int64) (int, int) {
		out.Pagination = pagination.NewPage(total, page, size)
		return pagination.PageOffset(out.Pagination.Page, size), size
	})
	if err != nil {
		return nil, err
	}
	for _, row := range data.Summary {
		if row.Expired+row.Frozen+row.Available != row.Balance || row.Issued > row.Funded || row.Balance > row.Funded {
			return nil, giftcardenums.Err(giftcardenums.Conflict)
		}
		out.Summary = append(out.Summary, Summary{Summary: row, TopUps: row.Funded - row.Issued})
	}
	byID := make(map[string]giftcardmodel.Card, len(data.Cards))
	for _, c := range data.Cards {
		byID[c.ID] = c
		active := !c.Frozen && now.Before(c.ExpiresAt)
		out.Cards = append(out.Cards, Card{Card: c, Suffix: c.ID[max(0, len(c.ID)-6):], Expired: !now.Before(c.ExpiresAt), CanSpend: active && c.Balance > 0, CanTopUp: active, ChangeID: uuid.NewString()})
	}
	for _, e := range data.Entries {
		c := byID[e.CardID]
		if out.IssueID == "" {
			e.OperatorID = 0
			e.Reason = ""
		}
		out.Entries = append(out.Entries, Movement{Entry: e, Name: c.Name, Currency: c.Currency})
	}
	return out, nil
}
func (s *Service) writeScope(ctx context.Context, p, site, request, reason string, actor uint64) error {
	if !s.enabled(p, site) {
		return giftcardenums.Err(giftcardenums.Missing)
	}
	if actor == 0 || strings.TrimSpace(reason) == "" || utf8.RuneCountInString(reason) > 250 || uuid.Validate(request) != nil || uuid.Validate(p) != nil || uuid.Validate(site) != nil {
		return giftcardenums.Err(giftcardenums.Invalid)
	}
	projects, err := s.projects.List(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(projects, func(v projectcontract.ProjectResp) bool { return v.ID == p }) {
		return giftcardenums.Err(giftcardenums.Missing)
	}
	row, err := s.sites.GetSite(ctx, p, site)
	if err != nil {
		return err
	}
	if row == nil || row.ID != site {
		return giftcardenums.Err(giftcardenums.Missing)
	}
	return nil
}
func (s *Service) Issue(ctx context.Context, q *giftcarddto.IssueReq, actor uint64) error {
	if err := s.writeScope(ctx, q.ProjectID, q.SiteID, q.RequestID, q.Reason, actor); err != nil {
		return err
	}
	amount, ok := money.ParseYuanToCents(q.Amount)
	name, currency := strings.TrimSpace(q.Name), strings.ToUpper(q.Currency)
	if !ok || amount < 1 || q.UserID == 0 || name == "" || utf8.RuneCountInString(name) > 60 || q.Days < 1 || q.Days > 3650 || !slices.Contains(currencies, currency) {
		return giftcardenums.Err(giftcardenums.Invalid)
	}
	customer, err := s.users.GetBasic(ctx, q.UserID)
	if err != nil {
		return err
	}
	if customer == nil || customer.Status != 1 {
		return giftcardenums.Err(giftcardenums.Invalid)
	}
	return s.m.Transaction(ctx, q.ProjectID, func(tx *gorm.DB) error {
		now := time.Now().UTC()
		c := &giftcardmodel.Card{ID: q.RequestID, ProjectID: q.ProjectID, SiteID: q.SiteID, UserID: q.UserID, Name: name, Currency: currency, Balance: amount, Funded: amount, ExpiresAt: now.AddDate(0, 0, q.Days), CreateTime: now, UpdateTime: now}
		e := giftcardmodel.Entry{ID: q.RequestID, ProjectID: q.ProjectID, SiteID: q.SiteID, CardID: c.ID, Kind: "issue", OperatorID: actor, Days: q.Days, Reason: strings.TrimSpace(q.Reason), Delta: amount, BalanceAfter: amount, CreateTime: now}
		inserted, err := s.m.CreateTx(tx, c)
		if err != nil {
			return err
		}
		if inserted {
			return s.m.RecordTx(tx, &e)
		}
		old, err := s.m.LockTx(tx, q.ProjectID, q.SiteID, c.ID)
		if err != nil {
			return err
		}
		if old == nil || old.UserID != c.UserID || old.Name != name || old.Currency != currency {
			return giftcardenums.Err(giftcardenums.Conflict)
		}
		prev, err := s.m.EntryTx(tx, q.ProjectID, q.SiteID, e.ID)
		if err != nil {
			return err
		}
		if !sameWrite(prev, e) {
			return giftcardenums.Err(giftcardenums.Conflict)
		}
		return nil
	})
}
func sameWrite(prev *giftcardmodel.Entry, e giftcardmodel.Entry) bool {
	return prev != nil && prev.CardID == e.CardID && prev.Kind == e.Kind && prev.OperatorID == e.OperatorID && prev.Reason == e.Reason && prev.Days == e.Days && prev.Delta == e.Delta
}
func (s *Service) Change(ctx context.Context, q *giftcarddto.ChangeReq, actor uint64) error {
	if err := s.writeScope(ctx, q.ProjectID, q.SiteID, q.RequestID, q.Reason, actor); err != nil {
		return err
	}
	if uuid.Validate(q.CardID) != nil {
		return giftcardenums.Err(giftcardenums.Invalid)
	}
	e := giftcardmodel.Entry{ID: q.RequestID, ProjectID: q.ProjectID, SiteID: q.SiteID, CardID: q.CardID, Kind: q.Action, OperatorID: actor, Days: q.Days, Reason: strings.TrimSpace(q.Reason)}
	if q.Action == "top_up" {
		amount, ok := money.ParseYuanToCents(q.Amount)
		if !ok || amount < 1 {
			return giftcardenums.Err(giftcardenums.Invalid)
		}
		e.Delta = amount
	} else if q.Amount != "" {
		return giftcardenums.Err(giftcardenums.Invalid)
	}
	if q.Action != "extend" && q.Days != 0 {
		return giftcardenums.Err(giftcardenums.Invalid)
	}
	return s.m.Transaction(ctx, q.ProjectID, func(tx *gorm.DB) error {
		c, err := s.m.LockTx(tx, q.ProjectID, q.SiteID, q.CardID)
		if err != nil {
			return err
		}
		if c == nil {
			return giftcardenums.Err(giftcardenums.Missing)
		}
		prev, err := s.m.EntryTx(tx, q.ProjectID, q.SiteID, q.RequestID)
		if err != nil {
			return err
		}
		if prev != nil {
			if sameWrite(prev, e) {
				return nil
			}
			return giftcardenums.Err(giftcardenums.Conflict)
		}
		now := time.Now().UTC()
		switch q.Action {
		case "top_up":
			// 限制累计注资而非当前余额，确保未退部分始终有足够的回冲空间。
			if c.Frozen || !now.Before(c.ExpiresAt) || e.Delta > math.MaxInt64-c.Funded {
				return giftcardenums.Err(giftcardenums.Conflict)
			}
			c.Funded += e.Delta
		case "freeze", "unfreeze":
			freeze := q.Action == "freeze"
			if c.Frozen == freeze {
				return giftcardenums.Err(giftcardenums.Conflict)
			}
			c.Frozen = freeze
		case "extend":
			if q.Days < 1 || q.Days > 3650 {
				return giftcardenums.Err(giftcardenums.Invalid)
			}
			base := c.ExpiresAt
			if base.Before(now) {
				base = now
			}
			c.ExpiresAt = base.AddDate(0, 0, q.Days)
			if c.ExpiresAt.After(now.AddDate(0, 0, 7300)) {
				return giftcardenums.Err(giftcardenums.Invalid)
			}
		default:
			return giftcardenums.Err(giftcardenums.Invalid)
		}
		return s.book(tx, c, e, now)
	})
}
func (s *Service) book(tx *gorm.DB, c *giftcardmodel.Card, e giftcardmodel.Entry, now time.Time) error {
	c.Balance += e.Delta
	c.UpdateTime = now
	e.CreateTime = now
	e.BalanceAfter = c.Balance
	if err := s.m.RecordTx(tx, &e); err != nil {
		return err
	}
	return s.m.UpdateTx(tx, c)
}

func (s *Service) Choices(ctx context.Context, p, site string, user uint64, currency string, total int64) ([]giftcardcontract.Choice, error) {
	if p == "" || site == "" || user == 0 || total <= 0 || !s.enabled(p, site) {
		return nil, nil
	}
	cards, err := s.m.Available(ctx, p, site, user, strings.ToUpper(currency), total, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	out := make([]giftcardcontract.Choice, 0, len(cards))
	for _, c := range cards {
		out = append(out, giftcardcontract.Choice{ID: c.ID, Name: c.Name})
	}
	return out, nil
}
func (s *Service) lockSettlement(tx *gorm.DB, in giftcardcontract.Settlement) (*giftcardmodel.Card, error) {
	if tx == nil || in.OrderID == 0 || in.OrderNo == "" || in.Total <= 0 || in.UserID == 0 || in.SiteID == "" || uuid.Validate(in.CardID) != nil {
		return nil, giftcardenums.Err(giftcardenums.Unavailable)
	}
	c, err := s.m.LockTx(tx, in.ProjectID, in.SiteID, in.CardID)
	if err != nil {
		return nil, err
	}
	if c == nil || c.UserID != in.UserID || c.Currency != in.Currency {
		return nil, giftcardenums.Err(giftcardenums.Unavailable)
	}
	return c, nil
}

// ChargeTx 与建单同事务，直接完成全额扣款。无外部网关等待期，回滚同时释放库存和额度。
func (s *Service) ChargeTx(ctx context.Context, tx *gorm.DB, in giftcardcontract.Settlement) (string, string, error) {
	c, err := s.lockSettlement(tx, in)
	if err != nil {
		return "", "", err
	}
	now := time.Now().UTC()
	if !s.enabled(in.ProjectID, in.SiteID) || c.Frozen || !now.Before(c.ExpiresAt) || c.Balance < in.Total {
		return "", "", giftcardenums.Err(giftcardenums.Unavailable)
	}
	e := giftcardmodel.Entry{ID: uuid.NewString(), ProjectID: c.ProjectID, SiteID: c.SiteID, CardID: c.ID, Kind: "charge", OrderID: &in.OrderID, OrderNo: in.OrderNo, Delta: -in.Total}
	if err := s.book(tx, c, e, now); err != nil {
		return "", "", err
	}
	return e.ID, c.Name, nil
}

// RefundTx 以订单累计已退原币金额为目标。冻结或到期只禁止消费，不阻止原卡收回退款。
func (s *Service) RefundTx(ctx context.Context, tx *gorm.DB, in giftcardcontract.Settlement) error {
	c, err := s.lockSettlement(tx, in)
	if err != nil {
		return err
	}
	totals, err := s.m.OrderTotalsTx(tx, c, in.OrderID)
	if err != nil {
		return err
	}
	if totals.Charged != in.Total || in.Refunded > totals.Charged || in.Refunded < totals.Refunded {
		return giftcardenums.Err(giftcardenums.Conflict)
	}
	delta := in.Refunded - totals.Refunded
	if delta == 0 {
		return nil
	}
	if delta > c.Funded-c.Balance {
		return giftcardenums.Err(giftcardenums.Conflict)
	}
	e := giftcardmodel.Entry{ID: uuid.NewString(), ProjectID: c.ProjectID, SiteID: c.SiteID, CardID: c.ID, Kind: "refund", OrderID: &in.OrderID, OrderNo: in.OrderNo, Delta: delta}
	return s.book(tx, c, e, time.Now().UTC())
}
