package feature

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/queue"
)

func raceMailWorkers(t *testing.T, fn func() error) {
	t.Helper()
	const n = 8
	begin := make(chan struct{})
	results := make(chan error, n)
	for range n {
		go func() { <-begin; results <- fn() }()
	}
	close(begin)
	for range n {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
}

func TestConcurrentRunClaimsEachExternalNodeOnce(t *testing.T) {
	t.Setenv("WP_SITE_BASE_URL", "https://example.org")
	f := newAccountFixture(t)
	ctx := t.Context()
	q := queue.UseMemory(t)
	localMailAccount(t, f, mailmodel.AccountPurposeMarketing)
	var hits atomic.Int32
	f.svc.Link(mailservice.MailLinkDeps{WebhookClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: make(http.Header)}, nil
	})}})
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{TemplateKey: "raced", Subject: "节点邮件", BodyText: "hello"}); err != nil {
		t.Fatal(err)
	}
	contact := &mailmodel.MailContactEntity{Email: "race@example.org", Status: mailmodel.ContactStatusSubscribed, Source: mailmodel.ContactSourceImport}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	id := seedAutomation(t, f, "并发", "start", []map[string]any{
		newNode("start", "trigger", nil, "delay"),
		newNode("delay", "delay", map[string]any{"minutes": 1}, "hook"),
		newNode("hook", "webhook", map[string]any{"url": "https://93.184.216.34/hook"}, "message"),
		newNode("message", "email", map[string]any{"template_key": "raced"}, "end"),
		newNode("end", "end", nil, ""),
	}, mailmodel.TriggerManual)
	if _, err := f.svc.StartRun(ctx, id, contact.ID, mailmodel.TriggerManual); err != nil {
		t.Fatal(err)
	}
	run, err := f.m.ActiveRun(ctx, id, contact.ID)
	if err != nil {
		t.Fatal(err)
	}
	q.Reset()
	raceMailWorkers(t, func() error { return f.svc.RunAutomation(ctx, run.ID) })
	if hits.Load() != 0 || q.Count(mailservice.TaskMailAutomationRun) != 1 {
		t.Fatal("提前唤醒或重复延时")
	}
	if err = f.m.UpdateRunFields(ctx, run.ID, map[string]any{"next_run_at": time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	q.Reset()
	raceMailWorkers(t, func() error { _, err := f.svc.EnqueueDueRuns(ctx, 50); return err })
	if q.Count(mailservice.TaskMailAutomationRun) != 1 {
		t.Fatal("并发扫描重复派发")
	}
	q.Reset()
	raceMailWorkers(t, func() error { return f.svc.RunAutomation(ctx, run.ID) })
	row, err := f.m.GetRun(ctx, run.ID)
	if err != nil || row.Status != mailmodel.RunStatusCompleted || hits.Load() != 1 || q.Count(mailservice.TaskMailSend) != 1 {
		t.Fatalf("结果 %v %+v 回调 %d 投递 %d", err, row, hits.Load(), q.Count(mailservice.TaskMailSend))
	}
	logs, err := f.m.ListNodeLogs(ctx, run.ID, 10)
	if err != nil || len(logs) != 5 {
		t.Fatal(logs, err)
	}
}

func TestAutomationUnknownOutcomeNeverReplayed(t *testing.T) {
	f := newAccountFixture(t)
	q := queue.UseMemory(t)
	ctx := t.Context()
	request, cancel := context.WithCancel(ctx)
	defer cancel()
	var hits atomic.Int32
	f.svc.Link(mailservice.MailLinkDeps{WebhookClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		cancel()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: make(http.Header)}, nil
	})}})
	contact := &mailmodel.MailContactEntity{Email: "cancel@example.org", Status: mailmodel.ContactStatusSubscribed, Source: mailmodel.ContactSourceImport}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}
	id := seedAutomation(t, f, "未知", "start", []map[string]any{newNode("start", "trigger", nil, "hook"), newNode("hook", "webhook", map[string]any{"url": "https://93.184.216.34/hook"}, "end"), newNode("end", "end", nil, "")}, mailmodel.TriggerManual)
	if _, err := f.svc.StartRun(ctx, id, contact.ID, mailmodel.TriggerManual); err != nil {
		t.Fatal(err)
	}
	run, err := f.m.ActiveRun(ctx, id, contact.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.svc.RunAutomation(request, run.ID); err == nil {
		t.Fatal("结果未写回却返回成功")
	}
	// 重建服务后只能读取数据库中的认领事实，不能依赖进程内去重。
	f.svc = mailservice.NewService(f.db, testSecret, nil)
	f.svc.Link(mailservice.MailLinkDeps{WebhookClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: make(http.Header)}, nil
	})}})
	q.Reset()
	if _, err = f.svc.EnqueueDueRuns(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if err = f.svc.RunAutomation(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	detail, err := f.svc.AutomationRunDetail(ctx, run.ID)
	if err != nil || hits.Load() != 1 || q.Count("") != 0 || len(detail.Timeline) != 2 || detail.Run.Status != mailmodel.RunStatusRunning {
		t.Fatal(err, hits.Load(), detail)
	}
	r := newAutomationRouter(t, &mailFixture{svc: f.svc, db: f.db})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/mail/automation/run?id="+idStr2(run.ID), nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "外部请求结果待核实") {
		t.Fatalf("排障页未提示，状态 %d", rec.Code)
	}
	for _, row := range detail.Timeline {
		if row.NodeKey == "hook" && row.Status == mailmodel.NodeStatusWaiting {
			return
		}
	}
	t.Fatal("未保留待核实的节点日志")
}

func TestABWinnerClaimOnceAndDispatch(t *testing.T) {
	ctx := t.Context()
	f := newAccountFixture(t)
	acc := localMailAccount(t, f, mailmodel.AccountPurposeMarketing)
	tpl, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{TemplateKey: "ab_winner", Subject: "默认", BodyHTML: "<p>ok</p>"})
	if err != nil {
		t.Fatal(err)
	}
	c := &mailmodel.MailCampaignEntity{Name: "AB", Subject: "活动", AccountID: acc.ID, TemplateID: tpl.ID, ABEnabled: true, ABSamplePct: 50, ABMetric: "open", Status: mailmodel.CampaignStatusSending}
	if err = f.m.CreateCampaign(ctx, c); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"A", "B"} {
		if err = f.m.CreateVariant(ctx, &mailmodel.MailCampaignVariantEntity{CampaignID: c.ID, Label: name, Subject: name, OpenCount: i}); err != nil {
			t.Fatal(err)
		}
	}
	if !queue.IsInited() {
		if _, err = f.svc.SelectABWinner(ctx, c.ID); err == nil {
			t.Fatal("未启用队列却承诺补发")
		}
		variants, err := f.m.ListVariants(ctx, c.ID)
		if err != nil || variants[0].IsWinner || variants[1].IsWinner {
			t.Fatal("入队失败必须回滚", variants, err)
		}
	}
	q := queue.UseMemory(t)
	raceMailWorkers(t, func() error {
		winner, err := f.svc.SelectABWinner(ctx, c.ID)
		if err == nil && (winner == nil || winner.Label != "B") {
			t.Error("未复用同一胜者")
		}
		return err
	})
	if q.Count(mailservice.TaskMailCampaignDispatch) != 1 {
		t.Fatal("胜者重复补发")
	}
}
