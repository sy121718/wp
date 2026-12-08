package feature

import (
	"context"
	"strings"
	"testing"

	presentationdto "go_wp/internal/module/presentation/dto"
	presentationmodel "go_wp/internal/module/presentation/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/publish"
)

func TestPresentationFormFollowsPublishedLanguageAndRollback(t *testing.T) {
	f := newMenuFenceFixture(t)
	ctx := context.Background()
	if err := f.db.Exec("INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) VALUES (?, 'zh-CN', 0, true, true, now(), now()), (?, 'en-US', 1, false, true, now(), now()) ON CONFLICT (project_id,lang) DO NOTHING", f.projectID, f.projectID).Error; err != nil {
		t.Fatal(err)
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"contact","type":"core.form","props":{"fields":[{"type":"text","label":"留言","name":"note","required":true}]}}]}`
	publishDoc := func(d string) *presentationdto.InstanceResp {
		t.Helper()
		res, err := f.pres.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(d), ConfirmDetach: true})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	publication := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	entry := func(inst *presentationdto.InstanceResp, lang string) (string, string, string) {
		t.Helper()
		for _, p := range inst.Publications {
			if p.Lang != lang {
				continue
			}
			a, _, err := publication.ActiveArtifact(store, p.ActivePath)
			if err != nil || a == nil {
				t.Fatalf("读取激活产物 %s: %v", p.ActivePath, err)
			}
			if a.Hash != p.ArtifactHash || a.Manifest.SourceType != publish.SourceTypePresentation || a.Manifest.SourceID != f.instance || a.Manifest.References.ProjectID != f.projectID || a.Manifest.Lang != lang || a.CanonicalPath != p.ActivePath {
				t.Fatalf("产物归属与实际语言入口不一致: %+v", p)
			}
			for k, decl := range a.Manifest.Forms {
				if decl.Instance == "contact" && strings.Contains(string(a.Entries["index.html"]), `name="_form" value="`+k+`"`) {
					return p.ActivePath, k, a.Hash
				}
			}
		}
		t.Fatalf("未找到 %s 的渲染表单", lang)
		return "", "", ""
	}
	submit := func(path, key, field string, stale bool) {
		t.Helper()
		e := f.pres.SubmitSiteForm(ctx, &presentationdto.SiteFormSubmitReq{ProjectID: f.projectID, PagePath: path, Contract: key, Fields: map[string]string{field: "Hello"}, IPHash: "instance-test"}, nil)
		if !stale && e != nil {
			t.Fatal(e)
		}
		if stale {
			if status, _ := facing.StatusOf(e); status != 409 {
				t.Fatalf("期望旧版本冲突: %v", e)
			}
		}
	}
	first := publishDoc(doc)
	en, old, hash := entry(first, "en-US")
	zh, zhOld, _ := entry(first, "zh-CN")
	if en == zh || old == zhOld {
		t.Fatal("两种语言不能共用 URL 或契约")
	}
	submit(en, old, "note", false)
	submit(zh, old, "note", true)
	// 编辑预览可以展示未提交的覆盖内容，但不能得到线上版本或影响当前收件。
	changed := strings.ReplaceAll(doc, `"name":"note"`, `"name":"email"`)
	preview, err := f.pres.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{ProjectID: f.projectID, InstanceID: f.instance, DraftDocument: []byte(changed)})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(preview.HTML, old) || !strings.Contains(preview.HTML, `name="email"`) {
		t.Fatal("预览没有显示草稿，或签发了线上契约")
	}
	submit(en, old, "note", false)
	next := publishDoc(changed)
	_, newer, _ := entry(next, "en-US")
	_, zhNewer, _ := entry(next, "zh-CN")
	submit(en, old, "note", true)
	submit(en, newer, "email", false)
	restored, err := f.pres.RollbackArtifact(ctx, &presentationdto.RollbackArtifactReq{ProjectID: f.projectID, InstanceID: f.instance, TargetHash: hash})
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := entry(restored, "en-US")
	_, other, _ := entry(restored, "zh-CN")
	if after != old || other != zhNewer || restored.ArtifactID != next.ArtifactID {
		t.Fatal("回滚未恢复目标入口或改动了默认语言")
	}
	submit(en, newer, "email", true)
	submit(en, old, "note", false)
	src := presentationmodel.FormSubmissionSource{ProjectID: f.projectID, SourceType: publish.SourceTypePresentation, SourceID: f.instance, Locale: "en-US"}
	rows, pg, err := presentationmodel.NewModel(f.db).ListFormSubmissions(ctx, src, "contact", "", 1, 10)
	if err != nil || pg.Total != 4 {
		t.Fatalf("收件数错误：%d %v", pg.Total, err)
	}
	for _, row := range rows {
		if row.FormNodeID != "contact" || row.Locale != "en-US" || row.ProjectID != f.projectID {
			t.Fatalf("来源记录错误: %+v", row)
		}
	}
}
