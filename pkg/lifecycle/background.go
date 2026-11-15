package lifecycle

import (
	"context"
	"sync"
)

// BackgroundTask 是装配期登记的一个后台循环。
//
// Name 只用于诊断与日志；Start 在装配完成后统一调用，返回的函数必须等待
// 在途一轮结束。任务之间按登记顺序启动、按逆序停止。
type BackgroundTask struct {
	Name  string
	Start func(context.Context) func()
}

// StartBackground 按登记顺序启动任务，返回一个幂等的逆序停止函数。
//
// ctx 是装配级上下文；调用方应在关闭数据库之前先取消 ctx，再调用返回的停止函数。
// 这里再包一层幂等，避免装配层与调用方重复停止同一次任务。
func StartBackground(ctx context.Context, tasks ...BackgroundTask) func() {
	if ctx == nil {
		ctx = context.Background()
	}
	stops := make([]func(), 0, len(tasks))
	for _, task := range tasks {
		if task.Start == nil {
			continue
		}
		if stop := task.Start(ctx); stop != nil {
			stops = append(stops, stop)
		}
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			for i := len(stops) - 1; i >= 0; i-- {
				stops[i]()
			}
		})
	}
}
