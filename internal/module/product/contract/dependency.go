package productcontract

import (
	"context"

	"go_wp/pkg/publish"
)

type DependencyInvalidator interface {
	Invalidate(ctx context.Context, kind, key string)
	InvalidateBatch(ctx context.Context, keys []publish.DepKey)
}
