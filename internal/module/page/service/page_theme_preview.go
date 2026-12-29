package pageservice

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	pagecontract "go_wp/internal/module/page/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

var _ projectcontract.ThemePreviewer = (*Service)(nil)

// ThemePreviewPages 只读本站点目录和页面摘要，同路径的多站点页面按站点区分。
func (s *Service) ThemePreviewPages(ctx context.Context, projectID string) ([]projectcontract.ThemePreviewPage, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	if s.sites == nil {
		return nil, ErrInvalidParam
	}
	sites, err := s.sites.ListSites(ctx, projectID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(sites))
	for _, site := range sites {
		if site.ProjectID != projectID || site.ID == "" {
			return nil, ErrInvalidParam
		}
		names[site.ID] = site.Name
	}
	rows, err := s.model.ListPageTitles(ctx, projectID, "")
	if err != nil {
		return nil, err
	}
	out := make([]projectcontract.ThemePreviewPage, 0, len(rows))
	for _, row := range rows {
		name, ok := names[row.SiteID]
		if !ok {
			continue
		}
		out = append(out, projectcontract.ThemePreviewPage{
			ID: row.ID, Title: strings.TrimSpace(row.SEOTitle), DraftPath: row.DraftPath, SiteName: name,
		})
	}
	return out, nil
}

// CompileThemePreview 只替换本次编译的站点副本。预览范围、地址和草稿均取自数据库。
func (s *Service) CompileThemePreview(ctx context.Context, projectID, pageID string, appearance json.RawMessage) ([]byte, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	if uuid.Validate(pageID) != nil {
		return nil, ErrInvalidParam
	}
	row, err := s.model.GetByID(ctx, pageID, projectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPageNotFound
	}
	if err != nil {
		return nil, err
	}
	if row == nil || row.ProjectID != projectID || strings.TrimSpace(row.SiteID) == "" {
		return nil, ErrPageNotFound
	}
	site, err := s.draftSite(ctx, projectID, row.SiteID)
	if err != nil {
		return nil, err
	}
	preview := *site
	preview.Appearance = appearance
	ctx = pagecontract.WithPreviewPageID(ctx, row.ID)
	return s.renderPreview(ctx, row.DraftDocument, projectID, &preview, row.DraftPath, row.ID, site.DefaultLang, builder.WithInertPreview())
}
