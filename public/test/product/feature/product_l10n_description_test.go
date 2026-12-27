package feature

import (
	"context"
	"fmt"
	"strings"
	"testing"

	l10nservice "go_wp/internal/module/l10n/service"
	presentationservice "go_wp/internal/module/presentation/service"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
)

type productDescriptionTranslator struct{}

func (productDescriptionTranslator) TranslateSlot(_ context.Context, in l10n.TranslateInput) (l10n.TranslateOutput, error) {
	if in.FieldKind != l10n.KindHTML || in.SourceText != "<p>轻便透气</p>" || in.SlotPath != "description" {
		return l10n.TranslateOutput{}, fmt.Errorf("模型输入不是商品 HTML 正文")
	}
	return l10n.TranslateOutput{Text: "<p onclick='x()'>Breathable</p><script>unsafe()</script>", ProviderKey: "fixture", Model: "fixture"}, nil
}

func TestProductDescriptionTranslation(t *testing.T) {
	f := newOutboxFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	const lang = "en-US"
	const field = "description"
	const source = "<p>轻便透气</p>"
	svc := l10nservice.New(l10nservice.Deps{
		DB: f.db, Translator: productDescriptionTranslator{},
		Locales: func(context.Context, string) ([]string, string, error) {
			return []string{"zh-CN", lang}, "zh-CN", nil
		},
		ProjectIDs: func(context.Context) ([]string, error) { return []string{f.projectID}, nil },
	})
	if err := svc.Registry().RegisterProvider(f.products.L10nProvider()); err != nil {
		t.Fatal(err)
	}
	f.products.Link(productservice.ProductLinkDeps{Translator: svc})
	f.pres.Link(presentationservice.PresentationLinkDeps{L10n: svc, SourceTranslator: svc})
	id := f.createProduct(t, "衬衫", "shirt-a")
	other := f.createProduct(t, "衬衫", "shirt-b")
	update := func(id, raw string) {
		t.Helper()
		if _, err := f.products.Update(ctx, &productdto.UpdateReq{ProjectID: f.projectID, ID: id, Description: json.RawMessage(raw)}); err != nil {
			t.Fatal(err)
		}
	}
	update(id, `{"html":"<p>轻便透气</p>"}`)
	update(other, `"<p>轻便透气</p>"`)
	seedProductFieldTranslation(t, f.db, f.projectID, id, "name", lang, "衬衫", "Shirt A")
	seedProductFieldTranslation(t, f.db, f.projectID, id, "seo/description", lang, source, "SEO only")
	scope := core.WithBuildLang(core.WithBuildProjectID(ctx, f.projectID), lang)
	check := func(want string) {
		t.Helper()
		resolver, err := f.products.ResolverFor(scope, productcontract.EntityTypeProduct, id)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := resolver.ResolveString("product.description"); err != nil || got != want {
			t.Fatalf("详情描述 %q，期望 %q，错误 %v", got, want, err)
		}
		rows, err := f.products.ResolveCollection(scope, productcontract.CollectionSourceProduct, nil)
		if err != nil || len(rows) != 2 {
			t.Fatalf("读取商品集合失败，数量 %d，错误 %v", len(rows), err)
		}
		byID := make(map[string]map[string]any)
		for _, row := range rows {
			byID[row["id"].(string)] = row
		}
		if byID[id][field] != want || byID[id]["name"] != "Shirt A" || byID[other][field] != source || byID[other]["name"] != "衬衫" {
			t.Fatalf("同名商品译文错位，甲 %v %v，乙 %v %v", byID[id]["name"], byID[id][field], byID[other]["name"], byID[other][field])
		}
	}
	slot := func(productID string) l10nservice.SlotView {
		t.Helper()
		detail, err := svc.EntityDetailOf(ctx, f.projectID, l10n.EntityProduct, productID, lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range detail.Slots {
			if s.Path == field {
				return s
			}
		}
		t.Fatal("缺少长描述槽位")
		return l10nservice.SlotView{}
	}
	if got := slot(other); got.Kind != l10n.KindHTML || got.Source != source {
		t.Fatalf("字符串描述识别错误 %+v", got)
	}
	opts := l10nservice.EnqueueOptions{SlotPath: field, Langs: []string{lang}}
	if n, err := svc.EnqueueEntity(ctx, f.projectID, l10n.EntityProduct, id, opts); err != nil || n != 1 {
		t.Fatalf("描述入队 %d，错误 %v", n, err)
	}
	if stats, err := svc.RunOnce(ctx); err != nil || stats.Done != 1 {
		t.Fatalf("预译结果 %+v，错误 %v", stats, err)
	}
	draft := slot(id)
	if draft.DraftEngine != l10n.EngineAI || draft.Draft != "<p>Breathable</p>" {
		t.Fatalf("AI 草稿未净化 %+v", draft)
	}
	check(source)
	approve := func(draft l10nservice.SlotView) {
		t.Helper()
		if _, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
			ProjectID: f.projectID, EntityType: l10n.EntityProduct, EntityID: id, Lang: lang, SlotPath: field,
			ExpectedVersion: draft.Version, ExpectedSourceHash: draft.DraftSourceHash,
		}); err != nil {
			t.Fatal(err)
		}
	}
	approve(draft)
	check("<p>Breathable</p>")
	inst := f.publishCatalogProduct(t, id, "/products/shirt-a")
	if body := instanceActiveHTML(t, f.db, inst.ID, lang); !strings.Contains(body, "<p>Breathable</p>") || strings.Contains(body, "unsafe()") {
		t.Fatal("已发布英文详情未输出净化后的商品长描述")
	}
	if body := instanceActiveHTML(t, f.db, inst.ID, "zh-CN"); !strings.Contains(body, source) || strings.Contains(body, "Breathable") {
		t.Fatal("默认语言详情未保留商品原文")
	}
	otherProject, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	refs := []l10n.EntityRef{{Type: l10n.EntityProduct, ID: id}}
	otherSnapshot, err := svc.SnapshotFor(ctx, otherProject.ID, refs, []string{lang})
	if err != nil || otherSnapshot.Has(l10n.EntityProduct, id, field, lang) {
		t.Fatalf("跨工程读取了商品译文，错误 %v", err)
	}
	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: f.projectID, EntityType: l10n.EntityProduct, EntityID: id, Lang: lang, SlotPath: field,
		ExpectedVersion: slot(id).Version, Text: "<p onclick='x()'>Light and airy</p>",
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.EnqueueEntity(ctx, f.projectID, l10n.EntityProduct, id, opts); err != nil || n != 0 {
		t.Fatalf("人工草稿被重复派发 %d，错误 %v", n, err)
	}
	approve(slot(id))
	check("<p>Light and airy</p>")
	f.dispatch(t)
	update(id, `{"html":"<p>换季加厚</p>"}`)
	check("<p>换季加厚</p>")
	if f.dispatch(t) == 0 {
		t.Fatal("商品长描述更改没有触发重建")
	}
	if body := instanceActiveHTML(t, f.db, inst.ID, lang); !strings.Contains(body, "<p>换季加厚</p>") || strings.Contains(body, "Light and airy") || strings.Contains(body, "Breathable") {
		t.Fatal("重建后的商品详情仍在使用旧译文")
	}
	snap, err := svc.SnapshotFor(ctx, f.projectID, refs, []string{lang})
	if err != nil || snap.Has(l10n.EntityProduct, id, field, lang) {
		t.Fatalf("冻结快照仍使用过期长描述，错误 %v", err)
	}
}
