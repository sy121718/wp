package presentationservice

import (
	"context"
	"sync"

	"go_wp/internal/builder/publish"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/pkg/builder/core"
)

func (s *Service) freezeReferences(ctx context.Context, projectID, entityType, entityID string, doc []byte) (*pipeline.ReferenceSnapshot, error) {
	if frozen := pipeline.ReferenceSnapshotFromContext(ctx, projectID); frozen != nil {
		return frozen, nil
	}
	var navigation core.NavigationResolver
	if s.navigation != nil {
		navigation = &pipeline.NavigationAdapter{Svc: s.navigation, Project: s.project, Ctx: ctx, ProjectID: projectID}
	}
	// 只在模板（含嵌套的全局块）实际使用文章正文或商品描述时读取实体，同一份快照只读一次。
	var entity *pipeline.EntityReferences
	if entityType == entityTypeArticle || entityType == entityTypeProduct {
		entity = &pipeline.EntityReferences{Type: entityType}
		entity.Resolve = sync.OnceValues(func() (core.ContentResolver, error) {
			if s.registry == nil {
				return nil, presentationenums.Err(presentationenums.ErrRegistryMissing)
			}
			return s.registry.ResolverFor(core.WithBuildProjectID(ctx, projectID), entityType, entityID)
		})
	}
	return pipeline.FreezeReferences(ctx, projectID, doc, s.blocks, s, navigation, entity)
}
