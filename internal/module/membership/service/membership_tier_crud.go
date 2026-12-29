package membershipservice

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	"go_wp/pkg/logger"
)

const (
	indexTierName    = "uq_membership_tiers_name"
	indexTierDefault = "uq_membership_tiers_default"
)

func (s *Service) ListTiers(ctx context.Context, req *membershipdto.ListTiersReq) (list []*membershipdto.TierResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	tiers, err := s.model.ListTiers(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	list = make([]*membershipdto.TierResp, 0, len(tiers))
	for _, tier := range tiers {
		list = append(list, toTierResp(tier))
	}
	return list, nil
}

func (s *Service) GetTier(ctx context.Context, req *membershipdto.GetTierReq) (res *membershipdto.TierResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	if err = requireTier(req.TierID); err != nil {
		return nil, err
	}
	row, err := s.model.GetTier(ctx, req.ProjectID, req.TierID)
	if isNotFound(err) {
		return nil, tierNotFound(req.TierID)
	}
	if err != nil {
		return nil, err
	}
	return toTierResp(row), nil
}

func (s *Service) CreateTier(ctx context.Context, req *membershipdto.CreateTierReq) (res *membershipdto.TierResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	name, err := normalizeTierName(req.Name)
	if err != nil {
		return nil, err
	}
	remark, err := normalizeRemark(req.Remark)
	if err != nil {
		return nil, err
	}
	if err = validateThreshold(req.ThresholdAmount); err != nil {
		return nil, err
	}
	if err = validateSortOrder(req.SortOrder); err != nil {
		return nil, err
	}
	row := &membershipmodel.TierEntity{
		ProjectID: req.ProjectID, Name: name, SortOrder: req.SortOrder, Remark: remark,
		ThresholdAmount: req.ThresholdAmount, ThresholdOrders: req.ThresholdOrders,
		WindowDays: req.WindowDays, RuleMode: req.RuleMode, AutoUpgrade: req.AutoUpgrade,
		ValidityDays: req.ValidityDays, DowngradePolicy: req.DowngradePolicy,
	}
	if _, err := replaceEntitlements(row, req.Entitlements); err != nil {
		return nil, err
	}
	if err = s.projectExists(ctx, req.ProjectID); err != nil {
		return nil, err
	}

	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		tiers, lerr := s.model.ListTiersTx(ctx, tx, req.ProjectID)
		if lerr != nil {
			return lerr
		}
		if n, cerr := s.model.CountByNameTx(ctx, tx, req.ProjectID, name, 0); cerr != nil {
			return cerr
		} else if n > 0 {
			return membershipenums.ErrDetail(membershipenums.ErrTierNameTaken, name)
		}
		row.IsDefault = req.IsDefault || len(tiers) == 0
		if err := normalizeRules(row); err != nil {
			return err
		}
		if row.IsDefault {
			if n, e := s.model.CountDefaultTx(ctx, tx, req.ProjectID, 0); e != nil {
				return e
			} else if n > 0 {
				return membershipenums.Err(membershipenums.ErrDefaultTierExists)
			}
		}

		if cerr := s.model.CreateTierTx(ctx, tx, row); cerr != nil {
			return s.mapTierConflict(cerr)
		}
		res = toTierResp(row)
		return nil
	})
	if err != nil {
		return nil, err
	}
	logger.Scene(errScene).
		With("projectId", req.ProjectID).With("tierId", res.ID).With("name", name).
		Info("会员等级已创建")
	return res, nil
}

