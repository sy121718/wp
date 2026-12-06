package presentationservice

import (
	"context"
	"strings"

	"go_wp/internal/builder/publish"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/publish"
)

func (s *Service) ListActionTargetReferences(ctx context.Context, projectID, targetKind, targetID string) ([]source.ActionTargetReference, error) {
	rows, err := s.m.ListInstances(ctx, projectID, "")
	if err != nil {
		return nil, err
	}
	var out []source.ActionTargetReference
	for _, row := range rows {
		if len(row.OverrideDocument) == 0 {
			continue
		}
		hit, err := builder.ReferencesActionTarget(row.OverrideDocument, targetKind, targetID)
		if err != nil {
			return nil, err
		}
		if hit {
			out = append(out, source.ActionTargetReference{SourceKind: "presentation", SourceID: row.ID})
		}
	}

	key := pipeline.PageTargetKey(targetID)
	if targetKind == "presentation" {
		key = pipeline.PresentationTargetKey(targetID)
	}
	compiled, err := s.m.ListTargetDependencyInstances(ctx, projectID, key.Kind, key.Key)
	if err != nil {
		return nil, err
	}
	for _, id := range compiled {
		out = append(out, source.ActionTargetReference{SourceKind: "presentation", SourceID: id})
	}

	return out, nil
}

func (s *Service) ensureActionTargetUnused(ctx context.Context, projectID, id string) error {
	reader := s.actionTargetReferences

	if reader == nil {
		reader = s
	}
	refs, err := reader.ListActionTargetReferences(ctx, projectID, "presentation", id)
	if err != nil {
		return err
	}
	items := make([]publish.ActionTargetRefItem, len(refs))
	for i, ref := range refs {
		items[i] = publish.ActionTargetRefItem{SourceKind: ref.SourceKind, SourceID: ref.SourceID}
	}
	return publish.CheckActionTargetUnused(items, "presentation", id, presentationenums.ActionTargetInUse())
}

func (s *Service) invalidateActionTarget(ctx context.Context, id string) {
	if s.actionTargetInvalidator != nil {
		key := pipeline.PresentationTargetKey(id)
		s.actionTargetInvalidator.Invalidate(ctx, key.Kind, key.Key)
	}
}

func (s *Service) invalidateURLDependencies(ctx context.Context, entityType, entityID string) {
	if s.actionTargetInvalidator == nil {
		return
	}
	et := strings.TrimSpace(entityType)
	eid := strings.TrimSpace(entityID)
	if et == "" {
		return
	}
	if eid != "" {
		dk := publish.DirectContentKey(et, eid)
		s.actionTargetInvalidator.Invalidate(ctx, dk.Kind, dk.Key)
	}
	ck := publish.ContentCollectionKey(et)
	s.actionTargetInvalidator.Invalidate(ctx, ck.Kind, ck.Key)
}
