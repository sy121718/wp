package paymentservice

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
	mockdriver "go_wp/internal/module/payment/outbound/drivers/mock"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
)

func (s *Service) mockSigningKey(c model.Channel) string {
	base := strings.TrimSpace(s.secret)
	if base == "" {
		return ""
	}
	return mockdriver.Sign(base, []byte("mock-channel:"+c.ProjectID+":"+c.ID))
}

func (s *Service) signMockAction(c model.Channel, row model.Transaction) string {
	msg := fmt.Sprintf("%s|%s|%s|%s|%s|%d", c.ProjectID, c.Code, row.ID, row.OrderNo, row.Currency, row.AmountMinor)
	return mockdriver.Sign(s.mockSigningKey(c), []byte(msg))
}

func (s *Service) loadMockTx(ctx context.Context, host *projectcontract.HostBinding, project, code, ref string) (model.Channel, model.Transaction, error) {
	var channel model.Channel
	var row model.Transaction
	// 只有服务内部的即时模拟支付无需访客 Host，公开入口始终按值传入归属。
	if host != nil && (host.ProjectID != project || host.SiteID == "" || s.ledger == nil) {
		return channel, row, paymentenums.Err(paymentenums.Missing)
	}
	if _, err := uuid.Parse(project); err != nil {
		return channel, row, paymentenums.Err(paymentenums.Invalid)
	}
	if _, err := uuid.Parse(ref); err != nil {
		return channel, row, paymentenums.Err(paymentenums.Missing)
	}
	if releaseRuntime() || strings.TrimSpace(s.secret) == "" {
		return channel, row, paymentenums.Err(paymentenums.Missing)
	}
	err := s.store.Transaction(ctx, project, func(tx *gorm.DB) error {
		var err error
		channel, err = s.store.ChannelTx(tx, project, code, false)
		if err != nil {
			return err
		}
		if channel.Driver != "mock" || !channel.Enabled {
			return gorm.ErrRecordNotFound
		}
		row, err = s.store.ReturnTransactionTx(tx, project, code, ref)
		if err != nil || host == nil {
			return err
		}
		match, err := s.ledger.PaymentOrderAtSite(tx.Statement.Context, project, host.SiteID, row.OrderID)
		if err != nil {
			return err
		}
		if !match {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return channel, row, paymentenums.Err(paymentenums.Missing)
	}
	if err != nil {
		return channel, row, err
	}
	return channel, row, nil
}

// MockCashier 读取站内模拟收银台展示信息（仅 mock 驱动且已启用时可读）。
func (s *Service) MockCashier(ctx context.Context, host projectcontract.HostBinding, project, code, ref string) (*paymentdto.MockCashierResp, error) {
	channel, row, err := s.loadMockTx(ctx, &host, project, code, ref)
	if err != nil {
		return nil, err
	}
	instructions, _ := channel.PublicConfig["instructions"].(string)
	status := row.Status
	if row.ErrorCode == "manual_review" {
		status = "pending"
	}
	return &paymentdto.MockCashierResp{
		ProjectID:      row.ProjectID,
		ChannelCode:    channel.Code,
		ChannelTitle:   channel.Title,
		Ref:            row.ID,
		OrderNo:        row.OrderNo,
		Currency:       row.Currency,
		AmountMinor:    row.AmountMinor,
		AmountText:     outbound.FormatDecimal(row.AmountMinor, row.Currency),
		Status:         status,
		Instructions:   instructions,
		AlreadySettled: row.Status == "succeeded",
		ConfirmSig:     s.signMockAction(channel, row),
	}, nil
}

// CompleteMockPayment 校验站内模拟收银台提交并通过标准 HandleWebhook 通道落账。
func (s *Service) CompleteMockPayment(ctx context.Context, host projectcontract.HostBinding, in *paymentdto.MockCompleteReq) (*paymentdto.ReturnReceipt, error) {
	if in == nil {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	return s.completeMockInternal(ctx, &host, in.ProjectID, in.ChannelCode, in.Ref, in.Outcome, in.ConfirmSig)
}

func (s *Service) completeMockInternal(ctx context.Context, host *projectcontract.HostBinding, project, code, ref, outcome, sig string) (*paymentdto.ReturnReceipt, error) {
	channel, row, err := s.loadMockTx(ctx, host, project, code, ref)
	if err != nil {
		return nil, err
	}
	if host != nil {
		want := s.signMockAction(channel, row)
		if sig == "" || !hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(sig))), []byte(want)) {
			return nil, paymentenums.Err(paymentenums.Unauthorized)
		}
	}
	if row.Status == "succeeded" {
		status := "succeeded"
		if row.ErrorCode == "manual_review" {
			status = "pending"
		}
		return &paymentdto.ReturnReceipt{OrderNo: row.OrderNo, Status: status}, nil
	}
	body, err := json.Marshal(map[string]any{
		"order_no":          row.OrderNo,
		"provider_trade_no": row.ProviderTradeNo,
		"currency":          row.Currency,
		"amount_minor":      row.AmountMinor,
		"outcome":           outcome,
	})
	if err != nil {
		return nil, err
	}
	header := make(http.Header)
	header.Set(mockdriver.SignatureHeader, mockdriver.Sign(s.mockSigningKey(channel), body))
	if _, err := s.HandleWebhook(ctx, project, code, &outbound.RawWebhookReq{
		Direction: "webhook",
		Body:      body,
		Header:    header,
	}); err != nil {
		return nil, err
	}
	_, updated, err := s.loadMockTx(ctx, host, project, code, ref)
	if err != nil {
		return nil, err
	}
	status := updated.Status
	if updated.ErrorCode == "manual_review" {
		status = "pending"
	}
	return &paymentdto.ReturnReceipt{OrderNo: updated.OrderNo, Status: status}, nil
}
