package feature

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/public/test/support"
)

type receiptSource struct{ pub *pubservice.Service }

func (r receiptSource) PageCommits(ctx context.Context, project, site string, at time.Time, id int64) ([]aicontract.PageCommit, error) {
	rows, err := r.pub.PageCommits(ctx, project, site, at, id)
	var out []aicontract.PageCommit
	for _, row := range rows {
		out = append(out, aicontract.PageCommit{ID: row.ID, Path: row.Path, CompletedAt: row.CompletedAt})
	}
	return out, err
}

type triggerChat struct {
	aiservice.ChatPort
	attempts int
	messages string
}

func (c *triggerChat) Chat(ctx context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error) {
	c.attempts++
	if len(req.Tools) != 0 {
		return nil, errors.New("巡检不应开放工具")
	}
	c.messages = ""
	for _, m := range req.Messages {
		c.messages += m.Content
	}
	if c.attempts == 1 {
		return nil, errors.New("上游中断")
	}
	return &aidto.ChatResult{Output: "已完成发布后检查"}, nil
}

func TestWorkbenchPageCommitTrigger(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	pub := pubservice.NewService(db)
	svc := aiservice.NewService(db, testCipherSecret, nil)
	access := aiservice.WorkbenchAccess{Chat: true, ListProjects: true, ListSites: true, ReadPages: true}
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{PageEvents: receiptSource{pub}, Context: managerScope{}, Access: func(int64) (aiservice.WorkbenchAccess, error) { return access, nil }}})
	prepareManagerModel(t, ctx, svc)
	chat := &triggerChat{}
	states := &handoffAdminState{active: map[uint64]bool{1: true}}
	runner := aiservice.DailyRunner{Tasks: aiservice.NewTaskService(db, svc), Sessions: aiservice.NewSessionService(db, chat, nil, nil, nil, nil), States: states}
	publish := func(project, site, path string) string {
		id, err := pub.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{ProjectID: project, SiteID: site, PageID: uuid.NewString(), ToArtifactID: uuid.NewString(), Action: pubcontract.ReceiptActionSwitchActive, Path: path, Lang: "zh-CN"})
		if err != nil {
			t.Fatal(err)
		}
		if err = pub.CompletePublishReceipt(ctx, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	publish("p", "a", "/before-subscription")
	sub := aidto.ScheduleWriteReq{Frequency: "page_live", Clock: "09:00", Goal: "检查页面发布后的搜索优化", ProviderKey: "native-gateway", Model: "native-model"}
	sub.ProjectID, sub.SiteID = "p", "a"
	if err := svc.WriteSchedule(ctx, 1, &sub); err != nil {
		t.Fatal(err)
	}
	load := func() aimodel.Schedule {
		var row aimodel.Schedule
		if err := db.First(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	poll := func() error {
		if err := db.Model(&aimodel.Schedule{}).Where("owner_id=?", 1).Update("next_run", time.Now().Add(-time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		return runner.Run(ctx)
	}
	publish("p", "b", "/other-site")
	publish("other", "a", "/other-project")
	if err := poll(); err != nil || chat.attempts != 0 {
		t.Fatal("未知范围被调度", err, chat.attempts)
	}
	receipt := publish("p", "a", "/new-page")
	if err := poll(); err == nil || chat.attempts != 1 || load().LastState != "failed" {
		t.Fatal("执行失败未留痕", err, chat.attempts, load())
	}
	if err := poll(); err != nil || chat.attempts != 1 {
		t.Fatal("未经授权重试收费请求", err, chat.attempts)
	}
	retry := func() error {
		row := load()
		return runner.Control(ctx, 1, &aidto.ScheduleActionReq{ManagerRecord: aidto.ManagerRecord{ManagerScope: sub.ManagerScope, ID: row.ID, Version: row.Version}, Action: "run"})
	}
	if err := retry(); err != nil || chat.attempts != 2 || load().LastState != "completed" {
		t.Fatal("重放失败", err, chat.attempts, load())
	}
	if !strings.Contains(chat.messages, "/new-page") || strings.Contains(chat.messages, "/other-") || strings.Contains(chat.messages, "/before-subscription") {
		t.Fatal("发布证据越界")
	}
	task := load().LastTask
	if task == nil {
		t.Fatal("未关联任务")
	}
	if err := pub.CompletePublishReceipt(ctx, receipt); err != nil {
		t.Fatal(err)
	}
	if err := poll(); err != nil || chat.attempts != 2 || load().LastTask == nil || *load().LastTask != *task {
		t.Fatal("重复计费或丢失任务", err, chat.attempts)
	}
	for i := 0; i < 33; i++ {
		publish("p", "a", "/batch-"+strconv.Itoa(i))
	}
	if err := poll(); err != nil || chat.attempts != 3 || !strings.Contains(chat.messages, "/batch-31") || strings.Contains(chat.messages, "/batch-32") {
		t.Fatal("首批事件数量或顺序不符", err, chat.attempts)
	}
	if err := poll(); err != nil || chat.attempts != 4 || !strings.Contains(chat.messages, "/batch-32") || strings.Contains(chat.messages, "/batch-31") {
		t.Fatal("续取时丢失或重复事件", err, chat.attempts)
	}
	publish("p", "a", "/after-revoke")
	access.ReadPages = false
	if err := poll(); err != nil || chat.attempts != 4 || load().LastState != "denied" {
		t.Fatal("撤权后仍被处理", err, load())
	}
}
