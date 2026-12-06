package userservice

import (
	"context"
	"errors"

	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
)

var _ usercontract.BasicCustomerReader = (*Service)(nil)

// GetBasic 返回单个客户的轻量基础投影。
func (s *Service) GetBasic(ctx context.Context, customerID uint64) (*userdto.CustomerBasic, error) {
	if customerID == 0 {
		return nil, userenums.Err(userenums.ErrUserNotFound)
	}
	row, err := s.m.GetBasic(ctx, customerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, userenums.Err(userenums.ErrUserNotFound)
		}
		return nil, err
	}
	return userEntityToBasic(row), nil
}

// ByIDs 批量读取客户轻量基础投影（空切片早退、去重、500 分片）。
func (s *Service) ByIDs(ctx context.Context, ids []uint64) (map[uint64]*userdto.CustomerBasic, error) {
	out := make(map[uint64]*userdto.CustomerBasic)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.m.ListBasicByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		b := userEntityToBasic(r)
		out[b.ID] = b
	}
	return out, nil
}

// ListAllBasic 按范围与安全上限读取客户轻量基础投影。
func (s *Service) ListAllBasic(ctx context.Context, filter userdto.CustomerBasicFilter) ([]*userdto.CustomerBasic, error) {
	rows, err := s.m.ListAllBasic(ctx, filter.Status, filter.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]*userdto.CustomerBasic, 0, len(rows))
	for _, r := range rows {
		out = append(out, userEntityToBasic(r))
	}
	return out, nil
}

func userEntityToBasic(e *usermodel.UserEntity) *userdto.CustomerBasic {
	if e == nil {
		return nil
	}
	return &userdto.CustomerBasic{
		ID:           e.ID,
		Username:     e.Username,
		Email:        e.Email,
		Nickname:     derefUserString(e.Nickname),
		DisplayName:  derefUserString(e.DisplayName),
		Status:       e.Status,
		RegisteredAt: utils.NewJSONTimePtr(e.RegisteredAt),
	}
}

func derefUserString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
