package pageservice

import (
	"errors"
	"fmt"
	"testing"

	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
)

func TestMapPublishErrorPassesThrough(t *testing.T) {
	cases := []struct {
		name string
		in   error
	}{
		{"页面不存在", ErrPageNotFound},
		{"无暂存产物", ErrNoStagedArtifact},
		{"未知错误", errors.New("磁盘写满了")},
	}
	for _, c := range cases {
		if got := mapPublishError(c.in); !errors.Is(got, c.in) {
			t.Errorf("%s: 期望原样透出 %v，实际 %v", c.name, c.in, got)
		}
		wrapped := fmt.Errorf("构建失败: %w", c.in)
		if got := mapPublishError(wrapped); !errors.Is(got, c.in) {
			t.Errorf("%s（包裹）: 期望保留原始错误 %v，实际 %v", c.name, c.in, got)
		}
	}
	if got := mapPublishError(nil); got != nil {
		t.Fatalf("nil 应返回 nil，实际 %v", got)
	}
}

func TestPublicationPlanFromManifest(t *testing.T) {
	if got := publicationPlanFromManifest(nil); got != nil {
		t.Fatalf("空 manifest 应返回 nil，实际 %+v", got)
	}
	raw, err := json.Marshal(publish.Manifest{
		SiteLangs:       []string{"zh-CN", "en-US"},
		SiteDefaultLang: "zh-CN",
		References:      &publish.ReferenceSnapshot{ProjectID: "p1", Blocks: map[string]publish.FrozenBlock{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := publicationPlanFromManifest(raw)
	if plan == nil {
		t.Fatal("有站点语言与引用时应还原发布计划")
	}
	if plan.DefaultLang != "zh-CN" || len(plan.SiteLangs) != 2 || plan.References == nil || plan.References.ProjectID != "p1" {
		t.Fatalf("还原的发布计划不完整: %+v", plan)
	}
}
