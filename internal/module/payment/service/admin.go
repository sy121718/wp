package paymentservice

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
	"go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

// AdminData 提供工程选择、通道设置和运营列表事实。
type AdminData struct {
	Query        *paymentdto.AdminQuery
	Projects     []projectcontract.ProjectResp
	Drivers      []outbound.DriverSpec
	Channels     []ChannelView
	Selected     ChannelView
	Transactions []TransactionView
	Logs         []model.WebhookLog
	// Detail 是单条只读详情（流水 / 回调日志），由 Detail 分支填充。
	Detail         *AdminDetail
	Total          int64
	Pagination     pagination.Page
	Previous, Next int
	// Start / End 是本页记录的序号区间（1 起）；Total 为 0 时两者都是 0。
	Start, End int64
}

// TransactionView 附带按币种小数位格式化后的金额文本，避免非两位小数币种显示错误。
type TransactionView struct {
	model.Transaction
	AmountText   string
	FeeFixedText string
}

func newTransactionView(row model.Transaction) TransactionView {
	return TransactionView{
		Transaction:  row,
		AmountText:   outbound.FormatDecimal(row.AmountMinor, row.Currency),
		FeeFixedText: outbound.FormatDecimal(row.FeeFixedCents, row.Currency),
	}
}

// AdminDetail 是单条流水的只读详情：两种记录共用一份形状，
// 模板按 Kind 分支决定显示哪些行，Go 侧不再各造一套。
type AdminDetail struct {
	// Kind 取 transaction | webhook。
	Kind        string
	Transaction TransactionView
	Webhook     model.WebhookLog
}

// ChannelView 只公开配置值和已经设置的密钥掩码。
type ChannelView struct {
	Code, Driver, Title, Mode, Description, IconURL string
	// LabelKey 是该渠道标题的词条 key（模板用 t(LabelKey, Title) 取词，缺词回落 Title）。
	LabelKey                            string
	Enabled                             bool
	Sort, FeeRateBPS                    int
	MinAmount, MaxAmount, FeeFixedCents int64
	Currencies                          []string
	Fields                              []ChannelField
}

// ChannelField 描述单个表单项及其可公开值。
type ChannelField struct {
	outbound.ConfigField
	Value string
}

func channelView(row model.Channel, fields []outbound.ConfigField, secrets map[string]string) ChannelView {
	out := ChannelView{Code: row.Code, Driver: row.Driver, Title: row.Title, Mode: row.Mode, Description: row.Description, IconURL: row.IconURL, Enabled: row.Enabled, Sort: row.Sort, FeeRateBPS: row.FeeRateBPS, MinAmount: row.MinAmount, MaxAmount: row.MaxAmount, FeeFixedCents: row.FeeFixedCents, Currencies: row.SupportedCurrencies}
	for _, field := range fields {
		value, _ := row.PublicConfig[field.Key].(string)
		if value == "" {
			value = field.Default
		}
		if field.Secret {
			value = ""
			if secrets[field.Key] != "" {
				value = "********"
			}
		}
		out.Fields = append(out.Fields, ChannelField{ConfigField: field, Value: value})
	}
	return out
}

