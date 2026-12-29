package feature

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	securitydto "go_wp/internal/module/security/dto"
	securitymodel "go_wp/internal/module/security/model"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
	"go_wp/public/test/support"
)

// 恢复数据库提交后、本机确认前的待写快照，重放不得产生重复事件或覆盖人工结论。
func TestSecuritySpoolIdempotentPGReplay(t *testing.T) {
	ctx := t.Context()
	db := support.NewMigratedPGTestDB(t)
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	open := func(dir string) *securityservice.Service {
		t.Helper()
		detector := risk.NewDetector()
		detector.Configure(risk.Features{Scoring: true})
		svc := securityservice.NewService(db, engine, securityAdmin(true), nil, risk.Observe, detector)
		svc.ConfigureRisk(true, false, true)
		svc.ConfigureReviewRetention(7)
		if err := svc.OpenSpool(dir, 8); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := svc.CloseSpool(); err != nil {
				t.Error(err)
			}
		})
		return svc
	}
	dir := filepath.Join(t.TempDir(), "pending")
	svc := open(dir)
	at := time.Now().UTC().Truncate(time.Microsecond)
	result := waf.Result{Metadata: waf.Metadata{RequestID: "request-test", ClientIP: "192.0.2.11", CountryCode: "US", Route: "/account"}, Time: at, Method: "POST", Matches: []waf.Match{{ID: 930001, Severity: 2}}, BodyInspection: waf.BodyInspectionFull}
	svc.Record(result)
	guarded, finish := svc.Guard(ctx, result, risk.Signals{Provider: "cloudflare", BotScore: 1, UserAgent: "browser"}, "trace")
	if err := risk.Check(guarded, risk.AdminLogin, risk.Subject{Account: "masked"}); err != nil {
		t.Fatal(err)
	}
	finish(401)
	if err := svc.CloseSpool(); err != nil {
		t.Fatal(err)
	}
	replay := filepath.Join(t.TempDir(), "replay")
	if err := os.Mkdir(replay, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"events.db", "reviews.db"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(replay, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writer := open(dir)
	if err := writer.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := writer.Traffic(ctx, 1, nil)
	if err != nil || len(page.Risk.Recent) != 1 {
		t.Fatal(err)
	}
	row := page.Risk.Recent[0]
	if row.Action != risk.AdminLogin || row.Status != 401 || row.Score != 25 || row.Provider != "cloudflare" || row.RequestID != "" || row.TraceID != "" || row.Version != 1 || row.Fingerprint == "" || row.ExpiresAt.Sub(row.At) != 7*24*time.Hour {
		t.Fatal("复核记录字段恢复错误", row)
	}
	if err := writer.Feedback(ctx, 1, &securitydto.FeedbackReq{EventID: row.ID, Version: 1, Verdict: "false_positive"}); err != nil {
		t.Fatal(err)
	}
	restarted := open(replay)
	if err := restarted.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	page, err = restarted.Traffic(ctx, 1, nil)
	if err != nil || len(page.Risk.Recent) != 1 || page.QueueSize != 0 || page.Risk.ReviewQueue != 0 || page.Risk.Recent[0].Verdict != "false_positive" || page.Risk.Recent[0].Version != 2 {
		t.Fatal("复核被重放覆盖", err)
	}
	var events []securitymodel.EventEntity
	if err := db.Find(&events).Error; err != nil || len(events) != 1 {
		t.Fatal(err, len(events))
	}
	event := events[0]
	if event.ID == "" || event.RequestID != result.RequestID || event.Route != result.Route || event.ClientIP != result.ClientIP || event.CountryCode != "US" || event.Method != "POST" || event.BodyInspection != result.BodyInspection || len(event.Matches) != 1 || event.Matches[0] != result.Matches[0] || !event.CreateTime.Equal(at) || !event.UpdateTime.Equal(at) {
		t.Fatal("观察记录字段恢复错误", event)
	}
}
