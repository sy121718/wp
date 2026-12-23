package blockhttp

import (
	"context"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
	pagecontract "go_wp/internal/module/page/contract"
)

type singleRefCountStub struct {
	singleCalls int
}

func (s *singleRefCountStub) CountBlockReference(context.Context, string) (int64, error) {
	s.singleCalls++
	return 5, nil
}
func (s *singleRefCountStub) ListBlockSourceRefs(context.Context, string) ([]blockcontract.BlockUsage, error) {
	return nil, nil
}
func (s *singleRefCountStub) ListStalePages(context.Context, *pagecontract.StalePageListReq) (*pagecontract.StalePageListResp, error) {
	return &pagecontract.StalePageListResp{}, nil
}

type batchRefCountStub struct {
	singleRefCountStub
	batchCalls int
	lastIDs    []string
	counts     map[string]int64
}

func (s *batchRefCountStub) CountBlockReferences(_ context.Context, _ string, blockIDs []string) (map[string]int64, error) {
	s.batchCalls++
	s.lastIDs = append([]string(nil), blockIDs...)
	return s.counts, nil
}

func TestBlocksFillRefCountsAvoidsSingleRowStorm(t *testing.T) {
	single := &singleRefCountStub{}
	h := &Handle{pages: single}
	headers := []blockdto.BlockRow{{ID: "h1", ReuseMode: blockenums.ReuseGlobal}}
	footers := []blockdto.BlockRow{{ID: "f1", ReuseMode: blockenums.ReuseGlobal}}
	blocks := []blockdto.BlockRow{
		{ID: "b1", ReuseMode: blockenums.ReuseGlobal},
		{ID: "b2", ReuseMode: blockenums.ReuseTemplate},
	}

	h.fillRefCounts(context.Background(), "proj-1", headers, footers, blocks)
	if single.singleCalls != 0 {
		t.Fatalf("未提供批量端口时不得逐行调用 CountBlockReference，实际 %d 次", single.singleCalls)
	}
	for _, row := range []blockdto.BlockRow{headers[0], footers[0], blocks[0], blocks[1]} {
		if row.RefCount != -1 {
			t.Fatalf("未提供批量端口时 RefCount 应为 -1（未知），实际 %s=%d", row.ID, row.RefCount)
		}
	}

	batch := &batchRefCountStub{counts: map[string]int64{"h1": 2, "b1": 4}}
	hb := &Handle{pages: batch}
	hb.fillRefCounts(context.Background(), "proj-1", headers, footers, blocks)
	if batch.singleCalls != 0 || batch.batchCalls != 1 {
		t.Fatalf("批量端口应严格调用 1 次且不调用单行端口，实际 single=%d batch=%d", batch.singleCalls, batch.batchCalls)
	}
	if headers[0].RefCount != 2 || footers[0].RefCount != 0 || blocks[0].RefCount != 4 || blocks[1].RefCount != -1 {
		t.Fatalf("批量填充结果不正确: h1=%d f1=%d b1=%d b2=%d",
			headers[0].RefCount, footers[0].RefCount, blocks[0].RefCount, blocks[1].RefCount)
	}
}
