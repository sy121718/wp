package feature

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestMailCanvasSavedDataAndAssetVersion(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	id := createDraftAutomation(t, f, "活动</script>内容", []map[string]any{
		{"key": "n1", "type": "trigger", "out": map[string]string{"next": "n2"}},
		{"key": "n2", "type": "end"},
	})
	r := mailSplitEngine(t)
	view.SetAdminPort(view.AdminPort{AssetVersion: func() string { return "assets-test" }, CanAccess: func(*web.Ctx, string, string) bool { return true }})
	h := mailhttp.NewHandle(f.svc, nil, nil)
	r.GET("/canvas", h.MailAutomationCanvas).Page(mailhttp.AutomationCanvasTemplate)
	if err := r.Group("/canvas").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := mailSplitGET(t, r, "/canvas?id="+strconv.FormatUint(id, 10))
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"out":{"next":"n2"}`) || !strings.Contains(body, "automation/index.js?v=assets-test") || strings.Contains(body, "活动</script>内容") {
		t.Fatalf("画布响应错误 status=%d body=%.230s", rec.Code, body)
	}
	_, raw, found := strings.Cut(body, `id="autoMeta">`)
	raw, _, _ = strings.Cut(raw, "</script>")
	var meta maildto.AutomationCanvasMeta
	if err := jsonx.Unmarshal([]byte(raw), &meta); !found || err != nil || meta.AutomationID != id || meta.Name != "活动</script>内容" || meta.IsNew {
		t.Fatalf("画布元数据不可还原：id=%d name=%q err=%v", meta.AutomationID, meta.Name, err)
	}

}

type campaignDirectory struct{}

func (campaignDirectory) AssignableSubjects(context.Context) ([]assignment.CatalogEntry, error) {
	return []assignment.CatalogEntry{{Type: assignment.SubjectAdmin, Key: "81", Label: "活动管理员"}}, nil
}

func TestMailCampaignAssignmentScope(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	if err := f.seedCampaign(ctx, "仅分配后可见"); err != nil {
		t.Fatal(err)
	}
	store := assignment.NewStore(f.db)
	r := mailSplitEngine(t)
	r.Use(func(c *web.Ctx) { c.Set("user_id", int64(81)); c.Next() })
	h := mailhttp.NewHandle(f.svc, store, campaignDirectory{})
	r.GET("/admin/my/mail-campaigns", h.MyMailCampaignsPage).Page(mailhttp.CampaignsPageTemplate)
	r.GET("/admin/mail/campaigns", h.MailCampaignsPage).Page(mailhttp.CampaignsPageTemplate)
	r.GET("/assign", h.MailCampaignAssignForm).Fragment(mailhttp.MailCampaignAssignFormTemplate)
	for _, prefix := range []string{"/admin/my/mail-campaigns", "/admin/mail/campaigns", "/assign"} {
		if err := r.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	list := func(ids []uint64, want int) *maildto.CampaignListResp {
		t.Helper()
		rows, err := f.svc.ListCampaigns(ctx, &maildto.CampaignListReq{IDs: ids})
		if err != nil || rows.Total != int64(want) || len(rows.Items) != want {
			t.Fatalf("活动可见范围错误 ids=%#v rows=%+v err=%v", ids, rows, err)
		}
		return rows
	}
	all := list(nil, 1)
	list([]uint64{}, 0)
	id := strconv.FormatUint(all.Items[0].ID, 10)
	check := func(path string, visible bool) {
		t.Helper()
		rec := mailSplitGET(t, r, path)
		if rec.Code != 200 || strings.Contains(rec.Body.String(), "仅分配后可见") != visible || !strings.Contains(rec.Body.String(), `action="`+path+`"`) {
			t.Fatalf("列表 %s status=%d 应可见=%v body=%.200s", path, rec.Code, visible, rec.Body.String())
		}
	}
	check("/admin/mail/campaigns", true)
	check("/admin/my/mail-campaigns", false)
	if err := store.Replace(ctx, mailservice.CampaignAssignModule, id, assignment.SubjectsFrom([]uint64{81}, nil), 81); err != nil {
		t.Fatal(err)
	}
	check("/admin/my/mail-campaigns", true)
	rec := mailSplitGET(t, r, "/assign?recordId="+id)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `value="81" checked`) || strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("分配抽屉：%d %.320s", rec.Code, rec.Body.String())
	}
	if err := store.Replace(ctx, mailservice.CampaignAssignModule, id, assignment.SubjectsFrom([]uint64{82}, nil), 81); err != nil {
		t.Fatal(err)
	}
	check("/admin/my/mail-campaigns", false)
}

func TestMailCampaignAndAutomationReadFailures(t *testing.T) {
	f := newMailFeatureFixture(t)
	if f == nil {
		return
	}
	r := mailSplitEngine(t)
	h := mailhttp.NewHandle(f.svc, nil, nil)
	r.GET("/campaign", h.MailCampaignPage).Page(mailhttp.CampaignPageTemplate)
	r.GET("/new", h.MailCampaignNewPage).Page(mailhttp.CampaignFormPageTemplate)
	r.GET("/canvas", h.MailAutomationCanvas).Page(mailhttp.AutomationCanvasTemplate)
	r.GET("/run", h.MailAutomationRunDetail).Page(mailhttp.AutomationRunPageTemplate)
	r.GET("/runs", h.MailAutomationRunsPage).Page(mailhttp.AutomationRunsPageTemplate)
	r.GET("/plan", h.MailCampaignPlanDrawer).Fragment(mailhttp.CampaignPlanDrawerTemplate)
	r.GET("/assign", h.MailCampaignAssignForm).Fragment(mailhttp.MailCampaignAssignFormTemplate)
	for _, prefix := range []string{"/campaign", "/new", "/canvas", "/run", "/runs", "/plan", "/assign"} {
		if err := r.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path string, status int) {
		t.Helper()
		rec := mailSplitGET(t, r, path)
		body := rec.Body.String()
		if rec.Code != status || strings.Contains(body, "unavailable storage") || strings.Contains(body, "SQLSTATE") {
			t.Errorf("%s status=%d 期望 %d %.130s", path, rec.Code, status, body)
		}
	}
	for _, path := range []string{"/campaign", "/campaign?id=x", "/canvas?id=x", "/canvas?id=0", "/run?id=-1", "/run", "/runs?automationId=bad", "/runs?automationId=0", "/runs?automationId=18446744073709551616", "/plan?id=0", "/assign?recordId=0"} {
		check(path, 400)
	}
	for _, path := range []string{"/campaign?id=5239", "/canvas?id=5239", "/run?id=5239", "/assign?recordId=5239", "/plan?id=5239"} {
		check(path, 404)
	}
	check("/runs?automationId=", 200)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.svc.AutomationRunDetail(ctx, 5239); !errors.Is(err, context.Canceled) {
		t.Fatalf("实例查询已取消，不得改为未找到：%v", err)
	}
	cb := f.db.Callback().Query()
	errUnavailable := errors.New("unavailable storage")
	if err := cb.Before("gorm:query").Register("test:mail_reads", func(tx *gorm.DB) { tx.AddError(errUnavailable) }); err != nil {
		t.Fatal(err)
	}
	defer cb.Remove("test:mail_reads")
	for _, path := range []string{"/campaign?id=5239", "/canvas?id=5239", "/new", "/assign?recordId=5239", "/plan?id=5239"} {
		check(path, 500)
	}
}
