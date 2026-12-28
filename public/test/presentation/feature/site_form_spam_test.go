package feature

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	mailcontract "go_wp/internal/module/mail/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/public/test/support"
)

func TestFormInboxSpamRestoreAndReview(t *testing.T) {
	ctx := t.Context()
	f := newNoticeFixture(t)
	f.submit(t)
	n := f.notice(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	status := func(s string) error {
		return f.svc.UpdateFormSubmissionStatus(ctx, &presentationdto.SiteFormInboxStatusFormReq{ProjectID: f.project, ID: n.SubmissionID, Status: s})
	}
	check(status("handled"))
	f.dispatch(t)
	if len(f.q.Records()) != 1 {
		t.Fatal("缺少用于重放的队列记录")
	}
	check(status("spam"))
	if status("read") == nil || status("spam") == nil {
		t.Fatal("旧操作不得越过隔离")
	}
	held := f.notice(t)
	if held.State != "blocked" || held.FailureKind != "spam_review" || held.Round <= n.Round {
		t.Fatalf("待通知未冻结: %+v", held)
	}
	query := &presentationdto.SiteFormInboxQuery{Project: f.project, SiteID: f.site, Keyword: " HEllO "}
	box, err := f.svc.FormInbox(ctx, query)
	check(err)
	data, err := f.svc.FormInboxExport(ctx, query)
	check(err)
	if box.Pagination.Total != 0 || strings.Contains(string(data), "hello") {
		t.Fatal("隔离收件进入正常检索或导出")
	}
	query.Status = "spam"
	box, err = f.svc.FormInbox(ctx, query)
	check(err)
	if len(box.Rows) != 1 || !box.Rows[0].IsSpam || box.Rows[0].Status != "handled" || box.Rows[0].Notification.CanRetry || strings.Join(box.Rows[0].StatusTargets, ",") != "restore" {
		t.Fatalf("垃圾箱状态错误：%+v", box.Rows)
	}
	data, err = f.svc.FormInboxExport(ctx, query)
	check(err)
	if !strings.Contains(string(data), ",spam,hello") {
		t.Fatalf("垃圾箱导出未区分状态：%q", data)
	}
	req := &presentationdto.FormNotificationRetryReq{ProjectID: f.project, SiteID: f.site, ID: held.ID, Round: held.Round, ReviewNote: "已核实误标", OperatorID: "operator", Decision: "retry", Confirmed: true}
	if f.svc.RetryFormNotification(ctx, req) == nil {
		t.Fatal("隔离记录可通过手工重试投递")
	}
	check(status("restore"))
	f.drain(t)
	f.due(t)
	f.dispatch(t)
	f.drain(t)
	if f.sender.calls.Load() != 0 || f.notice(t).State != "blocked" {
		t.Fatal("恢复后旧任务自动补发")
	}
	query.Status = "handled"
	box, err = f.svc.FormInbox(ctx, query)
	check(err)
	if len(box.Rows) != 1 || box.Rows[0].IsSpam || !box.Rows[0].Notification.CanRetry {
		t.Fatal("原状态或人工重试资格未恢复")
	}
	check(f.svc.RetryFormNotification(ctx, req))
	if f.svc.RetryFormNotification(ctx, req) == nil {
		t.Fatal("重试可重放")
	}
	f.dispatch(t)
	f.drain(t)
	check(status("spam"))
	check(status("restore"))
	f.dispatch(t)
	f.drain(t)
	if f.sender.calls.Load() != 1 || f.notice(t).State != "accepted" {
		t.Fatal("已投递通知在隔离后重复发送")
	}
}

func TestFormInboxSpamSendingAndAtomicBatch(t *testing.T) {
	f := newNoticeFixture(t)
	f.submit(t)
	n := f.notice(t)
	ctx := t.Context()
	ids := []string{strconv.FormatInt(n.SubmissionID, 10)}
	bulk := func(status string) error {
		return f.svc.BulkUpdateFormSubmissionStatus(ctx, &presentationdto.SiteFormInboxBulkStatusFormReq{ProjectID: f.project, Status: status, IDs: ids})
	}
	f.sender.send = func(context.Context, *mailcontract.FormNoticeInput) (mailcontract.NoticeOutcome, error) {
		if bulk("spam") == nil {
			t.Fatal("正在发送时不得声称隔离生效")
		}
		return mailcontract.NoticeOutcome{State: "failed", Retryable: true}, nil
	}
	f.dispatch(t)
	f.drain(t)
	if f.sender.calls.Load() != 1 || f.notice(t).State != "queued" {
		t.Fatal("未产生预期自动重试")
	}
	if err := bulk("spam"); err != nil {
		t.Fatal(err)
	}
	f.submit(t)
	n2 := f.notice(t)
	ids = append(ids, strconv.FormatInt(n2.SubmissionID, 10))
	if bulk("restore") == nil || bulk("spam") == nil {
		t.Fatal("跨状态目标未拒绝整批")
	}
	if f.notice(t).State != "queued" {
		t.Fatal("失败的隔离批次影响正常收件")
	}
	ids = ids[:1]
	if err := bulk("restore"); err != nil {
		t.Fatal(err)
	}
	ids = append(ids, strconv.FormatInt(n2.SubmissionID, 10))
	if err := bulk("spam"); err != nil {
		t.Fatal(err)
	}
	if err := bulk("restore"); err != nil {
		t.Fatal(err)
	}
	f.due(t)
	f.dispatch(t)
	f.drain(t)
	if f.sender.calls.Load() != 1 {
		t.Fatal("隔离恢复绕过了人工复核")
	}
}

func TestFormInboxLiteralSearchAndExportBounds(t *testing.T) {
	f := newNoticeFixture(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	f.submit(t)
	second := uuid.NewString()
	check(f.db.Exec("INSERT INTO sites(id,project_id,code,name)VALUES(?, ?, 'second','同工程第二站点')", second, f.project).Error)
	other := uuid.NewString()
	support.SeedProjectRow(t, f.db, other, "其他工程")
	for _, scope := range [][2]string{{f.project, f.site}, {f.project, second}, {other, support.SeedDefaultSiteRow(t, f.db, other)}} {
		check(f.db.Exec(`INSERT INTO site_form_submissions(project_id,source_site_id,source_type,source_id,page_path,form_node_id,payload,locale)
         VALUES(?,?,'page',?,'/offers','quote_a',jsonb_build_object('note',?::text),'en-US')`, scope[0], scope[1], uuid.NewString(), "  ＠offer 50%_ "+scope[1]).Error)
	}
	query := &presentationdto.SiteFormInboxQuery{Project: f.project, SiteID: f.site, Limit: 1, Page: 3}
	for kw, want := range map[string]int64{"50%_": 1, "_": 1, "%": 1, "/OFFERS": 1, "QUote_a": 1, "note": 0, "' OR 1=1": 0, " ": 2} {
		query.Keyword = kw
		box, err := f.svc.FormInbox(ctx, query)
		check(err)
		if box.Pagination.Total != want {
			t.Fatalf("搜索 %q 得到 %d，期望 %d", kw, box.Pagination.Total, want)
		}
	}
	query.Keyword = "%_"
	data, err := f.svc.FormInboxExport(ctx, query)
	check(err)
	if !strings.Contains(string(data), "'  ＠offer 50%_ "+f.site) || strings.Contains(string(data), second) || strings.Contains(string(data), "hello") {
		t.Fatalf("导出条件或文本转义错误：%s", data)
	}
	query.Keyword = ""
	check(f.db.Exec(`INSERT INTO site_form_submissions(project_id,source_site_id,source_type,source_id,form_node_id,payload,locale)
        SELECT ?,?,'page',?,'signup','{}','en-US' FROM generate_series(1,4999)`, f.project, f.site, uuid.NewString()).Error)
	if data, err = f.svc.FormInboxExport(ctx, query); err == nil || data != nil {
		t.Fatal("超量导出被静默截断")
	}
	query.Instance = "signup"
	data, err = f.svc.FormInboxExport(ctx, query)
	check(err)
	if strings.Count(string(data), "signup") != 4999 {
		t.Fatal("导出受到当前页限制")
	}
}
