package orderservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
)

type orderNotifyTemplatesPayload struct {
	PendingTemplate    string `json:"pending_template"`
	PaidTemplate       string `json:"paid_template"`
	ProcessingTemplate string `json:"processing_template"`
	ShippedTemplate    string `json:"shipped_template"`
	CompletedTemplate  string `json:"completed_template"`
	CancelledTemplate  string `json:"cancelled_template"`
	RefundedTemplate   string `json:"refunded_template"`
	NoteTemplate       string `json:"note_template"`
}

// defaultOrderNotifySettings 是无设置行时的默认「状态 → 模板」映射。
func defaultOrderNotifySettings() *orderdto.OrderNotifySettingsResp {
	return &orderdto.OrderNotifySettingsResp{
		PendingTemplate: "", PaidTemplate: "order_confirmed",
		ProcessingTemplate: "", ShippedTemplate: "order_shipped",
		CompletedTemplate: "", CancelledTemplate: "",
		RefundedTemplate: "order_refunded", NoteTemplate: "",
	}
}

func cleanNotifyTemplate(raw string) string {
	v := strings.TrimSpace(raw)
	if len(v) > 64 {
		v = v[:64]
	}
	return v
}

// GetOrderNotifySettings 读订单通知设置；无行或未配置通知模板时给默认映射。
func (s *Service) GetOrderNotifySettings(ctx context.Context, projectID string) (*orderdto.OrderNotifySettingsResp, error) {
	out := defaultOrderNotifySettings()
	pid := strings.TrimSpace(projectID)
	if s == nil || s.orders == nil || pid == "" {
		return out, nil
	}
	now := time.Now()
	s.settingsMu.RLock()
	if entry, ok := s.notifySettingsCache[pid]; ok && now.Before(entry.expires) {
		v := entry.val
		s.settingsMu.RUnlock()
		return &v, nil
	}
	s.settingsMu.RUnlock()
	row, err := s.orders.GetSettings(ctx, pid)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	} else {
		var rawMap map[string]any
		if len(row.NotifyTemplates) > 0 && json.Unmarshal(row.NotifyTemplates, &rawMap) == nil && len(rawMap) > 0 {
			var p orderNotifyTemplatesPayload
			if json.Unmarshal(row.NotifyTemplates, &p) == nil {
				out.PendingTemplate = p.PendingTemplate
				out.PaidTemplate = p.PaidTemplate
				out.ProcessingTemplate = p.ProcessingTemplate
				out.ShippedTemplate = p.ShippedTemplate
				out.CompletedTemplate = p.CompletedTemplate
				out.CancelledTemplate = p.CancelledTemplate
				out.RefundedTemplate = p.RefundedTemplate
				out.NoteTemplate = p.NoteTemplate
			}
		}
	}
	s.settingsMu.Lock()
	if s.notifySettingsCache == nil {
		s.notifySettingsCache = make(map[string]cachedOrderNotifySettings)
	}
	s.notifySettingsCache[pid] = cachedOrderNotifySettings{val: *out, expires: now.Add(orderSettingsCacheTTL)}
	s.settingsMu.Unlock()
	return out, nil
}

// SaveOrderNotifySettings 保存订单通知设置并写设置审计。
func (s *Service) SaveOrderNotifySettings(ctx context.Context, projectID string, in *orderdto.OrderNotifySettingsResp,
	operatorID, operatorName string) error {
	if in == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return orderenums.Err(orderenums.ErrProjectRequired)
	}
	payload := orderNotifyTemplatesPayload{
		PendingTemplate:    cleanNotifyTemplate(in.PendingTemplate),
		PaidTemplate:       cleanNotifyTemplate(in.PaidTemplate),
		ProcessingTemplate: cleanNotifyTemplate(in.ProcessingTemplate),
		ShippedTemplate:    cleanNotifyTemplate(in.ShippedTemplate),
		CompletedTemplate:  cleanNotifyTemplate(in.CompletedTemplate),
		CancelledTemplate:  cleanNotifyTemplate(in.CancelledTemplate),
		RefundedTemplate:   cleanNotifyTemplate(in.RefundedTemplate),
		NoteTemplate:       cleanNotifyTemplate(in.NoteTemplate),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.orders.UpsertNotifyTemplatesTx(ctx, tx, projectID, raw, now); err != nil {
			return err
		}
		return s.orders.InsertOrderSettingAuditTx(ctx, tx, projectID, "order_notify", operatorID, operatorName, now)
	}); err != nil {
		return err
	}
	s.settingsMu.Lock()
	delete(s.notifySettingsCache, projectID)
	s.settingsMu.Unlock()
	return nil
}

// OrderNotifyTemplateOptions 交可选的通知模板清单（来自 mail 模板库，按 key 去重）。
func (s *Service) OrderNotifyTemplateOptions(ctx context.Context) []*orderdto.OrderNotifyTemplateOption {
	out := []*orderdto.OrderNotifyTemplateOption{}
	if s == nil || s.mail == nil {
		return out
	}
	list, err := s.mail.ListTemplates(ctx, "")
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, t := range list {
		if t == nil || strings.TrimSpace(t.TemplateKey) == "" || seen[t.TemplateKey] {
			continue
		}
		seen[t.TemplateKey] = true
		name := t.Name
		if name == "" {
			name = t.TemplateKey
		}
		out = append(out, &orderdto.OrderNotifyTemplateOption{Key: t.TemplateKey, Name: name})
	}
	return out
}

// notifyTemplateOf 按订单状态从设置取模板 key（空串 = 不发）。
func notifyTemplateOf(st *orderdto.OrderNotifySettingsResp, status string) string {
	if st == nil {
		st = defaultOrderNotifySettings()
	}
	switch status {
	case ordermodel.OrderStatusPending:
		return st.PendingTemplate
	case ordermodel.OrderStatusPaid:
		return st.PaidTemplate
	case ordermodel.OrderStatusReadyToShip, ordermodel.OrderStatusPartialShipped, ordermodel.OrderStatusReshipping:
		return st.ProcessingTemplate
	case ordermodel.OrderStatusShipped:
		return st.ShippedTemplate
	case ordermodel.OrderStatusCompleted:
		return st.CompletedTemplate
	case ordermodel.OrderStatusCancelled:
		return st.CancelledTemplate
	case ordermodel.OrderStatusRefunded:
		return st.RefundedTemplate
	}
	return ""
}
