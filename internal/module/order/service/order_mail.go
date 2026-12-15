package orderservice

import (
	"context"
	"strings"

	mailcontract "go_wp/internal/module/mail/contract"
)

// notifyOrderStatusMail 在订单进入某状态后给客户发对应模板邮件；
// 「状态 → 模板」读工程自己的订单通知设置（空串 = 该状态不发），读设置失败则不发。
func (s *Service) notifyOrderStatusMail(ctx context.Context, projectID string, orderID uint64, status string) {
	if s == nil || s.mail == nil {
		return
	}
	st, err := s.GetOrderNotifySettings(ctx, projectID)
	if err != nil {
		return
	}
	s.sendOrderMail(ctx, projectID, orderID, notifyTemplateOf(st, status), nil)
}

// sendOrderMail 给订单客户发模板邮件（best-effort：未接 mail、无客户邮箱、读单或发信失败都不影响订单主流程）。
func (s *Service) sendOrderMail(ctx context.Context, projectID string, orderID uint64, key string, extra map[string]any) {
	if s == nil || s.mail == nil || projectID == "" || orderID == 0 || key == "" {
		return
	}
	e, err := s.orders.GetBasic(ctx, projectID, orderID)
	if err != nil || e == nil {
		return
	}
	to := strings.TrimSpace(e.CustomerEmail)
	if to == "" {
		return
	}
	vars := map[string]any{
		"name": e.CustomerName, "site_name": "", "order_no": e.OrderNo,
		"order_url": "/orders/" + e.OrderNo, "cancel_reason": e.CancelReason,
	}
	for k, v := range extra {
		vars[k] = v
	}
	_, _ = s.mail.SendTemplate(ctx, &mailcontract.SendTemplateReq{
		TemplateKey: key, To: to, Vars: vars, Purpose: "transactional",
	})
}
