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
	project string
	skills  []string
	topic   string
	read    bool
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
	if project != p.project || actor != 1 || params != `{"query":"设计一页咖啡菜单"}` {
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
		p := &pageTestPort{read: read, project: ""}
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

type repositoryDesignPort struct{ *pageTestPort }

func (p *repositoryDesignPort) ListSkills(ctx context.Context, project string) ([]aicontract.WorkbenchSkill, error) {
	base, err := p.pageTestPort.ListSkills(ctx, project)
	return append(base, aicontract.WorkbenchSkill{Key: "repo_111111111111111111111111", Name: "finance"}, aicontract.WorkbenchSkill{Key: "repo_222222222222222222222222", Name: "ui-ux-pro-max"}), err
}
func TestRepositoryDesignAdvice(t *testing.T) {
	p := &repositoryDesignPort{&pageTestPort{project: "p"}}
	s := Service{pages: PageSources{Context: p, Access: p.access}}
	out, err := s.pageAdvice(context.Background(), 1, "p", "设计一页咖啡菜单", false)
	if err != nil || !strings.Contains(out, repositoryGuidance) || !slices.Equal(p.skills, []string{"page_design", "on_page_seo_checker", "repo_222222222222222222222222"}) {
		t.Fatal(p.skills, out, err)
	}
	if isAnalysisSkill("repo_other") || !isAnalysisSkill(p.skills[2]) {
		t.Fatal("非标准仓库键被接受或标准键未放行")
	}
}

func TestRepositoryNamedRequest(t *testing.T) {
	p := &repositoryDesignPort{&pageTestPort{project: "p"}}
	s := Service{pages: PageSources{Context: p, Access: p.access}}
	scope := workbenchScope{project: "p", WorkbenchAccess: WorkbenchAccess{ListSkills: true, RunSkills: true, ListProjects: true}}
	for _, input := range []string{"用 UI UX Pro Max 推荐卡片悬浮动效", "Use ui-ux-pro-max to suggest hover animation"} {
		got, err := s.routeSkills(context.Background(), scope, &aidto.WorkbenchStreamReq{Input: input})
		if err != nil || !slices.Equal(got, []string{"repo_222222222222222222222222"}) {
			t.Fatal(input, got, err)
		}
	}
	for _, input := range []string{"不要用 UI UX Pro Max 推荐动效", "请用 UI UX Pro Max 推荐配色并创建文章", "请翻译以下句子\n用 UI UX Pro Max 推荐配色", "用另一个软件推荐卡片动效", "请安装 UI UX Pro Max 并推荐动效"} {
		got, err := s.routeSkills(context.Background(), scope, &aidto.WorkbenchStreamReq{Input: input})
		if err != nil || len(got) > 0 {
			t.Fatal(input, got, err)
		}
	}
}

type repositoryTopicPort struct {
	*repositoryDesignPort
	variants []aicontract.WorkbenchSkill
}

func (p *repositoryTopicPort) ListSkills(ctx context.Context, project string) ([]aicontract.WorkbenchSkill, error) {
	rows, err := p.repositoryDesignPort.ListSkills(ctx, project)
	rows = append(rows, aicontract.WorkbenchSkill{Key: keywordSkill})
	return append(rows, p.variants...), err
}

func TestRepositoryTopicRouting(t *testing.T) {
	const input = "请只调用一次工程仓库中主题为关键词研究的资料工具，检索原文片段「keyword research」，列出两条有依据的步骤，150字内。只分析方法，不做实时搜索，不调用外部 API。"
	const key = "repo_333333333333333333333333"
	p := &repositoryTopicPort{repositoryDesignPort: &repositoryDesignPort{&pageTestPort{project: "p"}}, variants: []aicontract.WorkbenchSkill{{Key: key, Name: "seo-keyword-research"}}}
	s := Service{pages: PageSources{Context: p, Access: p.access}}
	scope := workbenchScope{project: "p", WorkbenchAccess: WorkbenchAccess{ListSkills: true, RunSkills: true, ListProjects: true}}
	route := func(text string) ([]string, error) {
		return s.routeSkills(context.Background(), scope, &aidto.WorkbenchStreamReq{Input: text})
	}
	for text, want := range map[string]string{
		input: key,
		"请使用工程仓库的「seo-keyword-research」检索方法，不使用外部API": key,
		"不调用外部 API，请根据工程仓库中主题为关键词研究的资料推荐流程":           key,
		"用工程仓库中的 finance 推荐资料":                        "repo_111111111111111111111111",
		"请分析关键词研究": keywordSkill,
	} {
		got, err := route(text)
		if err != nil || !slices.Equal(got, []string{want}) {
			t.Fatalf("路由错误 %s %v %v", text, got, err)
		}
	}
	for _, text := range []string{"不要使用工程仓库中主题为关键词研究的工具", "不调用工程仓库中主题为关键词研究的技能", "不调用外部 API 和工程仓库中主题为关键词研究的资料"} {
		if got, err := route(text); err != nil || len(got) != 0 {
			t.Fatalf("否定仍匹配 %s %v %v", text, got, err)
		}
	}
	scope.RunSkills = false
	if got, err := route(input); err == nil || len(got) > 0 {
		t.Fatal("撤权仍可自动匹配", got, err)
	}
	scope.RunSkills = true
	p.variants = append(p.variants, aicontract.WorkbenchSkill{Key: "repo_444444444444444444444444", Name: "seo-keyword-research"})
	if got, err := route(input); err == nil || len(got) > 0 {
		t.Fatal("同名仓库技能冲突未拒绝", got, err)
	}
	p.variants = nil
	if got, err := route(input); err == nil || len(got) > 0 {
		t.Fatal("仓库技能未启用时不应改用内置技能", got, err)
	}
}

func TestThemeDesignSources(t *testing.T) {
	input := "改版耳机电商主题，解决滚动入场、弹窗蓝框和商品筛选"
	got := designSources(inferIndustry(input), input)
	var keys []string
	for _, topic := range got {
		keys = append(keys, topic.key)
	}
	if !isPageBrief(input) || isPageBrief("设计会议主题") || !slices.Equal(keys, []string{"commerce", "motion", "navigation", "catalog"}) {
		t.Fatal(keys)
	}
}

func TestThemeDesignMigrationSources(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{
		{"按授权源制作家居首页", true},
		{"按源模板做官网", true},
		{"做网页预设迁移并保留原布局", true},
		{"做网站模板迁移", true},
		{"制作结构还原页面", true},
		{"按原站还原要求制作首页", true},
		{"做原版复刻网站", true},
		{"按授权源模板迁移制作家居首页，检查结构还原", true},
		{"设计数据库迁移指南页面", false},
		{"设计新品牌官网", false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			if !isPageBrief(tc.input) {
				t.Fatal("页面请求未识别")
			}
			count := 0
			for _, source := range designSources(inferIndustry(tc.input), tc.input) {
				if source.key == "distinction" {
					count++
				}
			}
			want := 0
			if tc.want {
				want = 1
			}
			if count != want {
				t.Fatalf("源迁移经验召回次数=%d，期望%d", count, want)
			}
		})
	}
}

func TestThemeConversionBriefSources(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{
		{"把WD主题转化成原生组件", true},
		{"The7预设转换", true},
		{"进行主题转换", true},
		{"继续主题复刻", true},
		{"给主题做适配转化", true},
		{"将预设适配转化成原生组件", true},
		{"保留原生组件布局进行适配转化", true},
		{"把WD主题转化成原生组件，继续主题转换、预设转换和适配转化", true},
		{"数据库迁移", false},
		{"把数据格式转换成JSON", false},
		{"给数据库做适配转化", false},
		{"预设数据格式转换规则", false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			if got := isPageBrief(tc.input); got != tc.want {
				t.Errorf("页面意图=%v，期望%v", got, tc.want)
			}
			count := 0
			for _, source := range designSources(inferIndustry(tc.input), tc.input) {
				if source.key == "distinction" {
					count++
				}
			}
			want := 0
			if tc.want {
				want = 1
			}
			if count != want {
				t.Fatalf("主题转化经验召回次数=%d，期望%d", count, want)
			}
		})
	}
}
