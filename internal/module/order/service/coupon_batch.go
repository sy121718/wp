package orderservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
)

func batchResp(row *ordermodel.CouponBatchEntity, items []ordermodel.CouponBatchItemEntity) *orderdto.CouponBatchResp {
	out := &orderdto.CouponBatchResp{ID: row.ID, ProjectID: row.ProjectID, RequestID: row.RequestID, Prefix: row.Prefix, TemplateID: row.TemplateID, Count: row.Quantity, CreateTime: row.CreateTime, Items: []orderdto.CouponBatchItemResp{}}
	for _, it := range items {
		out.Items = append(out.Items, orderdto.CouponBatchItemResp{CouponID: it.CouponID, Code: it.Code, Email: it.Email})
	}
	return out
}
func (s *Service) CreateCouponBatch(ctx context.Context, req *orderdto.CouponBatchCreateReq) (res *orderdto.CouponBatchResp, err error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil || req.TemplateID == 0 || req.Count < 1 || req.Count > 200 || req.OperatorID == 0 || uuid.Validate(req.RequestID) != nil {
		return nil, orderenums.Err(orderenums.ErrCouponBatch)
	}
	if !s.enabledFeatures(req.ProjectID, "").Has(projectcontract.FeatureCouponBatch) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	prefix := strings.ToUpper(strings.TrimSpace(req.Prefix))
	if len(prefix) > 20 || !regexp.MustCompile(`^[A-Z0-9-]*$`).MatchString(prefix) {
		return nil, orderenums.Err(orderenums.ErrCouponBatch)
	}
	normalized, e := normalizeCouponEligibility(orderdto.CouponEligibility{AllowedEmails: req.RecipientEmails})
	if e != nil {
		return nil, e
	}
	emails := normalized.AllowedEmails
	if len(emails) > 0 && len(emails) != req.Count {
		return nil, orderenums.Err(orderenums.ErrCouponBatch)
	}
	fingerprintRaw, e := json.Marshal(struct {
		Template uint64
		Count    int
		Prefix   string
		Emails   []string
	}{req.TemplateID, req.Count, prefix, emails})
	if e != nil {
		return nil, e
	}
	digest := sha256.Sum256(fingerprintRaw)
	fingerprint := hex.EncodeToString(digest[:])
	old, readErr := s.coupons.GetBatchByRequest(ctx, req.ProjectID, req.RequestID)
	if readErr != nil {
		return nil, readErr
	}
	if old != nil {
		if old.Fingerprint != fingerprint {
			return nil, orderenums.Err(orderenums.ErrCouponBatch)
		}
		items, e := s.coupons.ListBatchItems(ctx, req.ProjectID, old.ID)
		if e != nil {
			return nil, e
		}
		return batchResp(old, items), nil
	}
	err = s.coupons.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, req.ProjectID); err != nil {
			return err
		}
		template, err := s.coupons.LockByIDTx(ctx, tx, req.ProjectID, req.TemplateID)
		if err != nil {
			return err
		}
		if template == nil {
			return orderenums.Err(orderenums.ErrCouponNotFound)
		}
		old, err := s.coupons.BatchByRequestTx(ctx, tx, req.ProjectID, req.RequestID)
		if err != nil {
			return err
		}
		if old != nil {
			if old.Fingerprint != fingerprint {
				return orderenums.Err(orderenums.ErrCouponBatch)
			}
			items, err := s.coupons.ListBatchItemsTx(ctx, tx, req.ProjectID, old.ID)
			res = batchResp(old, items)
			return err
		}
		if !couponTemplateEligible(couponState(template, time.Now())) {
			return orderenums.Err(orderenums.ErrCouponBatch)
		}
		rules, err := couponEligibilityOf(template)
		if err != nil {
			return err
		}
		batch := &ordermodel.CouponBatchEntity{ID: uuid.NewString(), ProjectID: req.ProjectID, RequestID: req.RequestID, Fingerprint: fingerprint, TemplateID: req.TemplateID, Quantity: req.Count, Prefix: prefix, OperatorID: req.OperatorID, CreateTime: time.Now().UTC()}
		items := make([]ordermodel.CouponBatchItemEntity, 0, req.Count)
		for n := 0; n < req.Count; n++ {
			eligibility := rules
			email := ""
			if len(emails) > 0 {
				email = emails[n]
				if len(rules.AllowedEmails) > 0 && !couponContains(rules.AllowedEmails, email) || couponContains(rules.ExcludedEmails, email) {
					return orderenums.Err(orderenums.ErrCouponEligibility)
				}
				eligibility.AllowedEmails = []string{email}
			}
			code := prefix + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))
			save := &orderdto.CouponSaveReq{ProjectID: req.ProjectID, Code: code, Name: template.Name, DiscountType: template.DiscountType, DiscountValue: template.DiscountValue, MinSubtotal: template.MinSubtotal, MaxUses: 1, PerUserLimit: 1, Status: ordermodel.CouponStatusEnabled, CouponEligibility: eligibility, OperatorID: req.OperatorID, Remark: "batch:" + batch.ID}
			if template.StartsAt != nil {
				save.StartsAt = template.StartsAt.UTC().Format("2006-01-02 15:04:05")
			}
			if template.EndsAt != nil {
				save.EndsAt = template.EndsAt.UTC().Format("2006-01-02 15:04:05")
			}
			coupon, err := s.CreateCouponTx(ctx, tx, save)
			if err != nil {
				return err
			}
			items = append(items, ordermodel.CouponBatchItemEntity{ID: uuid.NewString(), ProjectID: req.ProjectID, BatchID: batch.ID, CouponID: coupon.ID, Code: coupon.Code, Email: email})
		}
		if err := s.coupons.CreateBatchTx(ctx, tx, batch, items); err != nil {
			return err
		}
		res = batchResp(batch, items)
		return nil
	})
	if err != nil {
		// 事务已回滚后按持久批次身份恢复，不能因列表分页遗漏旧批次。
		old, e := s.coupons.GetBatchByRequest(ctx, req.ProjectID, req.RequestID)
		if e == nil && old != nil && old.Fingerprint == fingerprint {
			items, e := s.coupons.ListBatchItems(ctx, req.ProjectID, old.ID)
			if e == nil {
				return batchResp(old, items), nil
			}
		}
	}

	return res, err
}

