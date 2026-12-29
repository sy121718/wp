package feature

import (
	"context"
	"net/http"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	_ "go_wp/pkg/builder/components/button"
	_ "go_wp/pkg/builder/components/heading"
	_ "go_wp/pkg/builder/components/text"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

// TestM2_PageCandidateAndSelectionFlow 验证 M2（P01–P06）与 M3-C01/C02/C03 选区冲突核心契约。
func TestM2_PageCandidateAndSelectionFlow(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projSvc := projectservice.NewService(db)
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{Name: "M2 Spring Project"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	sites := projectservice.NewSiteService(db, nil)
	site, err := sites.GetDefaultSite(ctx, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	siteID := site.ID
	pageSvc := pageservice.NewService(db, nil, nil, projSvc, nil, nil, nil, nil)
	pageSvc.Link(pageservice.PageLinkDeps{Sites: sites})

	validDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hero1","type":"core.heading","props":{"text":"春日慢生活"}},{"id":"prod1","type":"core.text","props":{"text":"商品1-4: A,B,C,D; 商品5-6: E,F"}}]}`)

	// P06: 未知组件与非法脚本属性必须被精确拒绝并定位到 NodeID/Field，零写库。
	t.Run("P06_validate_candidate_rejects_unknown_component_and_script", func(t *testing.T) {
		badDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"bad1","type":"fake_widget","props":{}},{"id":"xss1","type":"core.heading","props":{"text":"<script>alert(1)</script>"}}]}`)
		resp, err := pageSvc.ValidateCandidate(ctx, &pagedto.ValidateCandidateReq{
			ProjectID: proj.ID, DraftPath: "/spring-bad", Document: badDoc,
		})
		if err != nil {
			t.Fatal(err)
		}
		if resp.Valid || len(resp.Issues) < 2 {
			t.Fatalf("expected invalid candidate with >=2 issues, got %+v", resp)
		}
		var count int64
		db.Table("pages").Where("project_id = ?", proj.ID).Count(&count)
		if count != 0 {
			t.Fatalf("expected 0 pages persisted on validate, got %d", count)
		}
	})

	// P01/P02/P04/P05: 校验通过不落库；确认创建一次并读回准确 ID 与版本；重复路径校验拦阻。
	var createdPage *pagedto.PageResp
	t.Run("P01_P04_P05_validate_create_and_readback", func(t *testing.T) {
		vresp, err := pageSvc.ValidateCandidate(ctx, &pagedto.ValidateCandidateReq{
			ProjectID: proj.ID, DraftPath: "/spring-sale", Document: validDoc,
		})
		if err != nil || !vresp.Valid {
			t.Fatalf("expected valid candidate, err=%v resp=%+v", err, vresp)
		}
		var before int64
		db.Table("pages").Where("project_id = ?", proj.ID).Count(&before)
		if before != 0 {
			t.Fatalf("validate must not persist page, got %d", before)
		}

		// P04: 确认保存一次创建页面并读回
		createdPage, err = pageSvc.Create(ctx, &pagedto.CreateReq{
			ProjectID: proj.ID, SiteID: siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/spring-sale", DraftDocument: validDoc,
		})
		if err != nil {
			t.Fatalf("create page: %v", err)
		}
		// P06: 重复路径检测
		dup, err := pageSvc.ValidateCandidate(ctx, &pagedto.ValidateCandidateReq{
			ProjectID: proj.ID, DraftPath: "/spring-sale", Document: validDoc,
		})
		if err != nil || dup.Valid {
			t.Fatalf("expected duplicate path rejected, err=%v resp=%+v", err, dup)
		}
		second, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: proj.ID, Code: "second", Name: "站乙", PrimaryDomain: "shop-b.example.com"})
		if err != nil {
			t.Fatal(err)
		}
		req := &pagedto.ValidateCandidateReq{ProjectID: proj.ID, SiteID: second.ID, DraftPath: "/spring-sale", Document: validDoc}
		if got, e := pageSvc.ValidateCandidate(ctx, req); e != nil || !got.Valid {
			t.Fatalf("同工程其他站点路径不冲突 %+v %v", got, e)
		}
		req.SiteID = siteID
		if got, e := pageSvc.ValidateCandidate(ctx, req); e != nil || got.Valid {
			t.Fatalf("本站重复路径应冲突 %+v %v", got, e)
		}
		other, e := projSvc.Create(ctx, &projectdto.CreateReq{Name: "另一工程"})
		if e != nil {
			t.Fatal(e)
		}
		req.ProjectID = other.ID
		if _, e = pageSvc.ValidateCandidate(ctx, req); e == nil {
			t.Fatal("预演不接受其他工程站点")
		}
		// P05: 访客面未发布，线上记录应为 0
		var pubCount int64
		if err := db.Table("page_publications").Where("slot = 'live' AND page_id = ?", createdPage.ID).Count(&pubCount).Error; err != nil {
			t.Fatal(err)
		}
		if pubCount != 0 {
			t.Fatalf("draft save must not implicitly publish, got %d publications", pubCount)
		}
	})

	// P03: 局部换品升版并自动失效旧确认，任务保存后记录画布续跑链接。
	t.Run("P03_P04_candidate_swap_and_continue_url", func(t *testing.T) {
		taskSvc := aiservice.NewTaskService(db)
		pendingSvc := aiservice.NewPendingActionService(db, noopActingIssuer{}, nil)
		task, err := taskSvc.Create(ctx, 10, &aidto.TaskCreateReq{
			ProjectID: proj.ID, SiteID: "site-a1", Goal: "选 6 件商品做春季活动页", Forbidden: []string{"publish"},
		})
		if err != nil {
			t.Fatal(err)
		}
		c1, err := taskSvc.CreateCandidate(ctx, 10, task.ID, &aidto.TaskCandidateCreateReq{
			TargetType: "page", DocumentJSON: validDoc,
		})
		if err != nil {
			t.Fatal(err)
		}
		pa1, err := pendingSvc.CreatePending(ctx, aiservice.PendingCreateInput{
			TaskID: task.ID, StepUID: "save_page", UserID: 10, ProjectID: proj.ID, SiteID: "site-a1",
			CandidateVersion: c1.CandidateVersion, Method: http.MethodPost, Path: "/api/v1/pages",
		})
		if err != nil {
			t.Fatal(err)
		}
		swappedDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hero1","type":"core.heading","props":{"text":"春日慢生活"}},{"id":"prod1","type":"core.text","props":{"text":"商品1-4: A,B,C,D; 商品5-6: G,H"}}]}`)
		if _, err := taskSvc.CreateCandidate(ctx, 10, task.ID, &aidto.TaskCandidateCreateReq{
			TargetType: "page", DocumentJSON: swappedDoc,
		}); err != nil {
			t.Fatal(err)
		}
		var loaded aimodel.AIPendingActionEntity
		if err := db.Where("action_uid = ?", pa1.ActionUID).Take(&loaded).Error; err != nil {
			t.Fatal(err)
		}
		if loaded.Status != "expired" {
			t.Fatalf("expected v1 pending action expired after swap, got %s", loaded.Status)
		}
		continueURL := "/workbench?projectId=" + proj.ID + "&pageId=" + createdPage.ID
		done, err := taskSvc.RecordSavedEntity(ctx, 10, task.ID, "page", createdPage.ID, createdPage.DraftVersion, proj.ID, continueURL)
		if err != nil || done.Status != aiservice.TaskStatusCompleted {
			t.Fatalf("RecordSavedEntity failed: %v %+v", err, done)
		}
	})

	// C01/C02/C03: 选区协作编辑保留未保存首屏手改、拒绝 seq/version 冲突、拒绝越选区改动且不写库。
	t.Run("C01_C02_C03_selection_patch_and_conflicts", func(t *testing.T) {
		unsavedDoc := json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hero1","type":"core.heading","props":{"text":"手改首屏未保存"}},{"id":"btn1","type":"core.button","props":{"label":"旧按钮"}}]}`)
		// C01: 仅改选区 btn1，首屏未保存手改保留，Persisted=false。
		patched, err := pageSvc.ApplySelectionCandidate(ctx, &pagedto.SelectionPatchReq{
			ProjectID: proj.ID, PageID: createdPage.ID, BaseDraftVersion: createdPage.DraftVersion,
			LocalEditSeq: 5, CurrentLocalEditSeq: 5, SelectedNodeIDs: []string{"btn1"},
			SnapshotDocument: unsavedDoc,
			PatchNodes:       map[string]map[string]any{"btn1": {"label": "立即选购"}},
		})
		if err != nil {
			t.Fatalf("ApplySelectionCandidate failed: %v", err)
		}
		if patched.Persisted {
			t.Fatalf("selection candidate must not write directly to DB")
		}
		out := string(patched.CandidateDoc)
		if !strings.Contains(out, "手改首屏未保存") || !strings.Contains(out, "立即选购") {
			t.Fatalf("unexpected merged doc: %s", out)
		}
		// C02: localEditSeq 变化必须 409。
		if _, err := pageSvc.ApplySelectionCandidate(ctx, &pagedto.SelectionPatchReq{
			ProjectID: proj.ID, PageID: createdPage.ID, BaseDraftVersion: createdPage.DraftVersion,
			LocalEditSeq: 5, CurrentLocalEditSeq: 6, SelectedNodeIDs: []string{"btn1"},
			SnapshotDocument: unsavedDoc,
			PatchNodes:       map[string]map[string]any{"btn1": {"label": "冲突"}},
		}); err == nil {
			t.Fatalf("expected 409 on localEditSeq change")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusConflict {
			t.Fatalf("expected 409, got %v (status=%d)", err, st)
		}
		// C02: 远端 draftVersion 变化必须 409。
		if _, err := pageSvc.ApplySelectionCandidate(ctx, &pagedto.SelectionPatchReq{
			ProjectID: proj.ID, PageID: createdPage.ID, BaseDraftVersion: createdPage.DraftVersion + 99,
			LocalEditSeq: 5, CurrentLocalEditSeq: 5, SelectedNodeIDs: []string{"btn1"},
			SnapshotDocument: unsavedDoc,
			PatchNodes:       map[string]map[string]any{"btn1": {"label": "冲突"}},
		}); err == nil {
			t.Fatalf("expected 409 on remote draftVersion change")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusConflict {
			t.Fatalf("expected 409, got %v (status=%d)", err, st)
		}
		// C01: 尝试修改选区外节点 hero1 必须 403。
		if _, err := pageSvc.ApplySelectionCandidate(ctx, &pagedto.SelectionPatchReq{
			ProjectID: proj.ID, PageID: createdPage.ID, BaseDraftVersion: createdPage.DraftVersion,
			LocalEditSeq: 5, CurrentLocalEditSeq: 5, SelectedNodeIDs: []string{"btn1"},
			SnapshotDocument: unsavedDoc,
			PatchNodes:       map[string]map[string]any{"hero1": {"text": "越界"}},
		}); err == nil {
			t.Fatalf("expected 403 on out-of-selection patch")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusForbidden {
			t.Fatalf("expected 403, got %v (status=%d)", err, st)
		}
	})
}
