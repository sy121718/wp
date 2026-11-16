package blockservice

import (
	"context"
	"errors"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
)

type blockRefProjectTarget struct {
	projectcontract.ProjectService
	themes []projectdto.ThemeResp
	err    error
}

func (p *blockRefProjectTarget) ListThemesByBlockID(context.Context, string) ([]projectdto.ThemeResp, error) {
	return p.themes, p.err
}

type blockRefPageTarget struct {
	pagecontract.PageService
	usages []blockcontract.BlockUsage
	err    error
}

func (p *blockRefPageTarget) ListBlockSourceRefs(context.Context, string) ([]blockcontract.BlockUsage, error) {
	return p.usages, p.err
}

type blockRefTemplateTarget struct {
	contenttemplatecontract.ContentTemplateService
	usages []blockcontract.BlockUsage
	err    error
}

func (p *blockRefTemplateTarget) ListBlockSourceRefs(context.Context, string) ([]blockcontract.BlockUsage, error) {
	return p.usages, p.err
}

type blockRefPresentationTarget struct {
	presentationcontract.PresentationService
	usages []blockcontract.BlockUsage
	err    error
}

func (p *blockRefPresentationTarget) ListBlockSourceRefs(context.Context, string) ([]blockcontract.BlockUsage, error) {
	return p.usages, p.err
}

type blockRefBlockTarget struct {
	blockcontract.BlockService
	usages []blockcontract.BlockUsage
	err    error
}

func (p *blockRefBlockTarget) ListBlockSourceRefs(context.Context, string) ([]blockcontract.BlockUsage, error) {
	return p.usages, p.err
}

func oneRef(kind blockcontract.BlockUsageKind, id, label string) []blockcontract.BlockUsage {
	return []blockcontract.BlockUsage{{Kind: kind, EntityID: id, Label: label}}
}

func TestBlockReferenceUsageMergesAllSourceRefs(t *testing.T) {
	projects := &blockRefProjectTarget{themes: []projectdto.ThemeResp{{ID: "theme-1", Name: "默认主题"}}}
	pages := &blockRefPageTarget{usages: oneRef(blockcontract.UsageKindPageDocument, "page-1", "/index")}
	templates := &blockRefTemplateTarget{usages: oneRef(blockcontract.UsageKindContentTemplate, "tpl-1", "商品详情")}
	presents := &blockRefPresentationTarget{usages: oneRef(blockcontract.UsageKindPresentationInstance, "inst-1", "/product/a")}
	blocks := &blockRefBlockTarget{usages: oneRef(blockcontract.UsageKindBlockDocument, "blk-outer", "外层块")}

	got, err := collectBlockReferenceUsages(t.Context(), "shared-block", blockSourceSet{
		blocks: blocks, pages: pages, templates: templates, presentations: presents, projects: projects,
	})
	if err != nil {
		t.Fatalf("引用合并不应报错：%v", err)
	}
	want := map[blockcontract.BlockUsageKind]string{
		blockcontract.UsageKindThemeSlot:            "theme-1",
		blockcontract.UsageKindPageDocument:         "page-1",
		blockcontract.UsageKindContentTemplate:      "tpl-1",
		blockcontract.UsageKindPresentationInstance: "inst-1",
		blockcontract.UsageKindBlockDocument:        "blk-outer",
	}
	if len(got) != len(want) {
		t.Fatalf("应合并 5 条来源各一条引用，实际 %d 条：%#v", len(got), got)
	}
	for _, u := range got {
		wantID, ok := want[u.Kind]
		if !ok {
			t.Fatalf("出现了未预期的引用类别 %q：%#v", u.Kind, got)
		}
		if u.EntityID != wantID {
			t.Fatalf("类别 %q 的实体应是 %q，实际 %q", u.Kind, wantID, u.EntityID)
		}
	}
}

func TestBlockReferenceUsagePropagatesSourceError(t *testing.T) {
	srcErr := errors.New("页面引用反查失败")
	_, err := collectBlockReferenceUsages(t.Context(), "shared-block", blockSourceSet{
		blocks: &blockRefBlockTarget{}, pages: &blockRefPageTarget{err: srcErr},
		templates: &blockRefTemplateTarget{}, presentations: &blockRefPresentationTarget{},
		projects: &blockRefProjectTarget{},
	})
	if !errors.Is(err, srcErr) {
		t.Fatalf("来源查询失败必须向上传播，实际 %v", err)
	}

	themeErr := errors.New("主题反查失败")
	_, err = collectBlockReferenceUsages(t.Context(), "shared-block", blockSourceSet{
		blocks: &blockRefBlockTarget{}, pages: &blockRefPageTarget{},
		templates: &blockRefTemplateTarget{}, presentations: &blockRefPresentationTarget{},
		projects: &blockRefProjectTarget{err: themeErr},
	})
	if !errors.Is(err, themeErr) {
		t.Fatalf("主题来源失败必须向上传播，实际 %v", err)
	}
}

func TestBlockReferenceUsageKeepsOtherSourcesWhenOneMissing(t *testing.T) {
	got, err := collectBlockReferenceUsages(t.Context(), "shared-block", blockSourceSet{
		projects: &blockRefProjectTarget{themes: []projectdto.ThemeResp{{ID: "theme-1", Name: "默认主题"}}},
		pages:    &blockRefPageTarget{usages: oneRef(blockcontract.UsageKindPageDocument, "page-1", "/index")},
		blocks:   &blockRefBlockTarget{usages: oneRef(blockcontract.UsageKindBlockDocument, "blk-outer", "外层块")},
	})
	if err != nil {
		t.Fatalf("契约缺失不应让整条判据失败：%v", err)
	}
	if len(got) != 3 {
		t.Fatalf("缺席的契约只应影响它那一类，期望 3 条（主题 + 页面 + 块），实际 %d：%#v", len(got), got)
	}
}
