package blockhttp

import (
	"context"
	"testing"

	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
)

func TestBlocksFillRefCountsUsesBatchCallback(t *testing.T) {
	h := &Handle{}
	headers := []blockdto.BlockRow{{ID: "h1", ReuseMode: blockenums.ReuseGlobal}}
	footers := []blockdto.BlockRow{{ID: "f1", ReuseMode: blockenums.ReuseGlobal}}
	blocks := []blockdto.BlockRow{
		{ID: "b1", ReuseMode: blockenums.ReuseGlobal},
		{ID: "b2", ReuseMode: blockenums.ReuseTemplate},
	}

	h.fillRefCounts(context.Background(), "proj-1", headers, footers, blocks)
	for _, row := range []blockdto.BlockRow{headers[0], footers[0], blocks[0], blocks[1]} {
		if row.RefCount != -1 {
			t.Fatalf("未提供批量回调时 RefCount 应为 -1（未知），实际 %s=%d", row.ID, row.RefCount)
		}
	}

	batchCalls := 0
	var lastIDs []string
	hb := &Handle{
		countBlockRefs: func(_ context.Context, _ string, blockIDs []string) (map[string]int64, error) {
			batchCalls++
			lastIDs = append([]string(nil), blockIDs...)
			return map[string]int64{"h1": 2, "b1": 4}, nil
		},
	}
	hb.fillRefCounts(context.Background(), "proj-1", headers, footers, blocks)
	if batchCalls != 1 || len(lastIDs) != 3 {
		t.Fatalf("批量回调应严格调用 1 次且仅传 global 块，实际 calls=%d ids=%v", batchCalls, lastIDs)
	}
	if headers[0].RefCount != 2 || footers[0].RefCount != 0 || blocks[0].RefCount != 4 || blocks[1].RefCount != -1 {
		t.Fatalf("批量填充结果不正确: h1=%d f1=%d b1=%d b2=%d",
			headers[0].RefCount, footers[0].RefCount, blocks[0].RefCount, blocks[1].RefCount)
	}
}
