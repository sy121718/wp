package productcontract

import (
	"context"

	"go_wp/pkg/publish"
)

type DependencyInvalidator interface {
	InvalidateProjectBatch(ctx context.Context, projectID string, keys []publish.DepKey) error
}
