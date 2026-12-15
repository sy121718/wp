package orderservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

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

// GetOrderNotifySettings 读订单通知设置；无行给默认映射。
func (s *Service) GetOrderNotifySettings(ctx context.Context, projectID string) (*orderdto.OrderNotifySettingsResp, error) {
	out := defaultOrderNotifySettings()
	if s == nil || s.orders == nil || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	row, err := s.orders.GetNotifySettings(ctx, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return out, nil
		}
		return nil, err
	}
	out.PendingTemplate = row.PendingTpl
	out.PaidTemplate = row.PaidTpl
	out.ProcessingTemplate = row.ProcessingTpl
	out.ShippedTemplate = row.ShippedTpl
	out.CompletedTemplate = row.CompletedTpl
	out.CancelledTemplate = row.CancelledTpl
	out.RefundedTemplate = row.RefundedTpl
	out.NoteTemplate = row.NoteTpl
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
	now := time.Now().UTC()
	row := &ordermodel.NotifySettingsEntity{
		ID: uuid.NewString(), ProjectID: projectID,
		PendingTpl: cleanNotifyTemplate(in.PendingTemplate), PaidTpl: cleanNotifyTemplate(in.PaidTemplate),
		ProcessingTpl: cleanNotifyTemplate(in.ProcessingTemplate), ShippedTpl: cleanNotifyTemplate(in.ShippedTemplate),
		CompletedTpl: cleanNotifyTemplate(in.CompletedTemplate), CancelledTpl: cleanNotifyTemplate(in.CancelledTemplate),
		RefundedTpl: cleanNotifyTemplate(in.RefundedTemplate), NoteTpl: cleanNotifyTemplate(in.NoteTemplate),
		CreateTime: now, UpdateTime: now,
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.orders.UpsertNotifySettingsTx(ctx, tx, row); err != nil {
			return err
		}
		return s.orders.InsertOrderSettingAuditTx(ctx, tx, projectID, "order_notify", operatorID, operatorName, now)
	})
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
