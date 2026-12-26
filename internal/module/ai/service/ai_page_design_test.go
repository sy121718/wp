package aiservice

import (
	"context"
	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	"slices"
	"strings"
	"testing"
)

type pageTestPort struct {
	aicontract.WorkbenchContextPort
	skills []string
	topic  string
	read   bool
}

func (p *pageTestPort) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return []aicontract.WorkbenchProject{{ID: "p"}}, nil
}
func (p *pageTestPort) access(uid int64) (WorkbenchAccess, error) {
	return WorkbenchAccess{Chat: uid == 1, ListProjects: true, ListSkills: true, RunSkills: true, ReadKnowledge: p.read}, nil
}
func (p *pageTestPort) ListSkills(context.Context, string) ([]aicontract.WorkbenchSkill, error) {
	return []aicontract.WorkbenchSkill{{Key: "page_design"}, {Key: "on_page_seo_checker"}}, nil
}
func (p *pageTestPort) RunSkill(_ context.Context, project, name, params string, actor uint64) (string, error) {
	if project != "p" || actor != 1 || params != `{"query":"设计一页咖啡菜单"}` {
		return "", ErrInvalidParam
	}
	p.skills = append(p.skills, name)
	return `{"runId":"r","skill":"` + name + `","status":"completed","report":{"kind":"` + name + `","summary":"rule"}}`, nil
}
func (p *pageTestPort) RecallDesign(_ context.Context, project, topic, query string) (string, error) {
	p.topic = topic
	return "资料仅作参考", nil
}
func TestAutomaticPageSkills(t *testing.T) {
	for _, read := range []bool{false, true} {
		p := &pageTestPort{read: read}
		s := Service{pages: PageSources{Context: p, Access: p.access}}
		ctx := context.Background()
		out, e := s.pageAdvice(ctx, 1, "", "设计一页咖啡菜单", false)
		if e != nil || strings.Count(out, "rule") != 2 || !slices.Equal(p.skills, []string{"page_design", "on_page_seo_checker"}) || strings.Contains(out, "资料仅作参考") != read || (p.topic == "dining") != read {
			t.Fatal(e, p.skills, p.topic, out)
		}
		if _, err := s.pageAdvice(ctx, 1, "other", "建站", false); err == nil || len(p.skills) != 2 {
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

func TestDesignAdviceWithoutSkillAccess(t *testing.T) {
	p := &pageTestPort{}
	s := Service{pages: PageSources{Context: p, Access: func(int64) (WorkbenchAccess, error) {
		return WorkbenchAccess{Chat: true, ListProjects: true}, nil
	}}}
	ctx := context.Background()
	req := &aidto.WorkbenchStreamReq{Input: "参考网页设计一个页面，给我方案", ProjectID: "p"}
	if v, err := s.WorkbenchAdvice(ctx, 1, req, "", ""); err != nil || v != "" || len(p.skills) != 0 {
		t.Fatalf("仅聊天权限也能请求普通设计建议，且不得运行技能：%q %v %v", v, err, p.skills)
	}
	req.AssistMode = "canvas"
	if _, err := s.WorkbenchAdvice(ctx, 1, req, "", ""); err == nil || len(p.skills) != 0 {
		t.Fatal("画布执行仍需技能权限")
	}
}
