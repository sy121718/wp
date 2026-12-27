package orderservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	ordercontract "go_wp/internal/module/order/contract"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"gorm.io/gorm"
	"time"
)

func (s *Service) createBenefitIdentityTx(ctx context.Context, tx *gorm.DB, id uint64, user *uint64, actor, acquisition string) error {
	head, err := s.orders.GetBenefitOrderHeadTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if head.SourceSiteID == nil || *head.SourceSiteID == "" {
		return nil
	}
	now := time.Now().UTC()
	hashText := ""
	if actor != "" {
		hash := sha256.Sum256([]byte("benefit-actor:" + actor))
		hashText = hex.EncodeToString(hash[:])
	}
	row := &ordermodel.BenefitFactEntity{OrderID: id, ProjectID: head.ProjectID, SourceSiteID: *head.SourceSiteID, ActorHash: hashText, AcquisitionID: acquisition, Revision: 1, CreateTime: now, UpdateTime: now}
	if user != nil {
		row.AuthenticatedUserID = *user
	}
	if err := s.orders.CreateBenefitFactTx(ctx, tx, row); err != nil {
		return err
	}
	return s.syncBenefitFactTx(ctx, tx, head.ProjectID, id)
}
func (s *Service) syncBenefitFactTx(ctx context.Context, tx *gorm.DB, project string, id uint64) error {
	row, err := s.orders.GetBenefitFactTx(ctx, tx, project, id)
	if err != nil || row == nil {
		return err
	}
	head, err := s.orders.GetBenefitOrderHeadTx(ctx, tx, id)
	if err != nil {
		return err
	}
	refunded, err := s.orders.SumAppliedBenefitRefundTx(ctx, tx, project, id)
	if err != nil {
		return err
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
	rows, err := s.orders.PendingBenefitFacts(ctx, project, consumer, limit)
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
