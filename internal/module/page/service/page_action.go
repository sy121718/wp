package pageservice

import (
	"context"
	"errors"
	"fmt"
	publish "go_wp/pkg/publish"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/builder"
)

func (s *Service) PublishedPagePath(ctx context.Context, projectID, pageID, lang string) (string, error) {
	return s.actionPagePath(ctx, projectID, "", pageID, lang, builder.CompileModePublish)
}

func (s *Service) actionPagePath(ctx context.Context, projectID, siteID, pageID, lang string, mode builder.CompileMode) (string, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(pageID) != nil || strings.TrimSpace(lang) == "" {
		return "", ErrInvalidParam
	}
	page, err := s.model.GetByID(ctx, pageID, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrPageNotFound
		}
		return "", err
	}
	if siteID != "" && page.SiteID != siteID {
		return "", ErrPageNotFound
	}
	publication, err := s.model.GetPublication(ctx, pageID, lang)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 仅已核验站点的预览可展示尚未发布的页面链接。损坏或失活的上线记录仍按原规则处理。
		if mode == builder.CompileModePreview && siteID != "" && !pageExcludesLang(page, lang) {
			return normalizePagePath(page.DraftPath)
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if publication.ArtifactID == nil || *publication.ArtifactID == "" {
		return "", nil
	}
	pub, err := s.publicationForSite(page.SiteID)
	if err != nil {
		return "", err
	}
	return publish.ActivePublishedPath(pub, s.store, publication.ActivePath, publication.ArtifactHash)
}

func (s *Service) buildActionOptions(ctx context.Context, projectID, siteID, lang, pageID, frozenPath string, mode builder.CompileMode) builder.CompileOption {
	return builder.WithPublishedActionPaths(func(id string) (string, error) {
		if siteID == "" {
			return "", ErrPageNotFound
		}
		if mode == builder.CompileModePublish && pageID != "" && id == pageID {
			return publish.NormalizeURL(frozenPath)
		}
		return s.actionPagePath(ctx, projectID, siteID, id, lang, mode)
	}, func(id string) (string, error) {
		locator, ok := s.blockStaleInstances.(presentationcontract.PublishedInstanceLocator)
		if !ok || locator == nil {
			return "", fmt.Errorf("已发布实例目标解析未装配")
		}
		return locator.PublishedInstancePath(ctx, projectID, id, lang)
	})
}
