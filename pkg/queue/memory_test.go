package queue

import (
	"context"
	json "go_wp/pkg/jsonx"
	"testing"
	"time"
)

func TestUseMemoryRecordsAndDrainsTasks(t *testing.T) {
	mem := UseMemory(t)

	var handled []string
	Register("demo:hello", func(_ context.Context, raw []byte) error {
		var body struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
		handled = append(handled, body.Name)
		return nil
	})

	task := NewTask("demo:hello", WithMaxRetry(3))
	if err := task.Enqueue(map[string]string{"name": "first"}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if err := task.EnqueueIn(5*time.Second, map[string]string{"name": "delayed"}); err != nil {
		t.Fatalf("EnqueueIn: %v", err)
	}
	if mem.Count("demo:hello") != 2 {
		t.Fatalf("入队计数应为 2, got=%d", mem.Count("demo:hello"))
	}

	if err := mem.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if len(handled) != 2 || handled[0] != "first" || handled[1] != "delayed" {
		t.Fatalf("Drain 消费结果不符: %v", handled)
	}
	if mem.Count("") != 0 {
		t.Fatalf("Drain 后待处理队列应为空, got=%d", mem.Count(""))
	}
}
