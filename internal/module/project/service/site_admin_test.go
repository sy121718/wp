package projectservice

import (
	"context"
	projectdto "go_wp/internal/module/project/dto"
	"testing"
)

type siteProjectFixture struct {
	list  []projectdto.ProjectResp
	reads []string
}

func (p *siteProjectFixture) List(context.Context) ([]projectdto.ProjectResp, error) {
	return p.list, nil
}
func (p *siteProjectFixture) ListThemes(_ context.Context, id string) ([]projectdto.ThemeResp, error) {
	p.reads = append(p.reads, id)
	return nil, nil
}

func TestSiteProjectScopeAndThemeReads(t *testing.T) {
	ctx := context.Background()
	f := &siteProjectFixture{list: []projectdto.ProjectResp{{ID: "first"}, {ID: "second"}}}
	if _, err := SiteCreation(ctx, f, "foreign"); err == nil {
		t.Fatal("不能回退或查询未知工程")
	}
	if p, err := siteProject(ctx, f, ""); err != nil || p.SelectedProjectID != "first" || len(f.reads) != 0 {
		t.Fatalf("普通列表多读主题或选择错误 %v %v", p, err)
	}
	if _, err := SiteCreation(ctx, f, " second "); err != nil || len(f.reads) != 1 || f.reads[0] != "second" {
		t.Fatalf("新建只能读取当前工程主题 %v %v", f.reads, err)
	}
	f.list = nil
	if _, err := SiteCreation(ctx, f, ""); err == nil || len(f.reads) != 1 {
		t.Fatal("无工程不能创建站点")
	}
}
