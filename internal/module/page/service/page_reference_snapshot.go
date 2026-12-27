package pageservice

import (
	"context"

	"go_wp/internal/builder/publish"
	"go_wp/pkg/builder/core"
)

func (s *Service) freezeReferences(ctx context.Context, projectID string, doc []byte) (*pipeline.ReferenceSnapshot, error) {
	if frozen := pipeline.ReferenceSnapshotFromContext(ctx, projectID); frozen != nil {
		return frozen, nil
	}
	var navigation core.NavigationResolver
	if s.navigation != nil {
		navigation = &pipeline.NavigationAdapter{Svc: s.navigation, Project: s.project, Ctx: ctx, ProjectID: projectID}
	}
	return pipeline.FreezeReferences(ctx, projectID, doc, s.blocks, s.structureTemplates, navigation, nil)
}
