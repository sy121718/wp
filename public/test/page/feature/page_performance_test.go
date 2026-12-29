package feature

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/lighthouse"
)

func TestMobileAuditBeforeActivation(t *testing.T) {
	ctx := t.Context()
	scores := map[string]int{"performance": 84, "accessibility": 90, "best-practices": 90, "seo": 95}
	calls := 0
	var inspected []byte
	var failure error
	db, svc, pid := newPageWithAudit(t, func(_ context.Context, path string, html []byte) (lighthouse.Report, error) {
		calls++
		if path != "/audit" {
			t.Fatalf("检测路径 %q", path)
		}
		inspected = bytes.Clone(html)
		return lighthouse.Report{Scores: scores}, failure
	})
	site := defaultSiteIDForProject(t, db, pid)
	page, err := svc.Create(ctx, &pagedto.CreateReq{ProjectID: pid, SiteID: site, Kind: "home", ContentTargetType: "none", DraftPath: "/audit", DraftDocument: json.RawMessage(docAlpha)})
	if err != nil {
		t.Fatal(err)
	}
	detail := func() *pagedto.PageResp {
		t.Helper()
		p, e := svc.Detail(ctx, &pagedto.DetailReq{ID: page.ID, ProjectID: pid})
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	manual := &pagedto.BuildReq{ID: page.ID, ExpectedVersion: page.DraftVersion, Performance: true, AuditDocument: json.RawMessage(docBeta)}
	result, err := svc.Build(ctx, manual)
	if err != nil || result.Performance == nil || result.Performance.Passed || result.Performance.Scores["performance"] != 84 || !bytes.Contains(inspected, []byte("Beta页面")) {
		t.Fatalf("手动检测必须使用未保存内容 %v %v", result, err)
	}
	after := detail()
	if !bytes.Contains(after.DraftDocument, []byte("Alpha页面")) || after.DraftVersion != page.DraftVersion || after.StagedArtifactID != nil || after.ActiveArtifactID != nil {
		t.Fatal("手动检查污染草稿或发布指针")
	}
	manual.ExpectedVersion++
	if _, err = svc.Build(ctx, manual); !errors.Is(err, pageservice.ErrDraftVersionConflict) || calls != 1 {
		t.Fatal("旧版本检查未拒绝", err)
	}
	build := &pagedto.BuildReq{ID: page.ID, ExpectedVersion: page.DraftVersion, Performance: true}
	publish := &pagedto.PublishReq{ID: page.ID}
	result, err = svc.Build(ctx, build)
	if err != nil || result.Performance == nil || result.Performance.Passed || !bytes.Contains(inspected, []byte("Alpha页面")) {
		t.Fatal("正式构建取错文档", err)
	}
	if _, err = svc.Publish(ctx, publish); !errors.Is(err, pageservice.ErrMobileScore) || detail().ActiveArtifactID != nil {
		t.Fatal("84 分必须拦截", err)
	}
	scores["performance"] = 85
	built, err := svc.Build(ctx, build)
	if err != nil || built.Performance == nil || !built.Performance.Passed {
		t.Fatal("85 分应能通过", err)
	}
	count := calls
	live, err := svc.Publish(ctx, publish)
	if err != nil || live.ActiveHash != built.StagedHash || calls != count {
		t.Fatalf("正式产物应只测一次，调用 %d → %d，%v", count, calls, err)
	}
	file := filepath.Join(activeSpace(t, site), "audit", "index.html")
	checkLive := func() {
		t.Helper()
		doc, e := os.ReadFile(file)
		if e != nil || !bytes.Equal(doc, inspected) {
			t.Fatalf("访问面与通过体检的产物不符 %v", e)
		}
	}
	checkLive()
	original := inspected
	_, err = svc.SaveDraft(ctx, &pagedto.SaveDraftReq{ID: page.ID, ExpectedVersion: page.DraftVersion, DraftPath: "/audit", DraftDocument: json.RawMessage(docBeta)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Build(ctx, &pagedto.BuildReq{ID: page.ID}); err != nil {
		t.Fatal(err)
	}
	for key, limit := range scores {
		scores[key] = limit - 1
		if _, err = svc.Publish(ctx, publish); !errors.Is(err, pageservice.ErrMobileScore) {
			t.Fatalf("绕开画布直接发布时 %s 不合格被放行 %v", key, err)
		}
		scores[key] = limit
	}
	failure = errors.New("检测进程不可用")
	if _, err = svc.Publish(ctx, publish); !errors.Is(err, pageservice.ErrMobileAudit) {
		t.Fatal("检测失败被放行", err)
	}
	inspected = original
	checkLive()
}

func TestMobileAuditRealLighthouse(t *testing.T) {
	if os.Getenv("GOWP_LIGHTHOUSE") != "1" {
		t.Skip("设置 GOWP_LIGHTHOUSE=1 运行移动端 Lighthouse")
	}
	db, svc, pid := newPageWithAudit(t, nil)
	p, err := svc.Create(t.Context(), &pagedto.CreateReq{ProjectID: pid, SiteID: defaultSiteIDForProject(t, db, pid), Kind: "home", ContentTargetType: "none", DraftPath: "/audit-real", DraftDocument: json.RawMessage(docV2)})
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.Build(t.Context(), &pagedto.BuildReq{ID: p.ID, Performance: true, ExpectedVersion: p.DraftVersion})
	if err != nil || result.Performance == nil {
		t.Fatal("真实检测未返回", err)
	}
	raw, err := json.Marshal(result.Performance)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(string(raw))
	if len(result.Performance.Scores) != 5 || len(result.Performance.Thresholds) != 4 || result.Performance.Incomplete || result.Performance.Metrics.LCP <= 0 || !bytes.Contains(raw, []byte(`"incomplete":false`)) {
		t.Fatal("实测资源或指标缺失")
	}
	pub, err := svc.Publish(t.Context(), &pagedto.PublishReq{ID: p.ID})
	if result.Performance.Passed {
		if err != nil || pub.ActiveHash != result.StagedHash {
			t.Fatal("实际产物未激活", err)
		}
	} else if !errors.Is(err, pageservice.ErrMobileScore) {
		t.Fatal("分数不合格未拦截", err)
	}
}
