package purchasedto

import (
	"strconv"
	"strings"

	purchaseenums "go_wp/internal/module/purchase/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/bulkids"
)

type SourceFormReq struct {
	ProjectID       string `form:"projectId"`
	ID              string `form:"id"`
	Code            string `form:"code"`
	Name            string `form:"name"`
	Type            string `form:"type"`
	Status          string `form:"status"`
	RelatedParty    string `form:"relatedParty"`
	SettlePrice     string `form:"settlePrice"`
	Sort            string `form:"sort"`
	Config          string `form:"config"`
	PaymentTermDays string `form:"paymentTermDays"`
	DefaultCurrency string `form:"defaultCurrency"`
	ContactName     string `form:"contactName"`
	ContactPhone    string `form:"contactPhone"`
}

func (r *SourceFormReq) Related() *bool {
	switch strings.ToLower(strings.TrimSpace(r.RelatedParty)) {
	case "true", "1":
		yes := true
		return &yes
	case "false", "0":
		no := false
		return &no
	default:
		return nil
	}
}

func (r *SourceFormReq) Settle() (*float64, error) {
	raw := strings.TrimSpace(r.SettlePrice)
	if raw == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, purchaseenums.Err(purchaseenums.ErrSourceSettleInvalid)
	}
	return &parsed, nil
}

func (r *SourceFormReq) ConfigValue() json.RawMessage {
	raw := strings.TrimSpace(r.Config)
	if raw == "" {
		return nil
	}
	return json.RawMessage(raw)
}

func (r *SourceFormReq) paymentTerm() (int, error) {
	raw := strings.TrimSpace(r.PaymentTermDays)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	return n, nil
}

func (r *SourceFormReq) CreateReq() (*CreateSourceReq, error) {
	price, err := r.Settle()
	if err != nil {
		return nil, err
	}
	days, err := r.paymentTerm()
	if err != nil {
		return nil, err
	}
	return &CreateSourceReq{
		PaymentTermDays: days, DefaultCurrency: r.DefaultCurrency, ContactName: r.ContactName, ContactPhone: r.ContactPhone,
		ProjectID:    strings.TrimSpace(r.ProjectID),
		Code:         strings.TrimSpace(r.Code),
		Name:         strings.TrimSpace(r.Name),
		Type:         strings.TrimSpace(r.Type),
		Status:       strings.TrimSpace(r.Status),
		RelatedParty: r.Related(),
		Config:       r.ConfigValue(),
		Sort:         formInt(r.Sort, 0),
		SettlePrice:  price,
	}, nil
}

func (r *SourceFormReq) UpdateReq() (*UpdateSourceReq, error) {
	code, name := strings.TrimSpace(r.Code), strings.TrimSpace(r.Name)
	sourceType, status := strings.TrimSpace(r.Type), strings.TrimSpace(r.Status)
	sort := formInt(r.Sort, 0)
	days, err := r.paymentTerm()
	if err != nil {
		return nil, err
	}
	req := &UpdateSourceReq{
		ProjectID:       strings.TrimSpace(r.ProjectID),
		PaymentTermDays: &days, DefaultCurrency: &r.DefaultCurrency, ContactName: &r.ContactName, ContactPhone: &r.ContactPhone,
		ID:           strings.TrimSpace(r.ID),
		Code:         &code,
		Name:         &name,
		Type:         &sourceType,
		Status:       &status,
		Sort:         &sort,
		RelatedParty: r.Related(),
		Config:       r.ConfigValue(),
	}
	price, err := r.Settle()
	if err != nil {
		return nil, err
	}
	if price == nil {
		req.ClearSettlePrice = true
	} else {
		req.SettlePrice = price
	}
	return req, nil
}

// SourceDeleteFormReq 必须带工程：模板会提交页面当前选中的工程，
// service 按它做 FORCE 作用域与归属探测；只收 id 会把选中工程静默丢掉，
// 退化成「整个账号下唯一工程的猜测」。
type SourceDeleteFormReq struct {
	ID        string `form:"id"`
	ProjectID string `form:"projectId"`
}

type SourceBulkFormReq struct {
	ProjectID string   `form:"projectId"`
	IDs       []string `form:"ids"`
}

// Validate 按去重后的数量拒绝超限提交，原始 ID 顺序交给服务处理。
func (r *SourceBulkFormReq) Validate() error {
	_, err := bulkids.Normalize(r.IDs)
	return err
}
