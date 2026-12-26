package orderservice

import (
	"context"
	"fmt"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/openapi"
	"gorm.io/gorm"
	"net/http"
	"strings"
)

func (s *Service) DiscountDraft(ctx context.Context, q *orderdto.DiscountDraftReq, dryRun bool) (*openapi.Mutation, error) {
	name := strings.TrimSpace(q.Name)
	if name == "" || len(name) > 120 || q.PercentOff < 1 || q.PercentOff > 99 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	rule := &orderdto.DiscountRuleResp{ProjectID: q.ProjectID, Name: name, Status: 0, Priority: 100, Actions: []orderdto.DiscountRuleActionReq{{Kind: "percent", Value: q.PercentOff}}}
	target := "全部订单"
	if q.FirstOrder {
		target = "仅首单"
		rule.Conditions = []orderdto.DiscountRuleConditionReq{{Kind: "first_order", Values: []string{"1"}}}
	}
	out := &openapi.Mutation{DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("新建停用折扣 %q，%s减免 %d%%，不可叠加", name, target, q.PercentOff), DiffPreview: q}
	if dryRun {
		return out, nil
	}
	if err := s.SaveDiscountRule(ctx, rule); err != nil {
		return nil, err
	}
	out.ID = rule.ID
	return out, nil
}

func (s *Service) RenameDiscountDraft(ctx context.Context, q *orderdto.DiscountRenameReq, dryRun bool) (*openapi.Mutation, error) {
	name := strings.TrimSpace(q.Name)
	if name == "" || len(name) > 120 || name == q.ExpectedName {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		found, err := s.orders.RenameDiscountDraftTx(ctx, tx, q.ProjectID, q.ID, q.ExpectedName, name, dryRun)
		if err != nil {
			return err
		}
		if !found {
			return facing.WithStatus(orderenums.Err(orderenums.ErrInvalidParam), http.StatusConflict)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !dryRun {
		s.invalidateDiscountRules(q.ProjectID)
	}
	return &openapi.Mutation{ID: q.ID, DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("停用折扣 %q 更名为 %q", q.ExpectedName, name), DiffPreview: q}, nil
}
