package feature

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	cartdto "go_wp/internal/module/cart/dto"
	cartmodel "go_wp/internal/module/cart/model"
	cartservice "go_wp/internal/module/cart/service"
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	ordercontract "go_wp/internal/module/order/contract"
	orderservice "go_wp/internal/module/order/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/rls"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

type recoveryFakeMail struct {
	mailcontract.MailService
	mu       sync.Mutex
	sentTo   []string
	failAddr map[string]bool
}

func (f *recoveryFakeMail) SendTemplate(_ context.Context, req *mailcontract.SendTemplateReq) (*maildto.SendResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAddr[req.To] {
		return nil, errors.New("smtp rejected")
	}
	f.sentTo = append(f.sentTo, req.To)
	return &maildto.SendResult{Queued: true}, nil
}

type recoveryOrders struct {
	ordercontract.OrderService
	created         atomic.Int64
	failAfterInsert error
}

func (f *recoveryOrders) CreateCouponTx(ctx context.Context, tx *gorm.DB, req *ordercontract.CouponSaveReq) (*ordercontract.CouponResp, error) {
	res, err := f.OrderService.CreateCouponTx(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if f.failAfterInsert != nil {
		return nil, f.failAfterInsert
	}
	f.created.Add(1)
	return res, nil
}

func newCartRecoveryFixture(t *testing.T) (*gorm.DB, *cartmodel.Model, *projectservice.Service, string, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if err := schema.Apply(db); err != nil {
		t.Fatalf("schema.Apply: %v", err)
	}
	projects := projectservice.NewService(db)
	p, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "挽回测试工程"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	var siteID string
	if err := rls.InProjectScope(context.Background(), db, p.ID, func(tx *gorm.DB) error {
		return tx.Table("public.sites").Select("id").Where("project_id = ? AND is_default = true", p.ID).Scan(&siteID).Error
	}); err != nil || siteID == "" {
		t.Fatalf("read default site: id=%q err=%v", siteID, err)
	}
	return db, cartmodel.NewModel(db), projects, p.ID, siteID
}

func TestCartUpsertSnapshotResetsRecoveryFields(t *testing.T) {
	_, m, _, pid, sid := newCartRecoveryFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	sentAt := now.Add(-time.Hour)
	recAt := now.Add(-30 * time.Minute)
	snapID := uuid.NewString()

	// 创建一条已完成并带有历史挽回字段的快照。
	if err := m.UpsertSnapshot(ctx, &cartmodel.SnapshotEntity{
		ID: snapID, ProjectID: pid, SiteID: sid, VisitorKey: "vis-1",
		Items: []byte(`[]`), LineCount: 1, ItemCount: 1, Total: 100, Currency: "CNY",
		Status: "completed", LastActiveAt: now,
		RecoveryCouponCode: "RECOVER-OLD", RecoveryEmailSentAt: &sentAt, RecoveredAt: &recAt, RecoveryAttempts: 3,
		CreateTime: now, UpdateTime: now,
	}); err != nil {
		t.Fatalf("seed completed snapshot: %v", err)
	}
	// 再次加购（status=active）复用同一访客行，必须重置挽回字段。
	if err := m.UpsertSnapshot(ctx, &cartmodel.SnapshotEntity{
		ID: uuid.NewString(), ProjectID: pid, SiteID: sid, VisitorKey: "vis-1",
		Items: []byte(`[{"variantId":"v1","quantity":1}]`), LineCount: 1, ItemCount: 1, Total: 200, Currency: "CNY",
		Status: "active", LastActiveAt: now.Add(time.Minute),
		CreateTime: now, UpdateTime: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("upsert active snapshot: %v", err)
	}
	got, err := m.GetSnapshotByVisitor(ctx, pid, sid, "vis-1")
	if err != nil {
		t.Fatalf("GetSnapshotByVisitor: %v", err)
	}
	if got.RecoveryCouponCode != "" || got.RecoveryEmailSentAt != nil || got.RecoveredAt != nil || got.RecoveryAttempts != 0 {
		t.Fatalf("复用终态访客行后应重置全部挽回字段，实际: code=%q sentAt=%v recAt=%v attempts=%d",
			got.RecoveryCouponCode, got.RecoveryEmailSentAt, got.RecoveredAt, got.RecoveryAttempts)
	}
}

func TestCartRecoveryEmailClaimReleaseAndHeadOfLine(t *testing.T) {
	db, m, projects, pid, sid := newCartRecoveryFixture(t)
	ctx := context.Background()
	mail := &recoveryFakeMail{failAddr: map[string]bool{"bad@example.com": true}}
	svc := cartservice.NewService(nil, nil, nil, "secret", nil, nil, db, mail)
	svc.LinkModuleSettings(projects)

	if err := svc.SaveCartSettings(ctx, pid, &cartdto.CartSettingsResp{
		TrackingEnabled: true, AbandonAfterMinutes: 60,
		RecoveryEnabled: true, RecoveryEmailEnabled: true,
		RecoveryCouponType: "fixed", RecoveryCouponExpireDays: 7,
		RecoveryEmailTemplateKey: "cart_abandoned",
	}, "1", "admin"); err != nil {
		t.Fatalf("SaveCartSettings: %v", err)
	}

	old := time.Now().UTC().Add(-2 * time.Hour)
	badID, goodID := uuid.NewString(), uuid.NewString()
	for _, row := range []struct {
		id, vis, email string
		at             time.Time
	}{
		{badID, "vis-bad", "bad@example.com", old.Add(-10 * time.Minute)},
		{goodID, "vis-good", "good@example.com", old},
	} {
		if err := m.UpsertSnapshot(ctx, &cartmodel.SnapshotEntity{
			ID: row.id, ProjectID: pid, SiteID: sid, VisitorKey: row.vis,
			Items: []byte(`[]`), LineCount: 1, ItemCount: 1, Total: 100, Currency: "CNY",
			Status: "active", Email: row.email, LastActiveAt: row.at, CreateTime: row.at, UpdateTime: row.at,
		}); err != nil {
			t.Fatalf("seed %s: %v", row.vis, err)
		}
	}

	// 第 1 轮：bad 失败并累加 attempts（回滚 sent_at），good 成功发信。
	projList, _ := projects.List(ctx)
	sent := svc.RunAbandonedRecovery(ctx, projList)
	if sent != 1 {
		t.Fatalf("首轮应成功发送 1 封邮件，实际 %d", sent)
	}
	badAfter, _ := m.GetSnapshot(ctx, pid, badID)
	if badAfter.RecoveryEmailSentAt != nil || badAfter.RecoveryAttempts != 1 {
		t.Fatalf("发信失败应回滚发送时间并保留 attempts=1，实际 sentAt=%v attempts=%d", badAfter.RecoveryEmailSentAt, badAfter.RecoveryAttempts)
	}

	// 并发发送同一快照：原子占位保证仅 1 封真正发出。
	okID := uuid.NewString()
	if err := m.UpsertSnapshot(ctx, &cartmodel.SnapshotEntity{
		ID: okID, ProjectID: pid, SiteID: sid, VisitorKey: "vis-race",
		Items: []byte(`[]`), LineCount: 1, ItemCount: 1, Total: 100, Currency: "CNY",
		Status: "active", Email: "race@example.com", LastActiveAt: old, CreateTime: old, UpdateTime: old,
	}); err != nil {
		t.Fatalf("seed race: %v", err)
	}
	var wg sync.WaitGroup
	var wins atomic.Int64
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.SendRecoveryEmail(ctx, pid, okID, 1, "主站"); err == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("并发发信只应成功 1 次，实际 %d", wins.Load())
	}

	// bad 累计达 5 次后应自动退出挽回队列（无队头阻塞）。
	for i := 0; i < 5; i++ {
		_ = svc.SendRecoveryEmail(ctx, pid, badID, 1, "主站")
	}
	pending, err := m.ListPendingRecovery(ctx, pid, time.Now().UTC(), 5, 10)
	if err != nil {
		t.Fatalf("ListPendingRecovery: %v", err)
	}
	for _, r := range pending {
		if r.ID == badID {
			t.Fatalf("达到最大尝试次数的失败快照不应继续留在队列造成队头阻塞")
		}
	}
}

func TestCartRecoveryCouponConditionalAndConcurrency(t *testing.T) {
	db, m, projects, pid, sid := newCartRecoveryFixture(t)
	ctx := context.Background()
	orders := &recoveryOrders{OrderService: orderservice.NewService(orderservice.ServiceDeps{DB: db})}
	svc := cartservice.NewService(orders, nil, nil, "secret", nil, nil, db, nil)
	svc.LinkModuleSettings(projects)

	if err := svc.SaveCartSettings(ctx, pid, &cartdto.CartSettingsResp{
		TrackingEnabled: true, AbandonAfterMinutes: 60,
		RecoveryEnabled: true, RecoveryCouponEnabled: true,
		RecoveryCouponType: "fixed", RecoveryCouponAmount: 100, RecoveryCouponExpireDays: 7,
		RecoveryEmailTemplateKey: "cart_abandoned",
	}, "1", "admin"); err != nil {
		t.Fatalf("SaveCartSettings: %v", err)
	}
	snapID := uuid.NewString()
	now := time.Now().UTC()
	if err := m.UpsertSnapshot(ctx, &cartmodel.SnapshotEntity{
		ID: snapID, ProjectID: pid, SiteID: sid, VisitorKey: "vis-coupon",
		Items: []byte(`[]`), LineCount: 1, ItemCount: 1, Total: 100, Currency: "CNY",
		Status: "active", LastActiveAt: now, CreateTime: now, UpdateTime: now,
	}); err != nil {
		t.Fatalf("seed coupon snapshot: %v", err)
	}

	checkCoupons := func(want int64) {
		t.Helper()
		var n int64
		if err := rls.InProjectScope(ctx, db, pid, func(tx *gorm.DB) error {
			return tx.Table("coupons").Where("project_id = ?", pid).Count(&n).Error
		}); err != nil || n != want {
			t.Fatalf("数据库券数 %d，预期 %d，%v", n, want, err)
		}
	}
	orders.failAfterInsert = errors.New("模拟写券后失败")
	if code, err := svc.CreateRecoveryCoupon(ctx, pid, snapID, 1, "admin"); !errors.Is(err, orders.failAfterInsert) || code != "" {
		t.Fatalf("写券后失败应回滚 %q %v", code, err)
	}
	if snap, err := m.GetSnapshot(ctx, pid, snapID); err != nil || snap == nil || snap.RecoveryCouponCode != "" {
		t.Fatalf("快照券码未回滚 %+v %v", snap, err)
	}
	checkCoupons(0)
	orders.failAfterInsert = nil
	var wg sync.WaitGroup
	codes := make([]string, 4)
	errs := make([]error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], errs[i] = svc.CreateRecoveryCoupon(ctx, pid, snapID, 1, "admin")
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("并发创建召回券 #%d 失败: %v", i, err)
		}
		if codes[i] != codes[0] {
			t.Fatalf("并发创建召回券必须返回同一券码: %q vs %q", codes[0], codes[i])
		}
	}
	if orders.created.Load() != 1 {
		t.Fatalf("并发创建召回券只应调用 1 次 CreateCouponTx，实际 %d", orders.created.Load())
	}

	checkCoupons(1)
	// 直接测试 SetRecoveryCouponIfEmpty 不覆盖已有券码。
	applied, cur, err := m.SetRecoveryCouponIfEmpty(ctx, pid, snapID, "RECOVER-SECOND", now)
	if err != nil || applied || cur != codes[0] {
		t.Fatalf("已有券码时 SetRecoveryCouponIfEmpty 不得覆盖，实际 applied=%v cur=%q err=%v", applied, cur, err)
	}
}

