package feature

import (
	"context"
	"strings"
	"testing"
	"time"

	securitydto "go_wp/internal/module/security/dto"
	securitymodel "go_wp/internal/module/security/model"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestReviewRetentionAcrossInstances(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	instance := func(super bool) *securityservice.Service {
		s := securityservice.NewService(db, engine, securityAdmin(super), nil, risk.Observe, nil)
		s.ConfigureRisk(true, false, true)
		s.ConfigureReviewRetention(7)
		return s
	}
	writer := instance(true)
	for range 71 {
		guard, finish := writer.Guard(ctx, waf.Result{Metadata: waf.Metadata{ClientIP: "192.0.2.1", RequestID: "secret-request"}}, risk.Signals{UserAgent: "secret-agent", Provider: "cloudflare", BotScore: 1}, "secret-trace")
		if err := risk.Check(guard, risk.AdminLogin, risk.Subject{Account: "secret-name"}); err != nil {
			t.Fatal(err)
		}
		finish(401)
	}
	if err := writer.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	reader := instance(true)
	page := func(s *securityservice.Service, n string) securityservice.RiskState {
		state, err := s.Traffic(ctx, 1, &securitydto.ReviewQuery{Page: n})
		if err != nil {
			t.Fatal(err)
		}
		return state.Risk
	}
	rows := page(reader, "4")
	if rows.ReviewPaging.Total != 71 || len(rows.Recent) != 11 || rows.ReviewDays != 7 {
		t.Fatal(rows.ReviewPaging, len(rows.Recent))
	}
	row := rows.Recent[0]
	if len(row.ID) != 32 || row.Fingerprint == "" || row.RequestID != "" || row.TraceID != "" || !strings.Contains(row.Reasons, "edge_bot") || row.Status != 401 || row.ExpiresAt.Sub(row.At) != 7*24*time.Hour {
		t.Fatal(row)
	}
	req := securitydto.FeedbackReq{EventID: row.ID, Version: row.Version, Verdict: "false_positive"}
	denied := instance(false)
	if _, err := denied.Traffic(ctx, 3, nil); web.ErrorStatus(err) != 403 {
		t.Fatal(err)
	}
	if err := denied.Feedback(ctx, 3, &req); web.ErrorStatus(err) != 403 {
		t.Fatal(err)
	}
	outcomes := make(chan error, 2)
	for _, s := range []*securityservice.Service{writer, reader} {
		go func() { outcomes <- s.Feedback(ctx, 1, &req) }()
	}
	accepted := 0
	for range 2 {
		err := <-outcomes
		if err == nil {
			accepted++
		} else if web.ErrorStatus(err) != 409 {
			t.Fatal(err)
		}
	}
	if accepted != 1 {
		t.Fatal(accepted)
	}
	restarted := instance(true)
	if p := page(restarted, "1"); p.FalsePositives != 1 || p.Malicious != 0 {
		t.Fatal(p.FalsePositives, p.Malicious)
	}
	if r := page(restarted, "4").Recent[0]; r.Version != 2 || r.ReviewedBy != 1 || r.ReviewedAt.IsZero() || r.Verdict != "false_positive" {
		t.Fatal(r)
	}
	req.Version, req.Verdict = 2, "malicious"
	if err := restarted.Feedback(ctx, 2, &req); err != nil {
		t.Fatal(err)
	}
	if p := page(reader, "4"); p.FalsePositives != 0 || p.Malicious != 1 || p.Recent[0].ReviewedBy != 2 {
		t.Fatal(p.Recent[0])
	}
	req.Version, req.Verdict = 3, "clear"
	if err := reader.Feedback(ctx, 1, &req); err != nil {
		t.Fatal(err)
	}
	if p := page(restarted, "4"); p.FalsePositives != 0 || p.Malicious != 0 || p.Recent[0].Version != 4 {
		t.Fatal(p.Recent[0])
	}
	// 模拟保留期到达。未调度清理时也不能读取或更新已经失效的记录。
	if err := db.Model(&securitymodel.ReviewEntity{}).Where("id = ?", row.ID).Updates(map[string]any{"create_time": time.Now().Add(-8 * 24 * time.Hour), "expires_at": time.Now().Add(-time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	req.Version, req.Verdict = 4, "malicious"
	if err := reader.Feedback(ctx, 1, &req); web.ErrorStatus(err) != 409 {
		t.Fatal(err)
	}
	if p := page(writer, "4"); p.ReviewPaging.Total != 70 {
		t.Fatal(p.ReviewPaging)
	}
	disabled := securityservice.NewService(db, engine, securityAdmin(true), nil, risk.Observe, nil)
	if err := disabled.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&securitymodel.ReviewEntity{}).Count(&count).Error; err != nil || count != 70 {
		t.Fatal(err, count)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := writer.Traffic(cancelled, 1, nil); err == nil {
		t.Fatal("查询失败不应当作空列表")
	}
}
