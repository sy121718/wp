package presentationservice

import (
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
)

const (
	siteFormRateWindow  = time.Minute * 10
	siteFormRateMax     = 10
	siteFormValueMaxLen = 2000
	siteFormMaxFields   = 40
)

func (s *Service) formFeatures(project, site string) projectcontract.FeatureSet {
	reader, ok := s.project.(projectcontract.FeatureReader)
	if !ok || project == "" || site == "" {
		return 0
	}
	return reader.Features(project, site)
}

// SubmitSiteForm 按实际激活的发布版本收件，与发布/回滚共用同一路径锁直到写入完成。
func (s *Service) SubmitSiteForm(ctx context.Context, req *presentationdto.SiteFormSubmitReq, allows func(*publish.GuardMeta, string) bool) error {
	if req == nil || len(req.Fields) > siteFormMaxFields {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	path, err := publish.NormalizeURL(req.PagePath)
	if err != nil || req.ProjectID == "" || len(req.Contract) != 64 {
		return presentationenums.SiteFormStale()
	}
	siteID := strings.TrimSpace(req.SourceSiteID)
	if siteID == "" {
		return presentationenums.SiteFormStale()
	}
	lockKey := siteID + ":" + path
	siteRoot, perr := publish.SpaceRoot(publish.ActiveRoot(), siteID)
	if perr != nil {
		return presentationenums.SiteFormStale()
	}
	pub := &publish.LocalPublicationStore{ActiveRoot: siteRoot}
	if err := s.withPathRead(lockKey, func() error {
		art, guard, err := pub.ActiveArtifact(s.store, path)
		if err != nil {
			return err
		}
		if art == nil {
			return presentationenums.SiteFormStale()
		}
		m := &art.Manifest
		decl, ok := m.Forms[req.Contract]
		if !ok || m.References == nil || m.References.ProjectID != req.ProjectID || m.CanonicalPath != req.PagePath ||
			m.Lang == "" || m.SourceID == "" || (m.SourceType != publish.SourceTypePage && m.SourceType != publish.SourceTypePresentation) {
			return presentationenums.SiteFormStale()
		}
		if guard != nil {
			entry := strings.TrimPrefix(path, "/")
			if entry == "" {
				entry = "index"
			}
			if allows == nil || !allows(guard, entry) {
				return enums.AuthError(enums.ErrPermissionDenied)
			}
		}
		payload, _, err := filterSiteFormFields(decl.Fields, req.Fields)
		if err != nil {
			return err
		}
		// 发布事务可能持有连接等待路径锁；收件在锁内等连接或来源写锁必须限时放弃。
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		now := time.Now().UTC()
		srcSiteID := siteID
		return s.m.FormSubmissionsTx(writeCtx, req.ProjectID, func(tx *gorm.DB) error {
			submission := &presentationmodel.FormSubmissionEntity{FormSubmissionSource: formSubmissionSource(m), PagePath: m.CanonicalPath, FormNodeID: decl.Instance, SourceSiteID: &srcSiteID, SourceDomain: strings.ToLower(strings.TrimSpace(req.SourceDomain)), VisitorIPHash: req.IPHash, Payload: payload, CreateTime: now}
			written, err := s.m.CreateFormSubmissionTx(writeCtx, tx, submission, now.Add(-siteFormRateWindow), siteFormRateMax)
			if err != nil {
				return err
			}
			if !written {
				return presentationenums.SiteFormRateLimited()
			}
			if !s.formFeatures(req.ProjectID, siteID).Has(projectcontract.FeatureFormNotify) {
				return nil
			}
			notice := &presentationmodel.FormNotification{ID: uuid.NewString(), ProjectID: req.ProjectID, SiteID: siteID, SubmissionID: submission.ID, State: "queued", Round: 1, DispatchAfter: now, CreatedAt: now, UpdatedAt: now}
			if err := s.m.CreateFormNotificationTx(tx, notice); err != nil {
				return err
			}
			return nil
		})
	}); err != nil {
		return err
	}
	return nil
}

// formSubmissionSource 读写共用已经核对过的发布事实，不采信客户端归属。
func formSubmissionSource(m *publish.Manifest) presentationmodel.FormSubmissionSource {
	return presentationmodel.FormSubmissionSource{ProjectID: m.References.ProjectID, SourceType: m.SourceType, SourceID: m.SourceID, Locale: m.Lang}
}

// filterSiteFormFields 仅遍历选中的表单；未声明和未启用的键永不入库，也绝不进入通知邮件。
func filterSiteFormFields(decl []publish.FormField, fields map[string]string) (json.RawMessage, map[string]string, error) {
	byName := make(map[string]publish.FormField, len(decl))
	for _, f := range decl {
		byName[f.Name] = f
	}
	payload := make(map[string]string)
	for _, f := range decl {
		if !siteFormFieldEnabled(f, byName, fields) {
			continue
		}
		v := strings.TrimSpace(fields[f.Name])
		if v == "" {
			if f.Required {
				return nil, nil, presentationenums.SiteFormFieldRequired(f.Name)
			}
			continue
		}
		if f.Options != nil && !slices.Contains(f.Options, v) {
			return nil, nil, presentationenums.SiteFormOptionInvalid(f.Name)
		}
		n := utf8.RuneCountInString(v)
		if n > siteFormValueMaxLen || (f.MaxLength > 0 && n > f.MaxLength) {
			return nil, nil, presentationenums.SiteFormValueTooLong(f.Name)
		}
		payload[f.Name] = v
	}
	if len(payload) == 0 {
		return nil, nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	return raw, payload, nil
}

// 条件链只沿本表单的声明求值；控制字段不可用时不接受其下游，未选中的复选框值为空。
func siteFormFieldEnabled(f publish.FormField, decl map[string]publish.FormField, values map[string]string) bool {
	for depth := 0; f.ShowIfField != ""; depth++ {
		parent, ok := decl[f.ShowIfField]
		if !ok || depth >= len(decl) || values[parent.Name] != f.ShowIfValue {
			return false
		}
		f = parent
	}
	return true
}
