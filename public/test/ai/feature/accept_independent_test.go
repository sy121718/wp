package feature

import (
	"context"
	d "go_wp/internal/module/ai/dto"
	m "go_wp/internal/module/ai/model"
	a "go_wp/internal/module/ai/service"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"testing"
)

func TestAIIndependent(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	tasks := a.NewTaskService(db)
	sessions := a.NewSessionService(db, nil, nil, nil, nil, nil)
	sess, err := sessions.EnsureSession(ctx, "independent", "local", "local", "验收", 10)
	if err != nil {
		t.Fatal(err)
	}
	newTask := func() *d.TaskResp {
		x, e := tasks.Create(ctx, 10, &d.TaskCreateReq{Goal: "制作活动页，只存草稿", ProjectID: "proj-a", SiteID: "site-a", SourceEntry: "home_workbench", SessionID: sess.ID})
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	t.Run("LateCompletion", func(t *testing.T) {
		x := newTask()
		r, e := tasks.Control(ctx, 10, x.ID, &d.TaskControlReq{Action: "cancel"})
		if e != nil {
			t.Fatal(e)
		}
		err := tasks.MarkTurnOutcome(ctx, 10, x.ID, a.TaskStatusCompleted, "迟到的模型回答")
		y, e := tasks.Get(ctx, 10, x.ID)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("before=%s after=%s err=%v", r.Status, y.Status, err)
		if y.Status != a.TaskStatusCancelled {
			t.Error("取消被覆盖")
		}
	})
	t.Run("SideQuestion", func(t *testing.T) {
		x := newTask()
		ask := func(q string) string {
			r, e := tasks.SideQuestion(ctx, 10, x.ID, &d.TaskSideQuestionReq{Question: q})
			if e != nil {
				t.Fatal(e)
			}
			return r.Answer
		}
		v := ask("任务目标是什么？")
		v2 := ask("任务允许上线吗？")
		if v == v2 {
			t.Errorf("两问同答 %s", v)
		}
	})
	pending := a.NewPendingActionService(db, noopActingIssuer{}, nil)
	tools := a.NewOpenAPIToolProvider(noopActingIssuer{}, pending)
	r := web.New(nil)
	g := r.Group("/api/v1").JSON()
	dry, writes := 0, 0
	h := func(c *web.Ctx) {
		if c.QueryValue("dryRun") == "true" {
			dry++
			c.JSON(200, map[string]any{"code": 200, "data": map[string]any{"dryRun": true, "summary": "候选预演"}})
			return
		}
		writes++
		c.JSON(200, map[string]any{"code": 200, "data": map[string]any{"id": "demo"}})
	}
	g.POST("/pages", h).OpenAPI(web.APIMeta{Domain: "pages", SupportsDryRun: true})
	g.POST("/products/variants/bulk-price", h).OpenAPI(web.APIMeta{Domain: "products", SupportsDryRun: true, RequiresIdem: true})
	tools.SetRouter(r)
	tools.SetRoutes(r.APIEntries())
	for _, mode := range []string{"readonly", "draft_only", "confirm", "full"} {
		t.Run("Mode_"+mode, func(t *testing.T) {
			writes, dry = 0, 0
			res, e := tools.Run(a.WithToolExecutionMode(ctx, mode), 10, "call_api", `{"method":"POST","path":"/api/v1/products/variants/bulk-price","body":{"example":1}}`)
			if e != nil {
				t.Fatal(e)
			}
			card := res.ActionConfirm != nil
			if card && mode == "draft_only" {
				_, e = pending.Confirm(ctx, 10, res.ActionConfirm.ActionID)
				if e != nil {
					t.Fatal(e)
				}
			}
			t.Logf("mode=%s dry=%d writes=%d confirm=%t status=%v", mode, dry, writes, card, res.Status)
			switch mode {
			case "readonly", "draft_only":
				if card || writes != 0 {
					t.Error("非草稿业务写操作进入确认或执行")
				}
			case "confirm":
				if dry != 1 || writes != 0 || !card {
					t.Error("预演确认不符合预期")
				}
			case "full":
				if writes != 1 || card {
					t.Error("自动执行不符合预期")
				}
			}
		})
	}
	t.Run("OldCandidate", func(t *testing.T) {
		writes = 0
		dry = 0
		x := newTask()
		cand := func(doc string) {
			_, e := tasks.CreateCandidate(ctx, 10, x.ID, &d.TaskCandidateCreateReq{TargetType: "page", DocumentJSON: []byte(doc)})
			if e != nil {
				t.Fatal(e)
			}
		}
		cand(`{"v":1}`)
		res, e := tools.Run(a.WithToolSessionID(ctx, sess.ID), 10, "call_api", `{"method":"POST","path":"/api/v1/pages","projectId":"proj-a","body":{"v":1}}`)
		if e != nil || res.ActionConfirm == nil {
			t.Fatalf("无确认卡 %v %+v", e, res)
		}
		cand(`{"v":2}`)
		var row m.AIPendingActionEntity
		if err := db.Where("action_uid = ?", res.ActionConfirm.ActionID).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		_, err := pending.Confirm(ctx, 10, row.ActionUID)
		t.Logf("task=%v candidate=%d state=%s dry=%d writes=%d err=%v", row.TaskID, row.CandidateVersion, row.Status, dry, writes, err)
		if writes != 0 || row.Status != "expired" {
			t.Error("旧候选确认未失效")
		}
	})
}
