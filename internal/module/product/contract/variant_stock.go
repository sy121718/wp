package productcontract

import (
	"context"

	inventorycontract "go_wp/internal/module/inventory/contract"
)

type WarehouseRef = inventorycontract.WarehouseRef

type VariantAvailabilityPort interface {
	AvailableQuantities(ctx context.Context, projectID string, variantIDs []string) (out map[string]int, err error)
}

type VariantAvailabilityLookupPort interface {
	VariantAvailabilities(ctx context.Context, projectID string, variantIDs []string) (map[string]int, error)
}
