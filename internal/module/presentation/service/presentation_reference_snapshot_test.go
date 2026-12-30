package presentationservice

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	pipeline "go_wp/internal/builder/publish"
	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
)

type detailFreezeSites struct {
	projectcontract.SiteReader
	byID map[string]*projectcontract.SiteResp
}

func (s detailFreezeSites) GetSite(_ context.Context, _, id string) (*projectcontract.SiteResp, error) {
	return s.byID[id], nil
}

func TestPresentationFreezeSiteStructure(t *testing.T) {
	ctx := t.Context()
	set, err := pipeline.ComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	const doc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"name","type":"core.text","props":{"mode":"plaintext","text":"商品详情"}}]}`
	tpl := &contenttemplatecontract.ResolvedTemplate{TemplateID: "detail", EntityType: "product", Document: json.RawMessage(doc)}
	sites := detailFreezeSites{byID: map[string]*projectcontract.SiteResp{
		"a": {ID: "a", ProjectID: "project", Appearance: json.RawMessage(`{"headerTemplateId":"head-a","footerTemplateId":"foot-a"}`)},
		"b": {ID: "b", ProjectID: "project", Appearance: json.RawMessage(`{"headerTemplateId":"head-b"}`)},
	}}
	templates := &recordingTemplateService{byID: map[string]*contenttemplatecontract.ResolvedTemplate{
		"head-a": {Document: json.RawMessage(`{"root":[{"id":"nav","type":"core.globalref","props":{"blockId":"inner"}}]}`)},
		"foot-a": {Document: json.RawMessage(`{"root":[{"id":"foot","type":"core.text","props":{"mode":"plaintext","text":"甲站页脚"}}]}`)},
		"head-b": {Document: json.RawMessage(`{"root":[{"id":"head","type":"core.text","props":{"mode":"plaintext","text":"乙站页眉"}}]}`)},
	}}
	blocks := &articleRefBlocks{rows: []blockcontract.BlockResp{
		{ID: "inner", ProjectID: "project", ReuseMode: "global", Version: 2, Document: json.RawMessage(`{"root":[{"id":"copy","type":"core.text","props":{"mode":"plaintext","text":"甲站页眉"}}]}`)},
	}}
	s := &Service{sites: sites, templates: templates, blocks: blocks}
	inst := &presentationmodel.InstanceEntity{ProjectID: "project", SiteID: "a", EntityType: "product", EntityID: "p"}
	a, err := s.freezeDetailRender(ctx, inst, tpl)
	if err != nil {
		t.Fatal(err)
	}
	inst.SiteID = "b"
	b, err := s.freezeDetailRender(ctx, inst, tpl)
	if err != nil {
		t.Fatal(err)
	}
	if string(tpl.Document) != doc || a.site.ID != "a" || b.site.ID != "b" || len(a.references.Templates) != 2 || len(b.references.Templates) != 1 || len(b.references.Blocks) != 0 {
		t.Fatal("同一详情模板应保留原文，两个站点的外观、结构模板和区块应独立冻结")
	}
	templates.byID, blocks.rows = nil, nil
	for _, frozen := range []*frozenDetailRender{a, b} {
		page, err := builder.ParsePage(frozen.tpl.Document)
		if err != nil {
			t.Fatal(err)
		}
		slots, err := pipeline.BuildStructureSlots(ctx, pipeline.StructureSlotInput{
			Port: frozen.references, ProjectID: "project", Structure: page.Settings.Structure,
			Inner: frozen.references, Mode: builder.CompileModePublish,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, lang := range []string{"zh-CN", "en-US"} {
			out, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithStructureSlots(slots.Slots...),
				builder.WithBlockResolver(slots.Resolver), builder.WithLanguage(lang), builder.WithCompileMode(builder.CompileModePublish))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.HTML, "商品详情") || strings.Contains(out.HTML, "甲站页眉") != (frozen == a) ||
				strings.Contains(out.HTML, "甲站页脚") != (frozen == a) || strings.Contains(out.HTML, "乙站页眉") != (frozen == b) {
				t.Fatalf("站点 %s 语言 %s 未按冻结输入输出页眉页脚", frozen.site.ID, lang)
			}
		}
	}
}

func TestPresentationFreezeSiteOverrideAndScope(t *testing.T) {
	site := &projectcontract.SiteResp{ID: "a", ProjectID: "project", Appearance: json.RawMessage(`{"headerTemplateId":"missing","footerTemplateId":"missing"}`)}
	templates := &recordingTemplateService{byID: map[string]*contenttemplatecontract.ResolvedTemplate{
		"custom": {Document: json.RawMessage(`{"root":[{"id":"foot","type":"core.text","props":{"mode":"plaintext","text":"指定页脚"}}]}`)},
	}}
	s := &Service{sites: detailFreezeSites{byID: map[string]*projectcontract.SiteResp{"a": site, "b": site}}, templates: templates}
	inst := &presentationmodel.InstanceEntity{ProjectID: "project", SiteID: "a", EntityType: "product", EntityID: "p"}
	tpl := &contenttemplatecontract.ResolvedTemplate{Document: json.RawMessage(`{"root":[]}`)}
	if _, err := s.freezeDetailRender(t.Context(), inst, tpl); err == nil {
		t.Fatal("站点默认模板缺失须拒绝冻结")
	}
	tpl.Document = json.RawMessage(`{"settings":{"structureOverride":{"headerTemplateId":"none","footerTemplateId":"custom"}},"root":[]}`)
	frozen, err := s.freezeDetailRender(t.Context(), inst, tpl)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := frozen.references.Templates["custom"]; !ok || len(frozen.references.Templates) != 1 {
		t.Fatal("隐藏页眉并指定页脚时只应冻结指定页脚")
	}
	inst.SiteID = "b"
	if _, err := s.freezeDetailRender(t.Context(), inst, tpl); err == nil {
		t.Fatal("同工程不同站点不得复用外观")
	}
	inst.SiteID, inst.ProjectID = "a", "other"
	if _, err := s.freezeDetailRender(t.Context(), inst, tpl); err == nil {
		t.Fatal("不得跨工程加载站点外观")
	}
}

type articleRefRegistry struct {
	core.EntitySourceRegistry
	values map[string]string
	calls  int
}

func (r *articleRefRegistry) ResolverFor(ctx context.Context, typ, id string) (core.ContentResolver, error) {
	r.calls++
	if core.BuildProjectID(ctx) != "project" || typ != "article" || id != "post" {
		return nil, errors.New("文章工程或实体不符")
	}
	return stubEntitySrc{values: r.values}, nil
}

type articleRefBlocks struct {
	blockcontract.BlockService
	rows  []blockcontract.BlockResp
	calls int
}

func (b *articleRefBlocks) List(_ context.Context, req *blockcontract.ListReq) ([]blockcontract.BlockResp, error) {
	b.calls++
	if req.ProjectID != "project" || req.ReuseMode != "global" {
		return nil, errors.New("缺少全局块工程或复用方式限定")
	}
	return b.rows, nil
}

const visualArticleDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ad-body","type":"core.articleContent","props":{"dataMode":"current","showReadingBar":true}}]}`