func TestCartSettingsSaveAtomicWithAudit(t *testing.T) {
	db, _, projects, pid, _ := newCartRecoveryFixture(t)
	ctx := context.Background()
	svc := cartservice.NewService(nil, nil, nil, "secret", nil, nil, db, nil)
	svc.LinkModuleSettings(projects)

	if err := svc.SaveCartSettings(ctx, pid, &cartdto.CartSettingsResp{
		TrackingEnabled: true, AbandonAfterMinutes: 120,
		RecoveryEnabled: true, RecoveryCouponEnabled: true,
		RecoveryCouponType: "percent", RecoveryCouponAmount: 15, RecoveryCouponExpireDays: 7,
		RecoveryEmailTemplateKey: "cart_abandoned",
	}, "1", "测试管理员"); err != nil {
		t.Fatalf("SaveCartSettings: %v", err)
	}
	var count int64
	if err := rls.InProjectScope(ctx, db, pid, func(tx *gorm.DB) error {
		return tx.Table("setting_audit_logs").
			Where("project_id = ? AND module = 'cart' AND setting_key = 'cart_settings' AND operator_name = '测试管理员'", pid).
			Count(&count).Error
	}); err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if count != 1 {
		t.Fatalf("保存弃购设置应在同一事务写入 1 条审计记录，实际 %d", count)
	}
}
