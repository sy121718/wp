package publish

import (
	"context"
	"errors"
	"testing"
)

func TestUniqueIDsDropsEmptyAndDuplicates(t *testing.T) {
	got := uniqueIDs([]string{"a", "", "b", "a"})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("批内去重应保留首次出现顺序并丢掉空 id，实际 %#v", got)
	}
	if uniqueIDs(nil) != nil {
		t.Fatal("空输入应返回 nil，不启动重建")
	}
}

type rebuildSpy struct {
	got []string
	err error
}

func (s *rebuildSpy) RebuildStale(_ context.Context, ids []string) error {
	s.got = append(s.got, ids...)
	return s.err
}

func TestRebuildBatch(t *testing.T) {
	spy := &rebuildSpy{err: errors.New("入队失败")}
	if err := RebuildBatch(t.Context(), spy, []string{"a", "a", "b"}); !errors.Is(err, spy.err) || len(spy.got) != 2 {
		t.Fatalf("去重或错误传递失败 %v %v", spy.got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := RebuildBatch(ctx, spy, []string{"c"}); !errors.Is(err, context.Canceled) || len(spy.got) != 2 {
		t.Fatalf("取消后仍执行重建 %v %v", spy.got, err)
	}
	if err := RebuildBatch(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := RebuildBatch(t.Context(), nil, []string{"c"}); err == nil {
		t.Fatal("重建服务未装配却报告成功")
	}
}

type failingTarget struct{ rebuildSpy }

func (*failingTarget) MarkStaleByDependency(context.Context, string, string) ([]string, error) {
	return []string{"a"}, nil
}
func (*failingTarget) MarkProjectStaleByDependency(context.Context, string, string, string) ([]string, error) {
	return []string{"a"}, nil
}
func (r *failingTarget) RebuildProjectStale(ctx context.Context, _ string, ids []string) error {
	return r.RebuildStale(ctx, ids)
}

func TestFanoutKeepsIndependentTargetsAndReturnsScopedError(t *testing.T) {
	f := NewFanout()
	f.SetSyncRebuild(true)
	errQueue := errors.New("入队故障")
	a, b := &failingTarget{}, &failingTarget{}
	for name, r := range map[string]*failingTarget{"page": a, "presentation": b} {
		r.err = errQueue
		f.Register(name, r)
		f.SetRebuilder(name, r)
	}
	key := DepKey{Kind: DepKindDirectContent, Key: "article:1"}
	f.InvalidateKeys(t.Context(), key)
	if len(a.got) != 1 || len(b.got) != 1 {
		t.Fatalf("某一来源故障不应阻止其他来源重建 %v %v", a.got, b.got)
	}
	if err := f.InvalidateProjectBatch(t.Context(), "p", []DepKey{key}); !errors.Is(err, errQueue) {
		t.Fatalf("工程重建应返回故障 %v", err)
	}
}
