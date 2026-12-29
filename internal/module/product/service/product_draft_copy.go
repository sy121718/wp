package productservice

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/openapi"
	"gorm.io/gorm"
)

// 版本取自真实行的更新时间和预演涉及的内容，不使用格式化到秒的展示时间。
func draftRevision(p *productmodel.ProductEntity) string {
	raw := strings.Join([]string{p.ProjectID, p.ID, p.UpdatedAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), p.Status, p.Name, p.Subtitle, p.SEOTitle, p.SEODescription}, "\x00")
	return fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
}

// DraftCopy 在同一工程写锁和商品行锁下校验快照。预演只生成差异，不触发失效、审计与预译。
func (s *Service) DraftCopy(ctx context.Context, req *productdto.DraftCopyReq, operator string, dryRun bool) (*openapi.Mutation, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	project, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	out := &openapi.Mutation{DryRun: dryRun, WouldAffectCount: 1}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.productWriteScopeTx(ctx, tx, project); err != nil {
			return err
		}
		p, err := s.m.GetForUpdateTx(ctx, tx, req.ProductID, project)
		if err != nil {
			return mapNotFound(err)
		}
		if p.Status != productenums.StatusDraft || draftRevision(p) != req.Revision {
			return productenums.Err(productenums.ErrDraftChanged)
		}
		prior := *p
		before, after := masterdatacontract.FieldSnapshot{}, masterdatacontract.FieldSnapshot{}
		if req.Subtitle != nil {
			if p.Subtitle == *req.Subtitle {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			before["subtitle"], after["subtitle"] = p.Subtitle, *req.Subtitle
			p.Subtitle = *req.Subtitle
			out.Summary = fmt.Sprintf("更新商品草稿 %q 的副标题", p.Name)
		} else {
			if p.SEOTitle == *req.SEOTitle && p.SEODescription == *req.SEODescription {
				return productenums.Err(productenums.ErrInvalidParam)
			}
			before["seoTitle"], after["seoTitle"] = p.SEOTitle, *req.SEOTitle
			before["seoDescription"], after["seoDescription"] = p.SEODescription, *req.SEODescription
			p.SEOTitle, p.SEODescription = *req.SEOTitle, *req.SEODescription
			out.Summary = fmt.Sprintf("更新商品草稿 %q 的 SEO 标题与描述", p.Name)
		}
		out.DiffPreview = map[string]any{"projectId": project, "productId": p.ID, "name": p.Name, "revision": req.Revision, "before": before, "after": after}
		if dryRun {
			return nil
		}
		n, err := s.m.PatchDraftCopyTx(ctx, tx, p)
		if err != nil {
			return err
		}
		if n != 1 {
			return productenums.Err(productenums.ErrDraftChanged)
		}
		if err = s.enqueueProductInvalidationTx(ctx, tx, project, p.ID); err != nil {
			return err
		}
		if err := s.recordProductEditTx(ctx, tx, &prior, p); err != nil {
			return err
		}
		out.ID = p.ID
		return s.recordChangesTx(ctx, tx, productChangeInput(p, masterdataenums.ActionUpdate, masterdataenums.OriginProduct, operator, before, after))
	})
	if err != nil {
		return nil, err
	}
	if !dryRun {
		s.enqueueAutoL10n(ctx, project, out.ID)
	}
	return out, nil
}
