package publish

import (
	"context"
	"errors"
)

// RebuildBatch 去重后交给重建服务，保留调用方的取消信号、事务和入队结果。
func RebuildBatch(ctx context.Context, rebuilder StaleRebuilder, ids []string) error {
	batch := uniqueIDs(ids)
	if len(batch) == 0 {
		return nil
	}
	if rebuilder == nil {
		return errors.New("未接入重建服务")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return rebuilder.RebuildStale(ctx, batch)
}

func uniqueIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
