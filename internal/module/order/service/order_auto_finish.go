package orderservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/logger"
)

// AutoFinishOrders 扫描到期已发货订单，每笔复用人工完结事务。
func (s *Service) AutoFinishOrders(ctx context.Context, now time.Time) (int, error) {
	projects, err := s.projectIDs(ctx)
	if err != nil {
		return 0, err
	}
	var total int
	var scanErr error
	for _, projectID := range projects {
		if ctx.Err() != nil {
			return total, errors.Join(scanErr, ctx.Err())
		}
		n, err := s.autoFinishProject(ctx, projectID, now.UTC())
		total += n
		if err != nil {
			scanErr = errors.Join(scanErr, fmt.Errorf("工程 %s 自动完结: %w", projectID, err))
		}
	}
	return total, scanErr
}

func (s *Service) autoFinishProject(ctx context.Context, projectID string, now time.Time) (int, error) {
	settings, err := s.GetOrderSettings(ctx, projectID)
	if err != nil || !settings.AutoFinishEnabled {
		return 0, err
	}
	const batchSize = 100
	cutoff := now.AddDate(0, 0, -settings.AutoFinishDays)
	var afterID uint64
	var finished int
	for ctx.Err() == nil {
		ids, err := s.orders.DueFinishOrderIDs(ctx, projectID, ordermodel.OrderStatusShipped, activeReturnStatuses, cutoff, afterID, batchSize)
		if err != nil {
			return finished, err
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return finished, ctx.Err()
			}
			req := &orderdto.FinishOrderReq{ProjectID: projectID, OrderID: id, AutoFinishAt: &now}
			if err := s.FinishOrder(ctx, req); err != nil {
				logger.Scene("order").With("project_id", projectID).With("order_id", id).Error(err, "自动完结订单失败")
				continue
			}
			finished++
		}
		if len(ids) < batchSize {
			return finished, nil
		}
		afterID = ids[len(ids)-1]
	}
	return finished, ctx.Err()
}

func (s *Service) finishOperatorTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, autoAt *time.Time) (string, string, error) {
	if autoAt == nil {
		return ordermodel.OperatorTypeAdmin, "人工完结并冻结", nil
	}
	settings, err := s.orders.LockSettingsForReadTx(ctx, tx, order.ProjectID)
	if err != nil {
		return "", "", err
	}
	if !settings.AutoFinishEnabled || order.ShippedAt == nil || order.ShippedAt.After(autoAt.AddDate(0, 0, -settings.AutoFinishDays)) {
		return "", "", orderenums.Err(orderenums.ErrStatusTransition)
	}
	return ordermodel.OperatorTypeSystem, fmt.Sprintf("发货满 %d 天无售后自动完结并冻结", settings.AutoFinishDays), nil
}
