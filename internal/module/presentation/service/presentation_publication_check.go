package presentationservice

import (
	"context"
	"strings"

	"github.com/google/uuid"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
)

// CheckEntityPublications 只核对本地发布证据。站点启用、实体投放、外网可访问性须由调用方分别判断。
func (s *Service) CheckEntityPublications(ctx context.Context, projectID, entityType, entityID string, targets []presentationcontract.PublicationTarget) ([]presentationcontract.PublicationCheck, error) {
	if len(targets) > presentationcontract.MaxPublicationTargets || uuid.Validate(projectID) != nil || uuid.Validate(entityID) != nil || strings.TrimSpace(entityType) == "" {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	indices := make(map[presentationcontract.PublicationTarget]int, len(targets))
	checks := make([]presentationcontract.PublicationCheck, len(targets))
	for i, target := range targets {
		_, duplicate := indices[target]
		if duplicate || uuid.Validate(target.SiteID) != nil || target.Lang == "" || strings.TrimSpace(target.Lang) != target.Lang {
			return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		indices[target] = i
		checks[i] = presentationcontract.PublicationCheck{SiteID: target.SiteID, Lang: target.Lang, State: presentationcontract.PublicationMissing}
	}
	if len(targets) == 0 {
		return checks, nil
	}
	rows, err := s.m.DetailPublications(ctx, projectID, entityType, entityID, targets)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		target := presentationcontract.PublicationTarget{SiteID: row.SiteID, Lang: row.Lang}
		i, ok := indices[target]
		if !ok {
			return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		delete(indices, target)
		checks[i].State, checks[i].Path = s.checkDetailPublication(ctx, projectID, row)
	}
	return checks, nil
}

// 账本与产物使用同一实例、语言和哈希。站点隔离由空间和路径读锁共同保证。
func (s *Service) checkDetailPublication(ctx context.Context, projectID string, row presentationmodel.DetailPublicationRow) (string, string) {
	if row.PathPending || row.ArtifactID == nil {
		return presentationcontract.PublicationMissing, ""
	}
	path, err := publish.NormalizeURL(row.ActivePath)
	if err != nil || path != row.ActivePath || row.StoredHash == nil || *row.StoredHash != row.ArtifactHash || row.ArtifactHash == "" {
		return presentationcontract.PublicationMismatch, ""
	}
	if s.store == nil {
		return presentationcontract.PublicationUnknown, ""
	}
	state := presentationcontract.PublicationMismatch
	err = s.withPathRead(row.SiteID+":"+path, func() error {
		store, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), row.SiteID)
		if err != nil {
			return err
		}
		active, guard, err := store.ActiveArtifact(s.store, path)
		if err != nil {
			return err
		}
		if !rollbackTargetMatches(active, projectID, row.InstanceID, row.Lang) || active.CanonicalPath != path || active.Hash != row.ArtifactHash {
			return nil
		}
		switch {
		case row.Stale:
			state = presentationcontract.PublicationStale
		case guard != nil:
			state = presentationcontract.PublicationGuarded
		default:
			state = presentationcontract.PublicationActive
		}
		return nil
	})
	if err != nil {
		logger.SceneCtx("presentation", ctx).Error(err, "核对站点激活产物失败")
		return presentationcontract.PublicationUnknown, ""
	}
	if state == presentationcontract.PublicationMismatch {
		return state, ""
	}
	return state, path
}
