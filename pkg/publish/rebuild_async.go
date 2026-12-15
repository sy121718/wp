package publish

import (
	"context"

	"go_wp/pkg/logger"
)

// RebuildAsync 在后台重建一批已标记待重建的产物。
//
// 标记成功就代表「这些内容已经过期」，重建是收尾动作：失败只记录，产物保持
// 待重建状态，下一次触发会重新带上它们。调用方（HTTP 写路径、启动编排、
// 变更传播）不该被重建耗时或阻塞。
func RebuildAsync(scene string, rebuilder StaleRebuilder, ids []string) {
	batch := uniqueIDs(ids)
	if len(batch) == 0 || rebuilder == nil {
		return
	}
	// 不再自行起裸 goroutine：调用方必须在任务宿主（build_jobs worker / task.Runner）
	// 中调度；这里同步执行，由宿主决定并发与生命周期。
	if err := rebuilder.RebuildStale(context.Background(), batch); err != nil {
		logger.Scene(scene).With("count", len(batch)).
			Error(err, "变更后的自动重建失败（相关内容保持待重建，等下次触发）")
	}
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