func TestPresentationVisualArticleSnapshot(t *testing.T) {
	ctx := t.Context()
	set, err := pipeline.ComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	reg := &articleRefRegistry{values: map[string]string{"article.bodyMode": "visual", "article.bodyBlockId": "body", "article.body": "不应回退"}}
	blocks := &articleRefBlocks{rows: []blockcontract.BlockResp{
		{ID: "body", ProjectID: "project", ReuseMode: "global", Version: 4, Document: json.RawMessage(`{"root":[{"id":"copy","type":"core.text","props":{"mode":"richtext","text":"<p>冻结的可视化正文</p>"}},{"id":"nested","type":"core.globalref","props":{"blockId":"inner"}}]}`)},
		{ID: "inner", ProjectID: "project", ReuseMode: "global", Version: 2, Document: json.RawMessage(`{"root":[{"id":"nested-copy","type":"core.text","props":{"mode":"plaintext","text":"嵌套内容"}}]}`)},
	}}
	s := &Service{registry: reg, blocks: blocks}
	frozen, err := s.freezeReferences(ctx, "project", "article", "post", []byte(visualArticleDoc))
	if err != nil {
		t.Fatal(err)
	}
	if len(frozen.Blocks) != 2 || frozen.Blocks["body"].Version != 4 || frozen.Blocks["inner"].Version != 2 {
		t.Fatalf("未冻结完整正文引用: %+v", frozen.Blocks)
	}
	blocks.rows = nil
	ctx = pipeline.WithReferenceSnapshot(ctx, frozen)
	for _, lang := range []string{"zh-CN", "en-US"} {
		snapshot, err := s.freezeReferences(ctx, "project", "article", "post", []byte(visualArticleDoc))
		if err != nil {
			t.Fatal(err)
		}
		page, err := builder.ParsePage([]byte(visualArticleDoc))
		if err != nil {
			t.Fatal(err)
		}
		usage := &publish.CompileUsage{}
		out, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithBlockResolver(snapshot), builder.WithContentResolver(stubEntitySrc{values: reg.values}), builder.WithUsageRecorder(usage), builder.WithLanguage(lang), builder.WithCompileMode(builder.CompileModePublish))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.HTML, "冻结的可视化正文") || !strings.Contains(out.HTML, "嵌套内容") || strings.Contains(out.HTML, "不应回退") || !slices.Contains(usage.BlockList(), "body") {
			t.Fatalf("正文展开或依赖记录失败: %v %s", usage.BlockList(), out.HTML)
		}
	}
	if reg.calls != 1 || blocks.calls != 1 {
		t.Fatalf("文章和块快照应只读一次: %d/%d", reg.calls, blocks.calls)
	}
}

func TestPresentationVisualArticleSnapshotScope(t *testing.T) {
	for _, tc := range []struct {
		name, mode, id, project, reuse string
		reject                         bool
	}{
		{"普通正文保留旧块", "richtext", "body", "project", "global", false},
		{"缺少正文标识", "visual", "", "project", "global", true},
		{"正文块不存在", "visual", "absent", "project", "global", true},
		{"跨工程", "visual", "body", "other", "global", true},
		{"非全局块", "visual", "body", "project", "template", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := &articleRefRegistry{values: map[string]string{"article.bodyMode": tc.mode, "article.bodyBlockId": tc.id}}
			blocks := &articleRefBlocks{rows: []blockcontract.BlockResp{{ID: "body", ProjectID: tc.project, ReuseMode: tc.reuse, Document: json.RawMessage(`{"root":[]}`)}}}
			s := &Service{registry: reg, blocks: blocks}
			_, err := s.freezeReferences(t.Context(), "project", "article", "post", []byte(visualArticleDoc))
			if (err != nil) != tc.reject || err != nil && !strings.Contains(err.Error(), "ad-body") {
				t.Fatalf("正文引用结果不符: %v", err)
			}
			if !tc.reject && blocks.calls != 0 {
				t.Fatal("普通正文不应读取留存的旧块")
			}
		})
	}
	reg := &articleRefRegistry{}
	s := &Service{registry: reg}
	if _, err := s.freezeReferences(t.Context(), "project", "article", "post", []byte(strings.Replace(visualArticleDoc, "current", "static", 1))); err != nil || reg.calls != 0 {
		t.Fatalf("静态示例不应解析当前文章: %v", err)
	}
}
