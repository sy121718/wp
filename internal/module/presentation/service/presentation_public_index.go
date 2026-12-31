package presentationservice

import (
	"context"
	"github.com/google/uuid"
	projectcontract "go_wp/internal/module/project/contract"
	"strings"
)

func (s *Service) PublishedEntityIndex(ctx context.Context, projectID, siteID, entityType, lang string) (map[string]string, error) {
	if uuid.Validate(projectID) != nil || (siteID != "" && uuid.Validate(siteID) != nil) || strings.TrimSpace(entityType) == "" {
		return map[string]string{}, nil
	}
	if strings.TrimSpace(lang) == "" {
		lang = projectcontract.DefaultLocale(ctx, s.project, projectID)
	}
	return s.m.ListPublicEntityPaths(ctx, projectID, siteID, entityType, lang)
}
