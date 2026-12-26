package aiservice

import (
	"context"
	"errors"
	"testing"
	"time"

	aimodel "go_wp/internal/module/ai/model"
)

type failedCallRecorder struct {
	requests chan bool
}

func (r failedCallRecorder) Insert(ctx context.Context, _ *aimodel.AICallLogEntity) error {
	deadline, ok := ctx.Deadline()
	r.requests <- ok && ctx.Err() == nil && time.Until(deadline) <= callLogTimeout
	return errors.New("模拟流水写入失败")
}

func TestRecordSessionCallBeforeReturn(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	writer := failedCallRecorder{requests: make(chan bool, 4)}
	svc := Service{calls: writer}
	svc.recordCall(ctx, &aimodel.AICallLogEntity{SessionID: 4})
	if len(writer.requests) != 1 || !<-writer.requests {
		t.Fatal("会话流水应在返回前独立于原请求取消信号限时写入一次")
	}
}
