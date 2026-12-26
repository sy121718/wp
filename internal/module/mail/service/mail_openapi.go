package mailservice

import (
	"context"
	"errors"
	"fmt"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/openapi"
	"go_wp/pkg/pagination"
	"go_wp/pkg/web/actor"
	"gorm.io/gorm"
	"net/http"
	"strconv"
	"strings"
)

func (s *Service) CampaignCatalog(ctx context.Context, q *maildto.CampaignCatalogQuery) (*maildto.CampaignListResp, error) {
	return s.ListCampaigns(ctx, &maildto.CampaignListReq{Page: q.Page, PageSize: 20})
}

func (s *Service) CampaignOptions(ctx context.Context, q *maildto.CampaignCatalogQuery) (*maildto.CampaignOptions, error) {
	const size = 20
	page := max(1, q.Page)
	offset := pagination.PageOffset(page, size)
	accounts, na, err := s.m.CampaignAccounts(ctx, offset, size)
	if err != nil {
		return nil, err
	}
	templates, nt, err := s.m.CampaignTemplates(ctx, offset, size)
	if err != nil {
		return nil, err
	}
	segments, ns, err := s.m.CampaignSegments(ctx, offset, size)
	if err != nil {
		return nil, err
	}
	choices := func(rows []mailmodel.CampaignChoiceRow) []maildto.CampaignChoice {
		out := make([]maildto.CampaignChoice, len(rows))
		for i, row := range rows {
			out[i] = maildto.CampaignChoice(row)
		}
		return out
	}
	return &maildto.CampaignOptions{Page: page, PageSize: size,
		Accounts: choices(accounts), AccountsTotal: na,
		Templates: choices(templates), TemplatesTotal: nt,
		Segments: choices(segments), SegmentsTotal: ns,
	}, nil
}

func (s *Service) CampaignDraft(ctx context.Context, q *maildto.CampaignDraftReq, dryRun bool) (*openapi.Mutation, error) {
	name, subject := strings.TrimSpace(q.Name), strings.TrimSpace(q.Subject)
	op := actor.From(ctx).ID
	if op <= 0 || name == "" || subject == "" || strings.ContainsAny(subject, "\r\n") || q.SegmentID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	draft := newCampaignDraft(&maildto.SaveCampaignReq{Name: name, Subject: subject, AccountID: q.AccountID, TemplateID: q.TemplateID, SegmentID: q.SegmentID, OperatorID: uint64(op)})
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		err := s.m.LockCampaignChoicesTx(ctx, tx, q.AccountID, q.TemplateID, q.SegmentID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return mailenums.Err(mailenums.ErrInvalidParam)
		}
		if err != nil || dryRun {
			return err
		}
		return s.m.CreateCampaignTx(ctx, tx, draft)
	})
	if err != nil {
		return nil, err
	}
	out := &openapi.Mutation{DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("创建全局邮件活动草稿 %q，主题 %q，账号 %d，模板 %d，分群 %d。不发送、不排期", name, subject, q.AccountID, q.TemplateID, q.SegmentID), DiffPreview: q}
	if !dryRun {
		out.ID = strconv.FormatUint(draft.ID, 10)
	}
	return out, nil
}

func (s *Service) ReviseCampaignDraft(ctx context.Context, q *maildto.CampaignSubjectReq, dryRun bool) (*openapi.Mutation, error) {
	subject := strings.TrimSpace(q.Subject)
	if subject == "" || subject == q.ExpectedSubject || strings.ContainsAny(subject, "\r\n") {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		found, err := s.m.ReviseDraftSubjectTx(ctx, tx, q.ID, q.ExpectedSubject, subject, dryRun)
		if err != nil {
			return err
		}
		if !found {
			return facing.WithStatus(mailenums.Err(mailenums.ErrCampaignNotDraft), http.StatusConflict)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &openapi.Mutation{ID: strconv.FormatUint(q.ID, 10), DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("全局邮件活动 %d 草稿主题从 %q 修改为 %q。不发送、不排期", q.ID, q.ExpectedSubject, subject), DiffPreview: q}, nil
}
