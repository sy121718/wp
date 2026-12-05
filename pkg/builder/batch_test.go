package builder

import (
	"context"
	"testing"
)

// TestCompileBatchMatchesSerial 校验批量并行编译与逐页串行结果逐字节一致，
// 且进度回调严格按输入顺序触发。
func TestCompileBatchMatchesSerial(t *testing.T) {
	set := mustComponentSet(t)
	pages := nodeCacheTestPages(t)

	serial := make([]compiledArtifact, 0, len(pages))
	for _, page := range pages {
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
		if err != nil {
			t.Fatalf("串行编译失败: %v", err)
		}
		serial = append(serial, artifactOf(compiled))
	}

	for _, workers := range []int{1, 4} {
		cache := NewMemoryNodeCache(32)
		var progress []int
		jobs := make([]BatchJob, 0, len(pages))
		for _, page := range pages {
			jobs = append(jobs, BatchJob{
				Page:    page,
				Options: []CompileOption{WithComponentSet(set), WithCompileMode(CompileModePublish)},
			})
		}
		results, err := CompileBatch(context.Background(), jobs, BatchOptions{
			Workers: workers,
			Cache:   cache,
			Progress: func(p BatchProgress) {
				progress = append(progress, p.Index)
			},
		})
		if err != nil {
			t.Fatalf("workers=%d 批量编译失败: %v", workers, err)
		}
		if len(results) != len(pages) {
			t.Fatalf("workers=%d 结果数不符: %d", workers, len(results))
		}
		for i, result := range results {
			if result.Err != nil {
				t.Fatalf("workers=%d 第 %d 页失败: %v", workers, i, result.Err)
			}
			got := artifactOf(result.Compiled)
			if got.HTML != serial[i].HTML || got.CSS != serial[i].CSS {
				t.Fatalf("workers=%d 第 %d 页与串行不一致", workers, i)
			}
		}
		for i, index := range progress {
			if index != i {
				t.Fatalf("workers=%d 进度回调顺序不符：第 %d 次收到 index=%d", workers, i, index)
			}
		}
	}
}

// TestCompileBatchReportsPageFailure 校验单页失败不拖垮整批，错误留在该页结果里。
func TestCompileBatchReportsPageFailure(t *testing.T) {
	set := mustComponentSet(t)
	pages := nodeCacheTestPages(t)
	broken, err := ParsePage([]byte(`{"settings":{},"root":[{"id":"x","type":"core.不存在的组件","props":{}}]}`))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}

	results, err := CompileBatch(context.Background(), []BatchJob{
		{Page: pages[0], Options: []CompileOption{WithComponentSet(set), WithCompileMode(CompileModePublish)}},
		{Page: broken, Options: []CompileOption{WithComponentSet(set), WithCompileMode(CompileModePublish)}},
	}, BatchOptions{Workers: 2})
	if err != nil {
		t.Fatalf("批量编译不应整体失败: %v", err)
	}
	if results[0].Err != nil {
		t.Fatalf("第 0 页应成功: %v", results[0].Err)
	}
	if results[1].Err == nil {
		t.Fatal("第 1 页应报错")
	}
	failed := BatchErrors(results)
	if len(failed) != 1 || failed[0].Index != 1 {
		t.Fatalf("BatchErrors 结果不符: %+v", failed)
	}
}