func (s *Service) UpdateTier(ctx context.Context, req *membershipdto.UpdateTierReq) (res *membershipdto.TierResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	if err = requireTier(req.TierID); err != nil {
		return nil, err
	}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		tiers, err := s.model.LockTiersTx(ctx, tx, req.ProjectID)
		if err != nil {
			return err
		}
		current := tierByID(tiers, req.TierID)
		if current == nil {
			return tierNotFound(req.TierID)
		}
		if req.Name != nil {
			name, e := normalizeTierName(*req.Name)
			if e != nil {
				return e
			}
			current.Name = name
		}
		if req.Remark != nil {
			remark, e := normalizeRemark(*req.Remark)
			if e != nil {
				return e
			}
			current.Remark = remark
		}
		if req.SortOrder != nil {
			if e := validateSortOrder(*req.SortOrder); e != nil {
				return e
			}
			current.SortOrder = *req.SortOrder
		}
		if req.ThresholdAmount != nil {
			current.ThresholdAmount = *req.ThresholdAmount
		}
		if req.ThresholdOrders != nil {
			current.ThresholdOrders = *req.ThresholdOrders
		}
		if req.WindowDays != nil {
			current.WindowDays = *req.WindowDays
		}
		if req.RuleMode != nil {
			current.RuleMode = *req.RuleMode
		}
		if req.AutoUpgrade != nil {
			current.AutoUpgrade = *req.AutoUpgrade
		}
		if req.ValidityDays != nil {
			current.ValidityDays = *req.ValidityDays
		}
		if req.DowngradePolicy != nil {
			current.DowngradePolicy = *req.DowngradePolicy
		}
		if req.IsDefault != nil {
			if !*req.IsDefault && current.IsDefault {
				return membershipenums.Err(membershipenums.ErrDefaultTierRequired)
			}
			if *req.IsDefault && !current.IsDefault {
				// 原默认等级保留原有权益，降为仅手工档，避免生成无门槛自动等级。
				if _, e := s.model.DemoteDefaultTx(ctx, tx, req.ProjectID, current.ID); e != nil {
					return e
				}
				current.IsDefault = true
			}
		}
		if e := normalizeRules(current); e != nil {
			return e
		}
		if n, e := s.model.CountByNameTx(ctx, tx, req.ProjectID, current.Name, current.ID); e != nil {
			return e
		} else if n > 0 {
			return membershipenums.Err(membershipenums.ErrTierNameTaken)
		}
		if req.Entitlements != nil {
			if _, err := replaceEntitlements(current, req.Entitlements); err != nil {
				return err
			}
		}
		n, err := s.model.ReplaceTierTx(ctx, tx, current)
		if err != nil {
			return s.mapTierConflict(err)
		}
		if n != 1 {
			return tierNotFound(req.TierID)
		}
		res = toTierResp(current)
		return nil
	})
	if isNotFound(err) {
		return nil, tierNotFound(req.TierID)
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) DeleteTier(ctx context.Context, req *membershipdto.DeleteTierReq) (err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return err
	}
	if err = requireTier(req.TierID); err != nil {
		return err
	}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		current, gerr := s.model.GetTierForUpdateTx(ctx, tx, req.ProjectID, req.TierID)
		if gerr != nil {
			return gerr
		}

		if n, cerr := s.model.CountByTierTx(ctx, tx, req.ProjectID, req.TierID); cerr != nil {
			return cerr
		} else if n > 0 {
			return membershipenums.ErrDetail(membershipenums.ErrTierInUse,
				fmt.Sprintf("%s×%d", current.Name, n))
		}
		// 默认等级是工程必须保留的那一个：删掉它，新会员就没有兜底等级可落。
		// 要让位请先把另一个等级设为默认，因此这里不看「还剩几个等级」——有别的等级也一样拒。
		if current.IsDefault {
			return membershipenums.Err(membershipenums.ErrDefaultTierRequired)
		}
		if _, derr := s.model.SoftDeleteTierTx(ctx, tx, req.ProjectID, req.TierID); derr != nil {
			return derr
		}
		return nil
	})
	if isNotFound(err) {
		return tierNotFound(req.TierID)
	}
	if err != nil {
		return err
	}
	logger.Scene(errScene).With("projectId", req.ProjectID).With("tierId", req.TierID).
		Info("会员等级已删除")
	return nil
}

func (s *Service) SaveEntitlements(ctx context.Context, req *membershipdto.SaveEntitlementsReq) (res *membershipdto.SaveEntitlementsResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	if err = requireTier(req.TierID); err != nil {
		return nil, err
	}
	row := &membershipmodel.TierEntity{ProjectID: req.ProjectID, ID: req.TierID}
	saved, err := replaceEntitlements(row, req.Items)
	if err != nil {
		return nil, err
	}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		return s.model.UpdateTierEntitlementsTx(ctx, tx, row)
	})
	if isNotFound(err) {
		return nil, tierNotFound(req.TierID)
	}
	if err != nil {
		return nil, err
	}
	return &membershipdto.SaveEntitlementsResp{TierID: req.TierID, Saved: saved}, nil
}

func (s *Service) mapTierConflict(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case uniqueViolationOn(err, indexTierName):
		return membershipenums.Err(membershipenums.ErrTierNameTaken)
	case uniqueViolationOn(err, indexTierDefault):
		return membershipenums.Err(membershipenums.ErrDefaultTierExists)
	}
	return err
}

func tierNotFound(tierID int64) error {
	return membershipenums.ErrDetail(membershipenums.ErrNotFound, fmt.Sprintf("tier_id=%d", tierID))
}