// Admin 读取后台页面所需业务数据。
func (s *Service) Admin(ctx context.Context, q *paymentdto.AdminQuery, projects []projectcontract.ProjectResp, kind string) (*AdminData, error) {
	if kind == "form" && strings.TrimSpace(q.ProjectID) == "" {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	q.ProjectID = projectcontract.PickSelected(q.ProjectID, projects)
	q.Page = max(1, q.Page)
	out := &AdminData{Query: q, Projects: projects}
	if q.ProjectID == "" {
		return out, nil
	}
	if kind == "form" {
		return s.channelForm(ctx, out)
	}
	if kind == "settings" {
		return s.adminSettings(ctx, out)
	}
	err := s.store.Transaction(ctx, q.ProjectID, func(tx *gorm.DB) error {
		resolve := pagination.ByPage(q.Page, 25)
		var err error
		if kind == "transactions" {
			rows, total, lerr := s.store.ListTransactionsTx(tx, q.ProjectID, q.OrderNo, q.Code, q.Status, resolve)
			out.Total, err = total, lerr
			out.Transactions = make([]TransactionView, 0, len(rows))
			for _, row := range rows {
				out.Transactions = append(out.Transactions, newTransactionView(row))
			}
		} else {
			out.Logs, out.Total, err = s.store.ListWebhookLogsTx(tx, q.ProjectID, q.OrderNo, q.Driver, resolve)
		}
		if err != nil {
			return err
		}
		p := pagination.NewPage(out.Total, q.Page, 25)
		out.Pagination = p
		q.Page = p.Page
		out.Previous, out.Next = p.PrevPage, p.NextPage
		out.Start, out.End = int64(p.Start), int64(p.End)
		return nil
	})
	return out, err
}

// Detail 读单条流水 / 回调日志（后台只读详情抽屉）。
// 工程作用域由事务内的 RLS 与显式 project_id 条件双重限定，id 不跨工程可见。
func (s *Service) Detail(ctx context.Context, projectID, kind, id string) (*AdminDetail, error) {
	if _, err := uuid.Parse(strings.TrimSpace(projectID)); err != nil {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	if _, err := uuid.Parse(strings.TrimSpace(id)); err != nil {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	out := &AdminDetail{Kind: kind}
	err := s.store.Transaction(ctx, projectID, func(tx *gorm.DB) error {
		var err error
		switch kind {
		case "transaction":
			row, lerr := s.store.TransactionByIDTx(tx, projectID, id, false)
			err = lerr
			if err == nil {
				out.Transaction = newTransactionView(row)
			}
		case "webhook":
			out.Webhook, err = s.store.WebhookLogByIDTx(tx, projectID, id)
		default:
			return paymentenums.Err(paymentenums.Invalid)
		}
		return err
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, paymentenums.Err(paymentenums.Missing)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) adminSettings(ctx context.Context, out *AdminData) (*AdminData, error) {
	for _, g := range s.gateways {
		out.Drivers = append(out.Drivers, g.Spec())
	}
	slices.SortFunc(out.Drivers, func(a, b outbound.DriverSpec) int { return strings.Compare(a.Driver, b.Driver) })
	rows, err := s.store.Channels(ctx, out.Query.ProjectID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		view := channelView(row, nil, nil)
		// 渠道标题走词条：Wintopay 的卡支付与跳转支付共用一个 driver 前缀，
		// 只有 label key 能把它们说清（见 payment.json 的 wtpcard / wtpredir）。
		if g := s.gateways[row.Driver]; g != nil {
			view.LabelKey = g.Spec().LabelKey
		}
		out.Channels = append(out.Channels, view)
	}
	return out, nil
}

func (s *Service) channelForm(ctx context.Context, out *AdminData) (*AdminData, error) {
	if out.Query.Code != "" {
		if out.Query.Driver != "" {
			return nil, paymentenums.Err(paymentenums.Invalid)
		}
		row, err := s.savedChannel(ctx, out.Query.ProjectID, out.Query.Code)
		if err != nil {
			return nil, err
		}
		g := s.gateways[row.Driver]
		if g == nil {
			return nil, paymentenums.Err(paymentenums.Invalid)
		}
		cfg, err := s.runtime(row)
		if err != nil {
			return nil, err
		}
		out.Selected = channelView(row, g.Spec().Fields, cfg.Secrets)
		return out, nil
	}
	g := s.gateways[out.Query.Driver]
	if g == nil {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	spec := g.Spec()
	code := spec.Driver
	if code == "external_app" {
		code = ""
	}
	out.Selected = channelView(model.Channel{Code: code, Driver: spec.Driver, Title: spec.Title, Mode: "sandbox", Sort: 100}, spec.Fields, nil)
	return out, nil
}

// TestConnection 使用已保存的通道配置检查网关。
func (s *Service) TestConnection(ctx context.Context, project, code string) error {
	row, err := s.savedChannel(ctx, project, code)
	if err != nil {
		return err
	}
	cfg, err := s.runtime(row)
	if err != nil {
		return err
	}
	g := s.gateways[row.Driver]
	if g == nil || g.TestConnection(ctx, cfg) != nil {
		return paymentenums.Err(paymentenums.Unavailable)
	}
	return nil
}

func (s *Service) savedChannel(ctx context.Context, project, code string) (model.Channel, error) {
	var row model.Channel
	err := s.store.Transaction(ctx, project, func(tx *gorm.DB) error {
		var err error
		row, err = s.store.ChannelTx(tx, project, code, false)
		return err
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, paymentenums.Err(paymentenums.Missing)
	}
	return row, err
}
