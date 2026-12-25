package aiservice

import (
	"context"
	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	"slices"
	"strings"
	"testing"
)

type pageTestPort struct {
	aicontract.WorkbenchContextPort
	admincontract.AuthzContextService
	skills []string
	topic  string
	read   bool
}

func (p *pageTestPort) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return []aicontract.WorkbenchProject{{ID: "p"}}, nil
}
func (p *pageTestPort) IsSuperAdmin(context.Context, uint64) (bool, error) { return false, nil }
func (p *pageTestPort) EffectivePermissionCodes(context.Context, uint64) ([]string, error) {
	if p.read {
		return []string{"kb:read"}, nil
	}
	return nil, nil
}
func (p *pageTestPort) RunSkill(_ context.Context, project, name, params string, actor uint64) (string, error) {
	if project != "p" || actor != 1 {
		return "", ErrInvalidParam
	}
	p.skills = append(p.skills, name)
	return `{"status":"completed","hits":[{"snippet":"rule"}]}`, nil
}
func (p *pageTestPort) RecallDesign(_ context.Context, project, topic, query string) (string, error) {
	p.topic = topic
	return "资料仅作参考", nil
}
func TestAutomaticPageSkills(t *testing.T) {
	for _, read := range []bool{false, true} {
		p := &pageTestPort{read: read}
		s := Service{pages: PageSources{Skills: p, Directory: p}}
		ctx := context.Background()
		out, e := s.pageAdvice(ctx, 1, "", "设计一页咖啡菜单")
		if e != nil || !slices.Equal(p.skills, []string{"page_design", "on_page_seo_checker"}) || strings.Contains(out, "资料仅作参考") != read || (p.topic == "dining") != read {
			t.Fatal(e, p.skills, p.topic, out)
		}
		if _, err := s.pageAdvice(ctx, 1, "other", "建站"); err == nil || len(p.skills) != 2 {
			t.Fatal("越工程调用")
		}
	}
}

func TestListProjection(t *testing.T) {
	page, ok := projectList("/api/v1/pages", []byte(`{"data":[{"id":"a","draftDocument":{"settings":{"seo":{"title":"测试标题"}},"root":["不要回传大文档"]}}]}`))
	if !ok || !strings.Contains(page, "测试标题") || strings.Contains(page, "大文档") {
		t.Fatal(page)
	}
	item, ok := projectList("/api/v1/products", []byte(`{"data":[{"id":"b","defaultPrice":11.58,"priceMin":0,"description":"长文"}]}`))
	if !ok || !strings.Contains(item, "11.58,0,null") || strings.Contains(item, "长文") {
		t.Fatal(item)
	}
}
