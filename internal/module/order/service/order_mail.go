package orderservice

import (
	"context"
	"strings"

	mailcontract "go_wp/internal/module/mail/contract"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
	"go_wp/pkg/seo"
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
	key := notifyTemplateOf(st, status)
	if key == "" {
		return
	}
	s.sendOrderMail(ctx, projectID, orderID, key, nil)
}

// notifyOrderStatusMailHead 复用内存中的订单头发送状态通知邮件，省去重复查库。
func (s *Service) notifyOrderStatusMailHead(ctx context.Context, head *ordermodel.OrderEntity, status string) {
	if s == nil || s.mail == nil || head == nil || head.ID == 0 || head.ProjectID == "" {
		return
	}
	st, err := s.GetOrderNotifySettings(ctx, head.ProjectID)
	if err != nil {
		return
	}
	key := notifyTemplateOf(st, status)
	if key == "" {
		return
	}
	to := strings.TrimSpace(head.CustomerEmail)
	if to == "" {
		return
	}
	vars := buildOrderMailVars(s.orderMailSiteName(ctx, head.ProjectID), head.OrderNo, head.CustomerName, head.CancelReason, nil)
	if _, merr := s.mail.SendTemplate(ctx, &mailcontract.SendTemplateReq{
		TemplateKey: key, To: to, Vars: vars, Purpose: "transactional",
	}); merr != nil {
		logger.Scene("order").With("project_id", head.ProjectID).With("order_id", head.ID).With("template_key", key).Error(merr, "发送订单状态通知邮件失败")
	}
}

func (s *Service) orderMailSiteName(ctx context.Context, projectID string) string {
	r, ok := s.projects.(projectcontract.ProjectReader)
	if !ok || r == nil || strings.TrimSpace(projectID) == "" {
		return ""
	}
	p, err := r.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil || p == nil {
		return ""
	}
	if name := strings.TrimSpace(projectcontract.ParseSiteSettings(p.Settings).SiteName); name != "" {
		return name
	}
	return strings.TrimSpace(p.Name)
}

func buildOrderMailVars(siteName, orderNo, customerName, cancelReason string, extra map[string]any) map[string]any {
	orderURL := "/orders/" + orderNo
	if base := seo.SiteBaseURL(); base != "" {
		orderURL = base + orderURL
	}
	vars := map[string]any{
		"name":          customerName,
		"site_name":     siteName,
		"order_no":      orderNo,
		"order_url":     orderURL,
		"cancel_reason": cancelReason,
	}
	for k, v := range extra {
		vars[k] = v
	}
	return vars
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
	vars := buildOrderMailVars(s.orderMailSiteName(ctx, projectID), e.OrderNo, e.CustomerName, e.CancelReason, extra)
	if _, merr := s.mail.SendTemplate(ctx, &mailcontract.SendTemplateReq{
		TemplateKey: key, To: to, Vars: vars, Purpose: "transactional",
	}); merr != nil {
		logger.Scene("order").With("project_id", projectID).With("order_id", orderID).With("template_key", key).Error(merr, "发送订单通知邮件失败")
	}
}