func couponTemplateEligible(state string) bool {
	return state == orderenums.CouponStateEnabled || state == orderenums.CouponStateNotStarted || state == orderenums.CouponStateExhausted
}

func (s *Service) ListCouponBatches(ctx context.Context, req *orderdto.CouponBatchQueryReq) (*orderdto.CouponBatchesResp, error) {
	if req == nil {
		return nil, orderenums.Err(orderenums.ErrCouponBatch)
	}
	if req.ProjectID == "" {
		ids, e := s.projectIDs(ctx)
		if e != nil {
			return nil, e
		}
		for _, id := range ids {
			if s.enabledFeatures(id, "").Has(projectcontract.FeatureCouponBatch) {
				req.ProjectID = id
				break
			}
		}
	}
	if uuid.Validate(req.ProjectID) != nil {
		return nil, orderenums.Err(orderenums.ErrCouponBatch)
	}
	if !s.enabledFeatures(req.ProjectID, "").Has(projectcontract.FeatureCouponBatch) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	total, err := s.coupons.CountBatches(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, req.Page, 20)
	rows, err := s.coupons.ListBatchesPage(ctx, req.ProjectID, pagination.PageOffset(pg.Page, pg.Limit), pg.Limit)
	if err != nil {
		return nil, err
	}
	out := &orderdto.CouponBatchesResp{Pagination: pg, SelectedTemplateID: req.TemplateID, ProjectID: req.ProjectID, RequestID: uuid.NewString(), Batches: []orderdto.CouponBatchResp{}}
	// 复制模板不消耗原券次数，可复制未来生效或次数已用完的券，与创建时的锁行校验一致。
	enabled, expired := ordermodel.CouponStatusEnabled, false
	templates, err := s.listCoupons(ctx, ordermodel.CouponFilter{
		ProjectID: req.ProjectID, Status: &enabled, Expired: &expired,
	}, 1, 0, 100)
	if err != nil {
		return nil, err
	}
	out.Templates = templates.List
	if req.TemplateID > 0 {
		found := false
		for _, v := range out.Templates {
			if v.ID == req.TemplateID {
				found = true
			}
		}
		if !found {
			cp, e := s.GetCoupon(ctx, req.TemplateID)
			if e != nil {
				return nil, e
			}
			if cp == nil || cp.ProjectID != req.ProjectID {
				return nil, orderenums.Err(orderenums.ErrCouponNotFound)
			}
			if !couponTemplateEligible(cp.State) {
				return nil, orderenums.Err(orderenums.ErrCouponBatch)
			}
			out.Templates = append(out.Templates, cp)
		}
	}

	for _, r := range rows {
		out.Batches = append(out.Batches, *batchResp(&r, nil))
	}
	return out, nil
}
func (s *Service) GetCouponBatch(ctx context.Context, req *orderdto.CouponBatchQueryReq) (*orderdto.CouponBatchResp, error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil || uuid.Validate(req.ID) != nil {
		return nil, orderenums.Err(orderenums.ErrCouponBatch)
	}
	if !s.enabledFeatures(req.ProjectID, "").Has(projectcontract.FeatureCouponBatch) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	rows, err := s.coupons.ListBatches(ctx, req.ProjectID, req.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, orderenums.Err(orderenums.ErrCouponNotFound)
	}
	items, err := s.coupons.ListBatchItems(ctx, req.ProjectID, req.ID)
	if err != nil {
		return nil, err
	}
	return batchResp(&rows[0], items), nil
}
func (s *Service) ExportCouponBatch(ctx context.Context, req *orderdto.CouponBatchQueryReq) ([]byte, error) {
	r, err := s.GetCouponBatch(ctx, req)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"code", "email"}); err != nil {
		return nil, err
	}
	for _, v := range r.Items {
		email := v.Email
		if strings.HasPrefix(email, "=") || strings.HasPrefix(email, "+") || strings.HasPrefix(email, "-") || strings.HasPrefix(email, "@") {
			email = "'" + email
		}
		if err := w.Write([]string{v.Code, email}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}
