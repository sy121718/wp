package feature

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestWorkbenchResume(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	tasks := aiservice.NewTaskService(db)
	sessions := aiservice.NewSessionService(db, nil, nil, nil, nil, nil)
	allowed := false
	checkScope := func(_ context.Context, uid int64, project, site string) error {
		if !allowed || uid != 10 || project != "p" || site != "s" {
			return facing.WithStatus(facing.New("denied"), http.StatusForbidden)
		}
		return nil
	}
	pending := aiservice.NewPendingActionService(db, noopActingIssuer{}, checkScope)
	tools := aiservice.NewOpenAPIToolProvider(noopActingIssuer{}, pending)
	const owner = 10
	for _, id := range []string{"1", " ", "urn:uuid:00000000-0000-0000-0000-000000000000"} {
		_, getErr := tasks.Get(ctx, owner, id)
		_, turnsErr := tasks.TaskTurns(ctx, owner, id, sessions)
		for op, err := range map[string]error{"任务": getErr, "对话": turnsErr} {
			if code, _ := facing.StatusOf(err); code != http.StatusBadRequest {
				t.Errorf("%s 非法任务 ID %q 应返回 400，实际 %v", op, id, err)
			}
		}
	}
	sess, err := sessions.EnsureSession(ctx, "resume", "my-provider", "my-model", "恢复", owner)
	if err != nil {
		t.Fatal(err)
	}
	create := func(id int64) *aidto.TaskResp {
		t.Helper()
		task, err := tasks.Create(ctx, id, &aidto.TaskCreateReq{SessionID: sess.ID, Goal: "恢复确认卡", ProjectID: "p", SiteID: "s"})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	first, sibling := create(owner), create(owner)
	if _, err = tasks.Create(ctx, 20, &aidto.TaskCreateReq{SessionID: sess.ID, Goal: "跨用户"}); err == nil {
		t.Fatal("允许创建绑定他人会话的任务")
	}
	other, err := tasks.Create(ctx, 20, &aidto.TaskCreateReq{Goal: "旧记录"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&aimodel.AITaskEntity{}).Where("id = ?", other.ID).Update("session_id", sess.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = tasks.SetArchived(ctx, 20, other.ID, true); err == nil {
		t.Fatal("允许归档他人的会话")
	}
	turn, err := tasks.BeginTurn(ctx, owner, first.ID, sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	turn = aiservice.WithToolSessionID(turn, sess.ID)
	if _, err = tasks.TaskTurns(ctx, owner, other.ID, sessions); err == nil {
		t.Fatal("读取了他人的任务")
	}
	if _, err = tasks.TaskTurns(ctx, 20, other.ID, sessions); err == nil {
		t.Fatal("读取了他人的会话")
	}
	list, err := tasks.ListWithCounts(ctx, owner, "", "", "active_run", "", 30)
	if err != nil || list.Running != 2 || len(list.Tasks) != 2 {
		t.Fatalf("运行数量与筛选不一致 %+v %v", list, err)
	}
	list, err = tasks.ListWithCounts(ctx, owner, "", "", "running", "", 30)
	if err != nil || len(list.Tasks) != 1 || list.Tasks[0].ID != first.ID {
		t.Fatalf("执行中精确筛选不正确 %+v %v", list, err)
	}

	var writes atomic.Int32
	r := web.New(nil)
	r.Group("/api/v1").JSON().POST("/pages", func(c *web.Ctx) {
		if c.QueryValue("dryRun") == "true" {
			c.JSON(200, map[string]any{"code": 200, "data": map[string]any{
				"dryRun": true, "summary": "创建草稿", "warnings": []string{"不会发布"}, "previewUrl": "/preview",
				"diffPreview": map[string]any{"rows": []any{map[string]string{"sku": "ABC-1", "price": "13.50"}}},
			}})
			return
		}
		writes.Add(1)
		c.JSON(200, map[string]any{"code": 200})
	}).OpenAPI(web.APIMeta{Domain: "pages", SupportsDryRun: true})
	tools.SetRouter(r)
	tools.SetRoutes(r.APIEntries())
	preview := func() aidto.ActionConfirmCardResp {
		t.Helper()
		res, err := tools.Run(turn, owner, "call_api", `{"method":"POST","path":"/api/v1/pages","body":{"privateField":"do-not-leak"}}`)
		if err != nil || res.ActionConfirm == nil {
			t.Fatalf("预演失败 %+v %v", res, err)
		}
		return *res.ActionConfirm
	}
	a, b, expired := preview(), preview(), preview()
	if err = db.Model(&aimodel.AIPendingActionEntity{}).Where("action_uid = ?", expired.ActionID).Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err = tasks.MarkTurnOutcome(turn, owner, first.ID, aiservice.TaskStatusWaitingConfirm, ""); err != nil {
		t.Fatal(err)
	}
	read := func(id string) *aidto.WorkbenchTurnsResp {
		t.Helper()
		v, err := tasks.TaskTurns(ctx, owner, id, sessions)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	got := read(first.ID)
	if got.CanSend || !reflect.DeepEqual(got.PendingActions, []aidto.ActionConfirmCardResp{a, b}) {
		t.Fatalf("卡片恢复有误 %+v", got)
	}
	if len(read(sibling.ID).PendingActions) != 0 {
		t.Fatal("同会话其他任务串入确认卡")
	}
	data, err := json.Marshal(got)
	if err != nil || strings.Contains(string(data), "do-not-leak") || strings.Contains(string(data), "idempotencyKey") {
		t.Fatal("回放混入执行参数")
	}
	if _, err = tasks.BeginTurn(ctx, owner, first.ID, sess.ID); err == nil {
		t.Fatal("待确认时不应丢弃原卡进入新轮")
	} else if status, _ := facing.StatusOf(err); status != http.StatusConflict {
		t.Fatal(err)
	}
	if _, err = pending.Cancel(ctx, owner, a.ActionID); err != nil {
		t.Fatal(err)
	}
	if got := read(first.ID); !reflect.DeepEqual(got.PendingActions, []aidto.ActionConfirmCardResp{b}) || writes.Load() != 0 {
		t.Fatalf("刷新结果错误 %+v", got)
	}
	if _, err = pending.Confirm(ctx, owner, b.ActionID); err == nil || writes.Load() != 0 {
		t.Fatal("确认前撤销作用域授权，仍发生写入")
	}
	allowed = true
	if _, err = pending.Confirm(ctx, owner, b.ActionID); err != nil {
		t.Fatal(err)
	}
	got = read(first.ID)
	if len(got.PendingActions) != 0 || !got.CanSend || got.Task.Status != aiservice.TaskStatusPartialCompleted || writes.Load() != 1 {
		t.Fatalf("决定后任务或写入次数错误 %+v %d", got, writes.Load())
	}
}
