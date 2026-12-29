package presentationservice

import (
	"context"
	"errors"
	"fmt"
	presentationdto "go_wp/internal/module/presentation/dto"
	publish "go_wp/pkg/publish"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	"go_wp/pkg/builder"
)

// ActiveInstancePaths 核验本次实例查询已取得的各语种激活记录，避免逐语种重新查询实例及发布表。
func (s *Service) ActiveInstancePaths(siteID string, publications []presentationdto.InstancePublicationResp) ([]presentationdto.ActiveInstancePath, error) {
	var store publish.PublicationStore
	var paths []presentationdto.ActiveInstancePath
	for _, row := range publications {
		if row.ArtifactID == nil || *row.ArtifactID == "" || row.ArtifactHash == "" || row.ActivePath == "" || strings.TrimSpace(row.Lang) == "" {
			continue
		}
		if store == nil {
			var err error
			store, err = s.publicationForSite(siteID)
			if err != nil {
				return nil, err
			}
		}
		path, err := publish.ActivePublishedPath(store, s.store, row.ActivePath, row.ArtifactHash)
		if err != nil {
			return nil, err
		}
		if path != "" {
			paths = append(paths, presentationdto.ActiveInstancePath{Lang: row.Lang, Path: path})
		}
	}
	return paths, nil
}

func (s *Service) PublishedInstancePath(ctx context.Context, projectID, instanceID, lang string) (string, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(instanceID) != nil || strings.TrimSpace(lang) == "" {
		return "", presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	instance, err := s.m.GetInstance(ctx, projectID, instanceID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && instance.DeletedAt != nil) {
		return "", presentationenums.Err(presentationenums.ErrNotFound)
	}
	if err != nil {
		return "", err
	}
	publication, err := s.m.GetPublication(ctx, instanceID, lang)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if publication.ArtifactID == nil || *publication.ArtifactID == "" {
		return "", nil
	}
	pub, err := s.publicationForSite(instance.SiteID)
	if err != nil {
		return "", err
	}
	return publish.ActivePublishedPath(pub, s.store, publication.ActivePath, publication.ArtifactHash)
}

func (s *Service) publishedActionOptions(ctx context.Context, projectID, lang string) builder.CompileOption {
	return builder.WithPublishedActionPaths(func(id string) (string, error) {
		if s.actionPages == nil {
			return "", fmt.Errorf("已发布页面目标解析未装配")
		}
		return s.actionPages.PublishedPagePath(ctx, projectID, id, lang)
	}, func(id string) (string, error) {
		return s.PublishedInstancePath(ctx, projectID, id, lang)
	})
}

// ArchiveStates 在站点内批量读取归档。任一语言存在有效发布路径才算已发布。
func (s *Service) ArchiveStates(ctx context.Context, projectID, siteID, entityType string, entityIDs []string) (map[string]presentationdto.ArchiveState, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(siteID) != nil || entityType == "" {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	rows, err := s.m.ListArchiveStates(ctx, projectID, siteID, entityType, entityIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]presentationdto.ArchiveState, len(rows))
	var pub publish.PublicationStore
	for _, row := range rows {
		state := out[row.EntityID]
		state.InstanceID = row.InstanceID
		state.URLPath, state.TemplateID = row.URLPath, row.TemplateID
		state.HasCustomLanding = row.RenderMode == presentationdto.RenderModeDocument
		if !state.Published && row.ActivePath != "" && row.ArtifactHash != "" {
			if pub == nil {
				pub, err = s.publicationForSite(siteID)
				if err != nil {
					return nil, err
				}
			}
			path, err := publish.ActivePublishedPath(pub, s.store, row.ActivePath, row.ArtifactHash)
			if err != nil {
				return nil, err
			}
			state.Published = path != ""
			state.ActivePath = path
		}
		out[row.EntityID] = state
	}
	return out, nil
}

// NavigationPaths 使用该站点实际生效路径，未发布或激活产物缺失时不把配置路径当作可用链接。
func (s *Service) NavigationPaths(ctx context.Context, projectID, siteID, entityType string) (map[string]string, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(siteID) != nil || strings.TrimSpace(entityType) == "" {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	rows, err := s.m.NavigationPaths(ctx, projectID, siteID, entityType)
	if err != nil {
		return nil, err
	}
	return s.activeEntityPaths(ctx, siteID, rows)
}

// PublishedSiteEntityPaths 不读取工程主语言路径，批量核对展示实例、投放和该语言的发布记录。
func (s *Service) PublishedSiteEntityPaths(ctx context.Context, projectID, siteID, entityType, lang string, entityIDs []string) (map[string]string, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(siteID) != nil || strings.TrimSpace(entityType) == "" || strings.TrimSpace(lang) == "" {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	rows, err := s.m.ListSiteDetailPaths(ctx, projectID, siteID, entityType, lang, normalizeLocatorIDs(entityIDs))
	if err != nil {
		return nil, err
	}
	return s.activeEntityPaths(ctx, siteID, rows)
}

func (s *Service) activeEntityPaths(ctx context.Context, siteID string, rows []presentationmodel.NavigationPathRow) (map[string]string, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	pub, err := s.publicationForSite(siteID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if out[row.EntityID] != "" {
			continue
		}
		path, err := publish.ActivePublishedPath(pub, s.store, row.ActivePath, row.ArtifactHash)
		if err != nil {
			return nil, err
		}
		if path != "" {
			out[row.EntityID] = path
		}
	}
	return out, nil
}
