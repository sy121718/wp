package pipeline

import (
	"context"
	"errors"
	"go_wp/pkg/publish"
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/layoutslot"
	"go_wp/pkg/builder/core"
)

type stubPort struct {
	docs map[string][]byte
	errs map[string]error
}

func (p stubPort) ResolveStructureDocument(_ context.Context, _, templateID string) ([]byte, error) {
	if err, ok := p.errs[templateID]; ok {
		return nil, err
	}
	if doc, ok := p.docs[templateID]; ok {
		return doc, nil
	}
	return nil, errors.New("模板不存在")
}

type stubBlocks struct {
	roots map[string][]*core.Node
}

func (b stubBlocks) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	if nodes, ok := b.roots[blockID]; ok {
		return nodes, nil
	}
	return nil, errors.New("块不可用")
}

func templateDoc(id, text string) []byte {
	return []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"type":"core.text","id":"` + id + `","props":{"text":"` + text + `"}}]}`)
}

func emptyTemplateDoc() []byte {
	return []byte(`{"settings":{"layout":{"mode":"full"}},"root":[]}`)
}

func TestStructureSlotsPublishFailsOnUnavailableBoundTemplate(t *testing.T) {
	in := StructureSlotInput{
		Port:      stubPort{},
		ProjectID: "p1",
		Structure: builder.StructureBindings{HeaderTemplateID: "tpl-missing"},
		Mode:      builder.CompileModePublish,
	}
	_, err := BuildStructureSlots(context.Background(), in)
	if err == nil {
		t.Fatal("发布模式下绑定的结构模板拿不到时必须失败（旧行为：静默回退 / 不渲染）")
	}
	if !strings.Contains(err.Error(), "header") || !strings.Contains(err.Error(), "tpl-missing") {
		t.Fatalf("失败原因要能定位到槽位与模板，实际: %v", err)
	}
}

func TestStructureSlotsPreviewDegradesUnavailableTemplateWithAttribution(t *testing.T) {
	ctx := context.Background()

	diags := builder.NewDegradeCollector()
	res, err := BuildStructureSlots(ctx, StructureSlotInput{
		Port:        stubPort{},
		ProjectID:   "p1",
		Structure:   builder.StructureBindings{HeaderTemplateID: "tpl-missing"},
		Inner:       stubBlocks{},
		Mode:        builder.CompileModePreview,
		Diagnostics: diags,
	})
	if err != nil {
		t.Fatalf("预览模式不该失败: %v", err)
	}
	if len(res.Slots) != 1 || !layoutslot.IsStructureTemplateRef(res.Slots[0].BlockID) {
		t.Fatalf("应保留模板虚拟引用的槽位占位，实际: %+v", res.Slots)
	}
	items := diags.Items()
	if len(items) != 1 || items[0].Slot != "header" || items[0].Kind != builder.DegradeKindTemplate ||
		items[0].RefID != "tpl-missing" || items[0].Reason != core.RefReasonTemplateUnavailable {
		t.Fatalf("预览降级必须留归因诊断，实际: %+v", items)
	}
	_, rerr := res.Resolver.ResolveBlockRoot(res.Slots[0].BlockID)
	if got := core.RefDegradeReason(rerr, ""); got != core.RefReasonTemplateUnavailable {
		t.Fatalf("虚拟引用失败必须带模板归因码，实际 %q（%v）", got, rerr)
	}
	if len(res.Deps) != 0 {
		t.Fatalf("未展开的模板不该登记依赖，实际: %+v", res.Deps)
	}
}

func TestStructureSlotsPublishUsesAvailableTemplate(t *testing.T) {
	diags := builder.NewDegradeCollector()
	res, err := BuildStructureSlots(context.Background(), StructureSlotInput{
		Port: stubPort{docs: map[string][]byte{
			"tpl-1": templateDoc("tpl-mark", "TPL"),
		}},
		ProjectID:   "p1",
		Structure:   builder.StructureBindings{HeaderTemplateID: "tpl-1"},
		Inner:       stubBlocks{},
		Mode:        builder.CompileModePublish,
		Diagnostics: diags,
	})
	if err != nil {
		t.Fatalf("模板可用时不该失败: %v", err)
	}
	if len(res.Slots) != 1 || res.Slots[0].BlockID != layoutslot.StructureTemplateRef("tpl-1") {
		t.Fatalf("模板可用时应走模板虚拟引用，实际: %+v", res.Slots)
	}
	roots, rerr := res.Resolver.ResolveBlockRoot(res.Slots[0].BlockID)
	if rerr != nil || len(roots) != 1 {
		t.Fatalf("虚拟引用必须解析出模板节点: roots=%d err=%v", len(roots), rerr)
	}
	if len(res.Deps) == 0 || res.Deps[0].Kind != publish.DepKindContentTemplate || !strings.HasSuffix(res.Deps[0].Key, "tpl-1") {
		t.Fatalf("模板被消费时应登记 content_template 依赖，实际: %+v", res.Deps)
	}
	if len(diags.Items()) != 0 {
		t.Fatalf("正常路径不该有降级诊断: %+v", diags.Items())
	}
}

func TestStructureSlotsEmptyTemplateSkippedInPublish(t *testing.T) {
	diags := builder.NewDegradeCollector()
	res, err := BuildStructureSlots(context.Background(), StructureSlotInput{
		Port: stubPort{docs: map[string][]byte{
			"tpl-empty": emptyTemplateDoc(),
		}},
		ProjectID:   "p1",
		Structure:   builder.StructureBindings{HeaderTemplateID: "tpl-empty"},
		Inner:       stubBlocks{},
		Mode:        builder.CompileModePublish,
		Diagnostics: diags,
	})
	if err != nil {
		t.Fatalf("空模板不该让发布失败: %v", err)
	}
	if len(res.Slots) != 0 {
		t.Fatalf("空模板应跳过槽位展开，实际: %+v", res.Slots)
	}
	items := diags.Items()
	if len(items) != 1 || items[0].Reason != core.RefReasonTemplateEmpty {
		t.Fatalf("空模板跳过必须留归因诊断，实际: %+v", items)
	}
}

func TestStructureSlotDependenciesTolerantOnUnavailableTemplate(t *testing.T) {
	deps := StructureSlotDependencies(context.Background(), stubPort{}, "p1",
		builder.StructureBindings{HeaderTemplateID: "tpl-missing"})
	if len(deps) != 0 {
		t.Fatalf("模板不可用时不应登记依赖，实际: %+v", deps)
	}
}

func TestStructureSlotsPopupSlotExpandsAndTracksDependency(t *testing.T) {
	diags := builder.NewDegradeCollector()
	res, err := BuildStructureSlots(context.Background(), StructureSlotInput{
		Port: stubPort{docs: map[string][]byte{
			"tpl-popup": templateDoc("pop1", "首单礼遇"),
		}},
		ProjectID:   "p1",
		Structure:   builder.StructureBindings{SlotTemplates: map[string]string{builder.SlotPopup: "tpl-popup"}},
		Inner:       stubBlocks{},
		Mode:        builder.CompileModePublish,
		Diagnostics: diags,
	})
	if err != nil {
		t.Fatalf("popup 槽位构建失败: %v", err)
	}
	if len(res.Slots) != 1 || res.Slots[0].Slot != builder.SlotPopup || res.Slots[0].BlockID != layoutslot.StructureTemplateRef("tpl-popup") {
		t.Fatalf("popup 槽位展开异常: %+v", res.Slots)
	}
	wantKey := publish.ContentTemplateKey("tpl-popup").Key
	if len(res.Deps) != 1 || res.Deps[0].Kind != publish.DepKindContentTemplate || res.Deps[0].Key != wantKey {
		t.Fatalf("popup 槽位应登记 content_template 依赖: %+v", res.Deps)
	}
}

func TestBuildStructureSlotsMergesHeaderBehaviorAndPageOverride(t *testing.T) {
	headerDoc := []byte(`{"settings":{"layout":{"mode":"full"},"headerBehavior":{"overlap":false,"stickyMode":"smart","stickyBg":"#06050c","stickyTextColor":"#ffffff","stickyBlur":true,"stickyShadow":true,"scrollThresholdPx":100}},"root":[{"type":"core.text","id":"hd1","props":{"text":"页眉"}}]}`)
	res, err := BuildStructureSlots(context.Background(), StructureSlotInput{
		Port:           stubPort{docs: map[string][]byte{"tpl-hdr": headerDoc}},
		ProjectID:      "p1",
		Structure:      builder.StructureBindings{HeaderTemplateID: "tpl-hdr"},
		HeaderOverride: &builder.StructureOverride{HeaderOverlap: "on"},
		Inner:          stubBlocks{},
		Mode:           builder.CompileModePublish,
		Diagnostics:    builder.NewDegradeCollector(),
	})
	if err != nil {
		t.Fatalf("BuildStructureSlots failed: %v", err)
	}
	if len(res.Slots) != 1 || res.Slots[0].Header == nil {
		t.Fatalf("应导出合并后的 HeaderBehavior: %+v", res.Slots)
	}
	h := res.Slots[0].Header
	if !h.Overlap || h.StickyMode != core.HeaderStickySmart || h.StickyBg != "#06050c" || !h.StickyBlur || h.ScrollThresholdPx != 100 {
		t.Fatalf("页眉行为合并结果异常: %+v", h)
	}
}
