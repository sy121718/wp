package projectservice

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
)

func TestFeatureSubscriptionReentry(t *testing.T) {
	var svc Service
	const mask = projectcontract.FeatureFormNotify
	update := func(on bool) {
		t.Helper()
		if err := svc.features.update(func(_ map[string]projectFeatures) (map[string]projectFeatures, error) {
			if !on {
				return nil, nil
			}
			return map[string]projectFeatures{"p": {mask: mask, running: mask}}, nil
		}); err != nil {
			t.Error(err)
		}
	}
	var got []bool
	closeSub := svc.WatchFeatures(mask, func(on bool) {
		got = append(got, on)
		if on {
			update(false)
		}
	})
	update(true)
	closeSub()
	closeSub()
	update(true)
	if !slices.Equal(got, []bool{false, true, false}) {
		t.Fatalf("重入或取消订阅错误 %v", got)
	}
	var calls atomic.Int32
	var group sync.WaitGroup
	for i := range 12 {
		group.Add(1)
		go func() {
			defer group.Done()
			cancel := svc.WatchFeatures(mask, func(bool) { calls.Add(1) })
			defer cancel()
			for j := range 40 {
				update((i+j)%2 == 0)
				_ = svc.Features("p", "")
				_ = svc.FeatureProjects(mask)
			}
		}()
	}
	group.Wait()
	before := calls.Load()
	update(false)
	update(true)
	if before < 12 || before != calls.Load() {
		t.Fatal("取消后收到事件或首轮状态丢失")
	}
}
