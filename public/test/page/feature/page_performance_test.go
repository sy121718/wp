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
	"go_wp/pkg/pageaudit"
)

func TestArtifactAuditBeforeActivation(t *testing.T) {
	ctx := t.Context()
	blocked := true
	calls := 0
	var inspected []byte
	var failure error
	db, svc, pid := newPageWithAudit(t, func(_ context.Context, path string, html []byte) (pageaudit.Report, error) {
		calls++
		if path != "/audit" {
			t.Fatalf("检测路径 %q", path)
		}
		inspected = bytes.Clone(html)
		r := pageaudit.Report{Passed: !blocked, Checks: 1, HTMLBytes: len(html), Issues: []pageaudit.Issue{}}
		if blocked {
			r.Issues = append(r.Issues, pageaudit.Issue{Category: "best-practices", Kind: "network", Blocking: true})
		}
		return r, failure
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
	if err != nil || result.Performance == nil || result.Performance.Passed || len(result.Performance.Issues) != 1 || !result.Performance.Issues[0].Blocking || !bytes.Contains(inspected, []byte("Beta页面")) {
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
	if _, err = svc.Publish(ctx, publish); !errors.Is(err, pageservice.ErrAuditAssets) || detail().ActiveArtifactID != nil {
		t.Fatal("缺失资源必须拦截", err)
	}
	blocked = false
	built, err := svc.Build(ctx, build)
	if err != nil || built.Performance == nil || !built.Performance.Passed {
		t.Fatal("修复后应能通过", err)
	}
	count := calls
	live, err := svc.Publish(ctx, publish)
	if err != nil || live.ActiveHash != built.StagedHash || calls != count+1 {
		t.Fatalf("激活前应重新检查，调用 %d → %d，%v", count, calls, err)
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
	blocked = true
	if _, err = svc.Publish(ctx, publish); !errors.Is(err, pageservice.ErrAuditAssets) {
		t.Fatal("绕开画布直接发布时未检查资源", err)
	}
	blocked = false
	failure = errors.New("检查失败")
	if _, err = svc.Publish(ctx, publish); !errors.Is(err, pageservice.ErrPageAudit) {
		t.Fatal("检测失败被放行", err)
	}
	inspected = original
	checkLive()
}

func TestArtifactAuditRealWithoutExecutables(t *testing.T) {
	db, svc, pid := newPageWithAudit(t, nil)
	t.Setenv("PATH", t.TempDir())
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
	if !result.Performance.Passed || result.Performance.Checks < 1 || result.Performance.HTMLBytes < 1 || result.Performance.Issues == nil || bytes.Contains(raw, []byte(`"scores"`)) || bytes.Contains(raw, []byte(`"metrics"`)) {
		t.Fatal("成品检查报告异常", string(raw))
	}
	pub, err := svc.Publish(t.Context(), &pagedto.PublishReq{ID: p.ID})
	if err != nil || pub.ActiveHash != result.StagedHash {
		t.Fatal("实际产物未激活", err)
	}
}
