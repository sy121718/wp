package feature

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aiservice "go_wp/internal/module/ai/service"
	l10ndto "go_wp/internal/module/l10n/dto"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

type marketExpertScope struct {
	aicontract.WorkbenchContextPort
	project, site string
}

func (s marketExpertScope) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return []aicontract.WorkbenchProject{{ID: s.project}}, nil
}

func (s marketExpertScope) ListSites(context.Context, string) ([]aicontract.WorkbenchSite, error) {
	return []aicontract.WorkbenchSite{{ID: "a", ProjectID: s.project}, {ID: s.site, ProjectID: s.project}}, nil
}

func (s marketExpertScope) GetSite(_ context.Context, project, id string) (*aicontract.WorkbenchSite, error) {
	if project == s.project && id == s.site {
		return &aicontract.WorkbenchSite{ID: id, ProjectID: project}, nil
	}
	return nil, nil
}

func TestTranslationExpertUsesOnlyCurrentProjectAndActor(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid := seedL10nProject(t, db, "role-prefs")
	page := uuid.NewString()
	sid := uuid.NewString()
	seedSiteRow(t, db, pid, sid)
	seedPageRowWithPath(t, db, pid, sid, page, "/", pageChainDoc)
	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatal(err)
	}
	ctx := actor.WithActor(context.Background(), actor.Actor{ID: 5})
	ai := aiservice.NewService(db, "", nil)
	canChat, canSite := true, true
	ai.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Context: marketExpertScope{project: pid, site: sid}, Access: func(int64) (aiservice.WorkbenchAccess, error) {
		return aiservice.WorkbenchAccess{Chat: canChat, ListProjects: true, ListSites: canSite}, nil
	}}})
	req := l10ndto.RolePreviewReq{ProjectID: pid, EntityType: l10n.EntityPage, EntityID: page, Lang: "en-US", SlotPath: "node/hd1/text"}
	tr := &stubTranslator{text: map[string]string{req.SlotPath: "About our team"}}
	svc := newAISvc(t, db, reg, tr, &spyInvalidator{}, pid)
	svc.SetTranslator(tr, aicontract.MarketRoleKeys, ai)
	save := func(base, site string) aidto.ExpertProfile {
		t.Helper()
		p := aidto.ExpertProfile{Name: base, Instructions: "统一使用产品名称", Background: "品牌名为晴窗", Base: base, Enabled: true}
		m, err := ai.SaveExpert(ctx, 5, aidto.ExpertWriteReq{ManagerScope: aidto.ManagerScope{ProjectID: pid, SiteID: site}, ExpertProfile: p})
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range m.Profiles {
			if row.Base == base {
				return row
			}
		}
		t.Fatal("未保存个人角色")
		return p
	}
	en := save("market_gb", sid)
	jp := save("market_jp", sid)
	project := save("market_gb", "")
	shared, e := ai.TranslationExperts(ctx, pid, "", "en-US")
	if e != nil || len(shared) != 1 || shared[0].Ref != "expert:"+project.ID+":1" {
		t.Fatalf("错误的共享角色列表 %+v %v", shared, e)
	}
	site := save("market_us", "a")
	editor, err := svc.Editor(ctx, l10ndto.ListReq{ProjectID: pid, EntityType: req.EntityType, EntityID: page, Lang: req.Lang}, "zh-CN", []string{"zh-CN", "en-US"}, true)
	if err != nil || len(editor.AIExperts) != 1 || editor.AIExperts[0].Ref != "expert:"+en.ID+":1" {
		t.Fatalf("错误的角色列表 %+v %v", editor.AIExperts, err)
	}
	blocked := func(c context.Context, p aidto.ExpertProfile, status int) {
		t.Helper()
		q := req
		q.Role = "expert:" + p.ID + ":1"
		before := tr.callCount()
		got, e := svc.PreviewRole(c, q)
		if code, ok := facing.StatusOf(e); !ok || code != status || got != nil || before != tr.callCount() {
			t.Fatalf("未拒绝越权或无效试写，状态 %d 预期 %d，错误 %v", code, status, e)
		}
	}
	blocked(ctx, jp, 400)
	blocked(ctx, site, 403)
	blocked(ctx, project, 403)
	canSite = false
	blocked(ctx, en, 403)
	basic, e := svc.Editor(ctx, l10ndto.ListReq{ProjectID: pid, EntityType: req.EntityType, EntityID: page, Lang: req.Lang}, "zh-CN", []string{"zh-CN", "en-US"}, true)
	if e != nil || len(basic.AIExperts) != 0 || len(basic.AIRoles) == 0 {
		t.Fatal("站点失权不应影响普通编辑")
	}
	canSite = true
	blocked(actor.WithActor(ctx, actor.Actor{ID: 6}), en, 403)
	canChat = false
	blocked(ctx, en, 403)
	canChat = true
	req.Role = editor.AIExperts[0].Ref
	out, err := svc.PreviewRole(ctx, req)
	if err != nil || tr.callCount() != 1 || out.ExpertName != en.Name || out.Role != en.Base || out.Text != "About our team" || !strings.Contains(tr.inputs[0].RolePreferences, en.Background) || !strings.Contains(tr.inputs[0].RolePreferences, "expert_preferences") || len(l10nRows(t, db, pid, page)) != 0 {
		t.Fatalf("个人角色单次试写错误 %+v %v", out, err)
	}
	en.Instructions = "改为短句"
	if _, err = ai.SaveExpert(ctx, 5, aidto.ExpertWriteReq{ManagerScope: aidto.ManagerScope{ProjectID: pid, SiteID: sid}, ExpertProfile: en}); err != nil {
		t.Fatal(err)
	}
	blocked(ctx, en, 409)
}
