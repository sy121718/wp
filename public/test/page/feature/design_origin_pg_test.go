package feature

import (
	"bytes"
	"testing"

	ct "go_wp/internal/module/contenttemplate/dto"
	page "go_wp/internal/module/page/dto"
	project "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/designreset"
	json "go_wp/pkg/jsonx"
)

// 覆盖整站导入后两条画布保存链，重复提交来源摘要不可覆盖已保存的手改。
func TestImportedStyleOriginAfterCanvasSave(t *testing.T) {
	db, pages, pid := newPageService(t)
	ctx := t.Context()
	templates := injectStructureTemplatePort(t, db, pages)
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{TemplateExistence: templates, ThemePages: pages, ThemeTemplates: templates})
	sid := defaultSiteIDForProject(t, db, pid)
	const raw = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"a","type":"core.text","props":{"text":"保留文本","advanced":{"color":{"desktop":"#222222"},"backgroundColor":{"desktop":"#eeeeee"}}}}]}`
	res, err := sites.InstallTheme(ctx, &project.SiteThemeInstallReq{
		ProjectID: pid, SiteID: sid, Format: "go-wp-site-theme-v1", Name: "样式来源", Settings: json.RawMessage(`{"headerTemplateId":"nav"}`),
		Templates: []project.ThemeTemplateDraft{{Key: "nav", EntityType: "header", Name: "页眉", TemplateRole: "detail", DraftDocument: json.RawMessage(raw)}},
		Pages:     []project.ThemePageDraft{{Key: "index", Kind: "home", DraftPath: "/theme-origin", DraftDocument: json.RawMessage(raw)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	forged, err := designreset.Mark([]byte(raw), "ai")
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range [][]byte{bytes.Replace(forged, []byte("#222222"), []byte("#333333"), 1), forged} {
		p, err := pages.Detail(ctx, &page.DetailReq{ProjectID: pid, ID: res.Pages["index"]})
		if err != nil {
			t.Fatal(err)
		}
		h, err := templates.GetScoped(ctx, pid, res.Templates["nav"])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pages.SaveDraft(ctx, &page.SaveDraftReq{ID: p.ID, ExpectedVersion: p.DraftVersion, DraftPath: p.DraftPath, DraftDocument: doc}); err != nil {
			t.Fatal(err)
		}
		if _, err = templates.Update(ctx, &ct.UpdateReq{ID: h.ID, ExpectedVersion: h.DraftVersion, DraftDocument: doc}); err != nil {
			t.Fatal(err)
		}
	}
	p, err := pages.Detail(ctx, &page.DetailReq{ProjectID: pid, ID: res.Pages["index"]})
	if err != nil {
		t.Fatal(err)
	}
	h, err := templates.GetScoped(ctx, pid, res.Templates["nav"])
	if err != nil {
		t.Fatal(err)
	}
	for _, saved := range []json.RawMessage{p.DraftDocument, h.DraftDocument} {
		out, r, err := designreset.Apply(saved, designreset.Options{Mode: "smart", Groups: []string{"colors"}})
		if err != nil || r.Changed != 1 || r.Protected != 1 || r.Changes[0].Source != "import" || !bytes.Contains(out, []byte("#222222")) || bytes.Contains(out, []byte("#eeeeee")) || !bytes.Contains(out, []byte("保留文本")) {
			t.Fatalf("手改保护或导入标识错误 %+v %s %v", r, out, err)
		}
	}
}

func TestOrdinaryCreationCannotGrantDesignOrigins(t *testing.T) {
	db, pages, pid := newPageService(t)
	ctx := t.Context()
	templates := injectStructureTemplatePort(t, db, pages)
	supplied, err := designreset.Mark([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sample","type":"core.text","props":{"text":"自定义文案","advanced":{"color":{"desktop":"#123456"}}}}]}`), "import")
	if err != nil {
		t.Fatal(err)
	}
	p, err := pages.Create(ctx, &page.CreateReq{ProjectID: pid, SiteID: defaultSiteIDForProject(t, db, pid), Kind: "home", DraftPath: "/no-trusted-style", DraftDocument: supplied})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"projectId": pid, "name": "测试模板", "entityType": "header", "draftDocument": json.RawMessage(supplied), "structurePreset": true, "StructurePreset": true})
	if err != nil {
		t.Fatal(err)
	}
	var request ct.CreateReq
	if err = json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	if request.StructurePreset {
		t.Fatal("普通创建请求伪造了内置预设身份")
	}
	h, err := templates.Create(ctx, &request)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []json.RawMessage{p.DraftDocument, h.DraftDocument} {
		_, r, err := designreset.Apply(doc, designreset.Options{Mode: "smart"})
		if err != nil || r.Changed != 0 || r.Unknown == 0 {
			t.Fatalf("客户端伪造来源生效 %+v %v", r, err)
		}
	}
}
