package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSetJSONKeepTTLIfExistsHandlesMissingAndHit(t *testing.T) {
	UseMemory(t)
	ctx := context.Background()

	updated, err := SetJSONKeepTTLIfExists(ctx, "missing:key", map[string]int{"v": 1})
	if err != nil {
		t.Fatalf("键不存在不应报错: %v", err)
	}
	if updated {
		t.Fatal("键不存在时 updated 应为 false")
	}

	if err := SetJSON(ctx, "exist:key", map[string]int{"v": 1}, 5*time.Minute); err != nil {
		t.Fatalf("SetJSON 失败: %v", err)
	}
	updated, err = SetJSONKeepTTLIfExists(ctx, "exist:key", map[string]int{"v": 2})
	if err != nil || !updated {
		t.Fatalf("已存在键刷新应返回 true,nil: updated=%v err=%v", updated, err)
	}
	got, err := GetJSON[map[string]int](ctx, "exist:key")
	if err != nil || got["v"] != 2 {
		t.Fatalf("刷新后读取值异常: got=%v err=%v", got, err)
	}
	rem, err := TTL(ctx, "exist:key")
	if err != nil || rem <= 0 {
		t.Fatalf("KeepTTL 应保留正剩余时间: rem=%v err=%v", rem, err)
	}
}

func TestRememberJSONIsolatesCallerCancellationAndClonesValues(t *testing.T) {
	UseMemory(t)

	var loads atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})

	loader := func(_ context.Context) ([]string, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		<-release
		return []string{"a", "b"}, nil
	}

	ctxA, cancelA := context.WithCancel(context.Background())
	errChA := make(chan error, 1)
	go func() {
		_, err := RememberJSON(ctxA, "shared:list", time.Minute, 0, loader)
		errChA <- err
	}()

	<-started

	var (
		wg   sync.WaitGroup
		gotB []string
		errB error
		gotC []string
		errC error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		gotB, errB = RememberJSON(context.Background(), "shared:list", time.Minute, 0, loader)
	}()
	go func() {
		defer wg.Done()
		gotC, errC = RememberJSON(context.Background(), "shared:list", time.Minute, 0, loader)
	}()

	// 首个调用方取消，不应连坐等待中的正常调用方 B/C。
	cancelA()
	if err := <-errChA; !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消调用方应拿到 context.Canceled, got=%v", err)
	}

	close(release)
	wg.Wait()

	if errB != nil || errC != nil {
		t.Fatalf("存活调用方不应被连坐取消: errB=%v errC=%v", errB, errC)
	}
	if loads.Load() != 1 {
		t.Fatalf("并发回源应只执行 1 次: got=%d", loads.Load())
	}

	// 修改 B 的切片不应污染 C 或后续读取。
	gotB[0] = "mutated"
	if gotC[0] != "a" {
		t.Fatalf("并发调用方共享了同一底层数组: gotC=%v", gotC)
	}
	fresh, err := GetJSON[[]string](context.Background(), "shared:list")
	if err != nil || fresh[0] != "a" {
		t.Fatalf("缓存内数据被调用方污染: fresh=%v err=%v", fresh, err)
	}
}
