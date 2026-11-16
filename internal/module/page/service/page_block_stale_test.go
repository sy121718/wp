package pageservice

import (
	"context"
	"errors"
	"testing"
	"time"

	projectcontract "go_wp/internal/module/project/contract"
	publish "go_wp/pkg/publish"
)

type blockThemeSpy struct{ err error }

func (s blockThemeSpy) ListThemesByBlockID(context.Context, string) ([]projectcontract.ThemeResp, error) {
	return nil, s.err
}

type blockPageStaleSpy struct {
	hit         string
	rebuilt     []string
	rebuildDone chan struct{}
}

func (p *blockPageStaleSpy) MarkStaleForTheme(context.Context, string) ([]string, error) {
	return nil, nil
}

func (p *blockPageStaleSpy) MarkStaleForBlock(_ context.Context, id string) ([]string, error) {
	p.hit = id

	return []string{"page-1", "page-2"}, nil
}

func (p *blockPageStaleSpy) RebuildStale(_ context.Context, ids []string) error {
	p.rebuilt = append(p.rebuilt, ids...)
	p.rebuildDone <- struct{}{}
	return nil
}

type blockInstanceStaleSpy struct {
	kind, key   string
	err         error
	rebuilt     []string
	rebuildDone chan struct{}
}

func (p *blockInstanceStaleSpy) MarkStaleByDependency(_ context.Context, kind, key string) ([]string, error) {
	p.kind, p.key = kind, key
	if p.err != nil {
		return nil, p.err
	}
	return []string{"inst-1"}, nil
}

func (p *blockInstanceStaleSpy) RebuildStale(_ context.Context, ids []string) error {
	p.rebuilt = append(p.rebuilt, ids...)
	p.rebuildDone <- struct{}{}
	return nil
}

func TestBlockChangesReachBothPublishingSources(t *testing.T) {
	pages := &blockPageStaleSpy{rebuildDone: make(chan struct{}, 4)}
	instances := &blockInstanceStaleSpy{rebuildDone: make(chan struct{}, 4)}
	if err := propagateBlockStale(t.Context(), blockThemeSpy{}, pages, instances, "shared-block"); err != nil {
		t.Fatal(err)
	}
	want := publish.BlockKey("shared-block")
	if pages.hit != "shared-block" || instances.kind != want.Kind || instances.key != want.Key {
		t.Fatalf("块变更必须同时标记两种发布来源：%+v %+v", pages, instances)
	}

	waitForRebuild(t, pages.rebuildDone)
	waitForRebuild(t, instances.rebuildDone)
	if len(pages.rebuilt) == 0 {
		t.Error("块变更后未自动重建页面（标记与重建分家了）")
	}
	if len(instances.rebuilt) == 0 {
		t.Error("块变更后未自动重建自动发布实例")
	}

	instances.err = errors.New("依赖写入失败")
	if err := propagateBlockStale(t.Context(), blockThemeSpy{}, pages, instances, "shared-block"); !errors.Is(err, instances.err) {
		t.Fatalf("不得吞掉自动实例标记错误：%v", err)
	}
}

func waitForRebuild(t *testing.T, done chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("等待自动重建超时")
	}
}
