package orderservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	ordercontract "go_wp/internal/module/order/contract"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
	"gorm.io/gorm"
	"time"
)

func (s *Service) createBenefitIdentityTx(ctx context.Context, tx *gorm.DB, head *ordermodel.OrderEntity, mask projectcontract.FeatureSet, user *uint64, actor, acquisition string) error {
	if head.HasBenefitFact == nil || !*head.HasBenefitFact || head.SourceSiteID == nil || *head.SourceSiteID == "" {
		return nil
	}
	now := time.Now().UTC()
	hashText := ""
	if !mask.Has(projectcontract.FeatureAffiliate) {
		acquisition = ""
	}
	if actor != "" && mask.Has(projectcontract.FeatureAffiliate|projectcontract.FeatureFunnel) {
		hash := sha256.Sum256([]byte("benefit-actor:" + actor))
		hashText = hex.EncodeToString(hash[:])
	}
	row := &ordermodel.BenefitFactEntity{OrderID: head.ID, ConsumerMask: int64(mask), ProjectID: head.ProjectID, SourceSiteID: *head.SourceSiteID, ActorHash: hashText, AcquisitionID: acquisition, Revision: 1, CreateTime: now, UpdateTime: now}
	if user != nil {
		row.AuthenticatedUserID = *user
	}
	if err := s.orders.CreateBenefitFactTx(ctx, tx, row); err != nil {
		return err
	}
	return s.syncBenefitFactTx(ctx, tx, head)
}

// 使用成交时的标记，关闭功能后仍能原卡退款和撤销既有权益。未标记的历史站点单按实际流水判断。
func (s *Service) syncBenefitFactTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity) error {
	if order.HasBenefitFact != nil && !*order.HasBenefitFact || order.HasBenefitFact == nil && order.SourceSiteID == nil && !giftMethod(order.PaymentMethod) {
		return nil
	}
	project, id := order.ProjectID, order.ID
	row, err := s.orders.GetBenefitFactTx(ctx, tx, project, id)
	if err != nil {
		return err
	}
	if row == nil {
		if giftMethod(order.PaymentMethod) || order.HasBenefitFact != nil && *order.HasBenefitFact {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		return nil
	}
	head, err := s.orders.GetBenefitOrderHeadTx(ctx, tx, id)
	if err != nil {
		return err
	}
	refunded, err := s.orders.SumAppliedBenefitRefundTx(ctx, tx, project, id)
	if err != nil {
		return err
	}
	if giftMethod(head.PaymentMethod) && refunded > 0 {
		if s.giftCards == nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		if err := s.giftCards.RefundTx(ctx, tx, cardSettlement(head, row.AuthenticatedUserID, refunded)); err != nil {
			return err
		}
	}
	row.OrderNo, row.Status, row.Currency = head.OrderNo, head.Status, head.Currency
	row.Basis, row.Total, row.Refunded, row.PaidAt = head.NetSubtotal, head.Total, refunded, head.PaidAt
	row.Revision++
	row.UpdateTime = time.Now().UTC()
	return s.orders.ReplaceBenefitFactTx(ctx, tx, row)
}
func (s *Service) ListBenefitFacts(ctx context.Context, project string, after uint64, limit int) ([]ordercontract.BenefitOrderFact, error) {
	if project == "" || limit < 1 || limit > 200 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	rows, err := s.orders.ListBenefitFacts(ctx, project, after, limit)
	out := make([]ordercontract.BenefitOrderFact, len(rows))
	for i := range rows {
		out[i] = ordercontract.BenefitOrderFact(rows[i])
	}
	return out, err
}

func validBenefitConsumer(consumer string) bool {
	return consumer == ordercontract.BenefitLoyalty || consumer == ordercontract.BenefitAffiliate
}
func (s *Service) PendingBenefitFacts(ctx context.Context, project, consumer string, limit int) ([]ordercontract.BenefitOrderFact, error) {
	if project == "" || !validBenefitConsumer(consumer) || limit < 1 || limit > 200 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if s.features == nil {
		return nil, nil
	}
	mask := projectcontract.FeatureLoyalty
	if consumer == ordercontract.BenefitAffiliate {
		mask = projectcontract.FeatureAffiliate
	}
	sites := s.features.FeatureSites(project, mask)
	if len(sites) == 0 {
		return nil, nil
	}
	rows, err := s.orders.PendingBenefitFacts(ctx, project, consumer, sites, int64(mask), limit)
	out := make([]ordercontract.BenefitOrderFact, len(rows))
	for i := range rows {
		out[i] = ordercontract.BenefitOrderFact(rows[i])
	}
	return out, err
}
func (s *Service) ConfirmBenefitFacts(ctx context.Context, project, consumer string, versions []ordercontract.BenefitRevision) error {
	if project == "" || !validBenefitConsumer(consumer) || len(versions) == 0 || len(versions) > 200 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	rows := make([]ordermodel.BenefitVersion, len(versions))
	for i, v := range versions {
		if v.OrderID == 0 || v.Revision < 1 {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		rows[i] = ordermodel.BenefitVersion(v)
	}
	return s.orders.ConfirmBenefitFacts(ctx, project, consumer, rows)
}

func (s *Service) LockBenefitFactsTx(ctx context.Context, tx *gorm.DB, project string, ids []uint64) ([]ordercontract.BenefitOrderFact, error) {
	if tx == nil || project == "" || len(ids) > 100000 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if len(ids) == 0 {
		return []ordercontract.BenefitOrderFact{}, nil
	}
	rows, err := s.orders.LockBenefitFactsTx(ctx, tx, project, ids)
	out := make([]ordercontract.BenefitOrderFact, len(rows))
	for i := range rows {
		out[i] = ordercontract.BenefitOrderFact(rows[i])
	}
	return out, err
}
