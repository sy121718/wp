package projectservice

import (
	"context"

	projectcontract "go_wp/internal/module/project/contract"
)

func (s *Service) ListFeatureProjects(ctx context.Context, mask projectcontract.FeatureSet) ([]projectcontract.ProjectResp, error) {
	snap := s.features.current.Load()
	if snap == nil || !snap.running.Has(mask) {
		return nil, nil
	}
	rows, err := s.model.FeatureProjects(ctx, true)
	if err != nil {
		return nil, err
	}
	var selected []projectcontract.ProjectResp
	for _, r := range rows {
		if snap.projects[r.ID].running.Has(mask) {
			selected = append(selected, projectcontract.ProjectResp{ID: r.ID, Name: r.Name})
		}
	}
	return selected, nil
}

func (s *Service) ListFeatureSites(ctx context.Context, project string, mask projectcontract.FeatureSet) ([]projectcontract.SiteResp, error) {
	snap := s.features.current.Load()
	if snap == nil || !snap.projects[project].running.Has(mask) {
		return nil, nil
	}
	active := snap.projects[project].active
	rows, err := s.model.FeatureSites(ctx, project)
	if err != nil {
		return nil, err
	}
	var selected []projectcontract.SiteResp
	for _, r := range rows {
		if active[r.ID].Has(mask) {
			selected = append(selected, projectcontract.SiteResp{ID: r.ID, ProjectID: project, Name: r.Name, IsDefault: r.IsDefault})
		}
	}
	return selected, nil
}
