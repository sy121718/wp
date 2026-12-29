package contentservice

import (
	"context"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
)

type urlStubLocator struct{ paths map[string]string }

func (s urlStubLocator) PublishedEntityPaths(context.Context, string, string, string, []string) (map[string]string, error) {
	return s.paths, nil
}

func (s urlStubLocator) PublishedSiteEntityPaths(context.Context, string, string, string, string, []string) (map[string]string, error) {
	return s.paths, nil
}

// 只实现 Detail：URL 模式回退只走这一条，其余方法由嵌入的接口占位。
type urlStubProjects struct {
	projectcontract.ProjectService
	settings string
}

func (s urlStubProjects) Detail(context.Context, *projectdto.DetailReq) (*projectdto.ProjectResp, error) {
	return &projectdto.ProjectResp{ID: "p1", Settings: json.RawMessage(s.settings)}, nil
}

// 集合项链接：已发布的按发布索引取真实路径，未发布或索引缺失的按工程 URL 模式回退，
// 中文 slug 原样进路径（不做写死的 /articles/<slug>）。
func TestEntityDetailURLsPrefersPublishedPathThenProjectPattern(t *testing.T) {
	svc := &Service{}
	svc.Link(ContentLinkDeps{PublishedLocator: urlStubLocator{paths: map[string]string{"a1": "/published/已发布文章"}}})
	svc.Link(ContentLinkDeps{Projects: urlStubProjects{settings: `{"urlPatterns":{"article":"/w/{slug}"}}`}})
	urls, err := svc.entityDetailURLs(context.Background(), "p1", "article",
		[]string{"a1", "a2"}, map[string]string{"a1": "已发布文章", "a2": "中文文章"}, "zh-CN")
	if err != nil {
		t.Fatalf("生成集合项链接失败：%v", err)
	}
	if !strings.HasSuffix(urls["a1"], "/published/已发布文章") {
		t.Fatalf("已发布文章应使用发布索引的真实路径，实际 %q", urls["a1"])
	}
	if !strings.HasSuffix(urls["a2"], "/w/中文文章") {
		t.Fatalf("未发布文章应按工程 URL 模式回退，实际 %q", urls["a2"])
	}
}
