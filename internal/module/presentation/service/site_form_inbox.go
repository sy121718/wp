package presentationservice

import (
	"context"
	"slices"
	"strings"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/publish"
)

// FormInbox 通过可见页面的真实工程、语言与激活清单定位表单，不用草稿或浏览器提供的工程查询收件。
func (s *Service) FormInbox(ctx context.Context, req *presentationdto.SiteFormInboxQuery) (*presentationcontract.SiteFormInbox, error) {
	if req == nil {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	if strings.TrimSpace(req.PageID) == "" {
		return s.emptyFormInbox(ctx, req.Locale)
	}
	projectID, err := s.actionPages.ProjectOfPage(ctx, req.PageID)
	if err != nil {
		return nil, err
	}
	project, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil {
		return nil, err
	}
	locale := req.Locale
	if locale == "" {
		locale, err = s.project.DefaultLocale(ctx, projectID)
		if err != nil {
			return nil, err
		}
	}
	path, err := s.actionPages.PublishedPagePath(ctx, projectID, req.PageID, locale)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	art, _, err := s.publication.ActiveArtifact(s.store, path)
	if err != nil {
		return nil, err
	}
	if art == nil || art.Manifest.SourceType != publish.SourceTypePage || art.Manifest.SourceID != req.PageID ||
		art.Manifest.References == nil || art.Manifest.References.ProjectID != projectID ||
		art.Manifest.CanonicalPath != path || art.Manifest.Lang != locale {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	inbox := &presentationcontract.SiteFormInbox{PageID: req.PageID, ProjectID: projectID, ProjectName: project.Name, Path: path, Locale: locale, Instance: req.Instance}
	for _, form := range art.Manifest.Forms {
		inbox.Forms = append(inbox.Forms, form.Instance)
	}
	slices.Sort(inbox.Forms)
	if inbox.Instance == "" {
		if len(inbox.Forms) == 0 {
			return inbox, nil
		}
		inbox.Instance = inbox.Forms[0]
	} else if !slices.Contains(inbox.Forms, inbox.Instance) {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, 20, 100)
	rows, pg, err := s.m.ListFormSubmissions(ctx, formSubmissionSource(&art.Manifest), inbox.Instance, page, limit)
	if err != nil {
		return nil, err
	}
	inbox.Pagination = pg
	for _, row := range rows {
		receipt := presentationcontract.SiteFormReceipt{CreatedAt: row.CreateTime}
		if err := json.Unmarshal(row.Payload, &receipt.Fields); err != nil {
			return nil, err
		}
		inbox.Rows = append(inbox.Rows, receipt)
	}
	return inbox, nil
}

func (s *Service) emptyFormInbox(ctx context.Context, locale string) (*presentationcontract.SiteFormInbox, error) {
	projects, err := s.project.List(ctx)
	if err != nil {
		return nil, err
	}
	pid := projectcontract.PickSelected("", projects)
	pname := ""
	for _, p := range projects {
		if p.ID == pid {
			pname = p.Name
			break
		}
	}
	if locale == "" && pid != "" {
		locale, _ = s.project.DefaultLocale(ctx, pid)
	}
	return &presentationcontract.SiteFormInbox{
		ProjectID: pid, ProjectName: pname, Path: "—", Locale: locale,
	}, nil
}
