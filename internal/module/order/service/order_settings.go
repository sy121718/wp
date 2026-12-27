package orderservice

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

// defaultOrderSettings 给出无设置行时的默认值（与旧硬编码常量一致）。
func defaultOrderSettings() *orderdto.OrderSettingsReq {
	return &orderdto.OrderSettingsReq{UnpaidCancelMinutes: 30, PendingRemindDays: 3, ReturnWindowDays: 7, AutoFinishDays: 14}
}

// GetOrderSettings 读订单设置（缺失时给默认值）。
func (s *Service) GetOrderSettings(ctx context.Context, projectID string) (*orderdto.OrderSettingsReq, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if v, ok := s.orderSettingsCache().Get(pid); ok {
		return &v, nil
	}
	row, gerr := s.orders.GetSettings(ctx, pid)
	var out *orderdto.OrderSettingsReq
	if gerr != nil {
		if !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, gerr
		}
		out = defaultOrderSettings()
	} else {
		out = &orderdto.OrderSettingsReq{
			UnpaidCancelMinutes: row.UnpaidCancelMinutes, PendingRemindDays: row.PendingRemindDays,
			ReturnWindowDays: row.ReturnWindowDays, OrderNoPrefix: row.OrderNoPrefix,
			AutoFinishEnabled: row.AutoFinishEnabled, AutoFinishDays: row.AutoFinishDays,
			AllowUnreservedOrder: row.AllowUnreservedOrder, AutoDispatchOnReserved: row.AutoDispatchOnReserved,
		}
	}
	s.orderSettingsCache().Set(pid, *out)
	return out, nil
}

// SaveOrderSettings 保存订单设置并写设置审计。
func (s *Service) SaveOrderSettings(ctx context.Context, projectID string, in *orderdto.OrderSettingsReq,
	operatorID, operatorName string) error {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	if in == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if in.UnpaidCancelMinutes <= 0 || in.PendingRemindDays < 0 || in.ReturnWindowDays < 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if in.AutoFinishDays < 1 || in.AutoFinishDays > 365 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if utf8.RuneCountInString(strings.TrimSpace(in.OrderNoPrefix)) > 8 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	row := &ordermodel.SettingsEntity{
		ID: uuid.NewString(), ProjectID: pid,
		UnpaidCancelMinutes: in.UnpaidCancelMinutes, PendingRemindDays: in.PendingRemindDays,
		ReturnWindowDays: in.ReturnWindowDays, OrderNoPrefix: strings.TrimSpace(in.OrderNoPrefix),
		AutoFinishEnabled: in.AutoFinishEnabled, AutoFinishDays: in.AutoFinishDays,
		AllowUnreservedOrder: in.AllowUnreservedOrder, AutoDispatchOnReserved: in.AutoDispatchOnReserved,
		CreateTime: now, UpdateTime: now,
	}
	if err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.orders.UpsertSettingsTx(ctx, tx, row); uerr != nil {
			return uerr
		}
		return s.orders.InsertOrderSettingAuditTx(ctx, tx, pid, "order", operatorID, operatorName, now)
	}); err != nil {
		return err
	}
	s.orderSettingsCache().Delete(pid)
	return nil
}

// settingsProjectID 解析设置的归属工程：显式给出必须存在，否则取唯一工程。
func (s *Service) settingsProjectID(ctx context.Context, explicit string) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		return explicit, nil
	}
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return "", err
	}
	if len(ids) != 1 {
		return "", orderenums.Err(orderenums.ErrProjectRequired)
	}
	return ids[0], nil
}
