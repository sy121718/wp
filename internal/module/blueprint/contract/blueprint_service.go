package blueprintcontract

import (
	"context"
	json "go_wp/pkg/jsonx"

	blueprintdto "go_wp/internal/module/blueprint/dto"
)

type BlueprintService interface {
	ListVisibleForProject(ctx context.Context, projectID, kind string) ([]*blueprintdto.BlueprintResp, error)

	InitLatestPageDocumentForProject(ctx context.Context, projectID, blueprintID string) (json.RawMessage, error)
}
