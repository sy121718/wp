package builder

import (
	"context"

	"go_wp/pkg/task"
)

// BatchJob 是一次批量编译里的一个页面（可选带自己的语言与缓存）。
//
// 每页独立编译：CSS 桶、特征集与依赖采集器都是页内累积器，
// 跨页只共享只读的组件模板 Set 与节点缓存。
type BatchJob struct {
	Page    *Page
	Options []CompileOption
}

// BatchResult 是一页的编译结果；Index 与输入下标一一对应。
type BatchResult struct {
	Index    int
	Compiled *CompiledPage
	Err      error
}

// BatchProgress 是一条进度通知（按输入顺序触发，done 从 1 开始）。
type BatchProgress struct {
	Index int
	Done  int
	Total int
	Err   error
}

// BatchOptions 是批量编译的并发与进度配置。
type BatchOptions struct {
	// Workers 是并发上限；<=0 表示不限并发。
	Workers int
	// Cache 是可选的节点级缓存（多页共享同一份，跨页复用同一节点产物）。
	Cache NodeArtifactCache
	// Progress 在每页完成后调用；调用发生在聚合阶段，因此顺序确定。
	Progress func(BatchProgress)
}

// CompileBatch 并发编译一批页面，结果严格按输入下标保序。
//
// 并发等价性由调用方保证：每个 Job 的 Options 自带 Set 与语言，
// 函数本身不共享可变状态（除传入的缓存，它内部有锁）。
func CompileBatch(ctx context.Context, jobs []BatchJob, opts BatchOptions) ([]BatchResult, error) {
	if len(jobs) == 0 {
		return []BatchResult{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	results, err := task.Map(ctx, opts.Workers, jobs, func(ctx context.Context, job BatchJob) (BatchResult, error) {
		options := make([]CompileOption, 0, len(job.Options)+2)
		options = append(options, job.Options...)
		options = append(options, WithContext(ctx))
		if opts.Cache != nil {
			options = append(options, WithNodeCache(opts.Cache))
		}
		compiled, compileErr := Compile(job.Page, options...)
		// 单页失败不在 Map 里中断整批：结果里带错误，由调用方决定是否放弃。
		return BatchResult{Compiled: compiled, Err: compileErr}, nil
	})
	if err != nil {
		return nil, err
	}

	for i := range results {
		results[i].Index = i
		if opts.Progress != nil {
			opts.Progress(BatchProgress{Index: i, Done: i + 1, Total: len(results), Err: results[i].Err})
		}
	}
	return results, nil
}

// BatchErrors 汇总批量编译里失败的页（用于一次性上报）。
func BatchErrors(results []BatchResult) []BatchResult {
	failed := make([]BatchResult, 0, 4)
	for _, result := range results {
		if result.Err != nil {
			failed = append(failed, result)
		}
	}
	return failed
}
