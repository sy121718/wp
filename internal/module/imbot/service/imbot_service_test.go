package imbotservice

import (
	"context"
	"errors"
	"go_wp/pkg/pagination"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	analyticscontract "go_wp/internal/module/analytics/contract"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	inventorycontract "go_wp/internal/module/inventory/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/im"
)

type memBotStore struct {
	mu   sync.Mutex
	rows map[string]*imbotmodel.BotEntity
}

func newMemBotStore() *memBotStore {
	return &memBotStore{rows: make(map[string]*imbotmodel.BotEntity)}
}

func (m *memBotStore) InTx(_ context.Context, fn func(tx *gorm.DB) error) error { return fn(nil) }

func (m *memBotStore) List(_ context.Context) ([]*imbotmodel.BotEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*imbotmodel.BotEntity
	for _, r := range m.rows {
		if r.DeletedAt == nil {
			cp := *r
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (m *memBotStore) ListEnabled(ctx context.Context) ([]*imbotmodel.BotEntity, error) {
	all, _ := m.List(ctx)
	var out []*imbotmodel.BotEntity
	for _, r := range all {
		if r.Status == imbotenums.StatusEnabled {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memBotStore) Get(_ context.Context, id string) (*imbotmodel.BotEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || r.DeletedAt != nil {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *r
	return &cp, nil
}

func (m *memBotStore) GetTx(ctx context.Context, _ *gorm.DB, id string) (*imbotmodel.BotEntity, error) {
	return m.Get(ctx, id)
}

func (m *memBotStore) ExistsNameTx(_ context.Context, _ *gorm.DB, name, excludeID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.DeletedAt == nil && r.Name == name && r.ID != excludeID {
			return true, nil
		}
	}
	return false, nil
}

func (m *memBotStore) CreateTx(_ context.Context, _ *gorm.DB, e *imbotmodel.BotEntity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *e
	m.rows[e.ID] = &cp
	return nil
}

func (m *memBotStore) UpdateTx(_ context.Context, _ *gorm.DB, e *imbotmodel.BotEntity) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[e.ID]
	if !ok || r.DeletedAt != nil {
		return 0, nil
	}
	cp := *e
	m.rows[e.ID] = &cp
	return 1, nil
}

func (m *memBotStore) UpdateStatusTx(_ context.Context, _ *gorm.DB, id string, status int, updatedAt time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || r.DeletedAt != nil {
		return 0, nil
	}
	r.Status = status
	r.UpdatedAt = updatedAt
	return 1, nil
}

func (m *memBotStore) SoftDeleteTx(_ context.Context, _ *gorm.DB, id string, deletedAt time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || r.DeletedAt != nil {
		return 0, nil
	}
	r.DeletedAt = &deletedAt
	return 1, nil
}

type memReportStore struct {
	mu   sync.Mutex
	rows map[string]*imbotmodel.ReportJobEntity
}

func newMemReportStore() *memReportStore {
	return &memReportStore{rows: make(map[string]*imbotmodel.ReportJobEntity)}
}

func (m *memReportStore) InProjectTx(_ context.Context, _ string, fn func(tx *gorm.DB) error) error {
	return fn(nil)
}

func (m *memReportStore) List(_ context.Context, projectID string) ([]*imbotmodel.ReportJobEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*imbotmodel.ReportJobEntity
	for _, r := range m.rows {
		if r.DeletedAt == nil && r.ProjectID == projectID {
			cp := *r
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (m *memReportStore) ListEnabled(ctx context.Context, projectID string) ([]*imbotmodel.ReportJobEntity, error) {
	all, _ := m.List(ctx, projectID)
	var out []*imbotmodel.ReportJobEntity
	for _, r := range all {
		if r.Status == imbotenums.StatusEnabled {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memReportStore) Get(_ context.Context, projectID, id string) (*imbotmodel.ReportJobEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || r.DeletedAt != nil || r.ProjectID != projectID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *r
	return &cp, nil
}

func (m *memReportStore) GetTx(ctx context.Context, _ *gorm.DB, projectID, id string) (*imbotmodel.ReportJobEntity, error) {
	return m.Get(ctx, projectID, id)
}

func (m *memReportStore) ExistsActiveByBot(_ context.Context, projectID, botID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.DeletedAt == nil && r.ProjectID == projectID && r.BotID == botID {
			return true, nil
		}
	}
	return false, nil
}

func (m *memReportStore) CreateTx(_ context.Context, _ *gorm.DB, e *imbotmodel.ReportJobEntity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *e
	m.rows[e.ID] = &cp
	return nil
}

func (m *memReportStore) UpdateTx(_ context.Context, _ *gorm.DB, e *imbotmodel.ReportJobEntity) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *e
	m.rows[e.ID] = &cp
	return 1, nil
}

func (m *memReportStore) SoftDeleteTx(_ context.Context, _ *gorm.DB, projectID, id string, deletedAt time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || r.DeletedAt != nil || r.ProjectID != projectID {
		return 0, nil
	}
	r.DeletedAt = &deletedAt
	return 1, nil
}

func (m *memReportStore) MarkRunResultTx(_ context.Context, _ *gorm.DB, projectID, id string, runAt time.Time, status, errMsg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || r.ProjectID != projectID {
		return nil
	}
	r.LastRunAt = &runAt
	r.LastStatus = status
	r.LastError = errMsg
	return nil
}

type memLogStore struct {
	mu   sync.Mutex
	rows []*imbotmodel.DeliveryLogEntity
}

func (m *memLogStore) Create(_ context.Context, e *imbotmodel.DeliveryLogEntity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *e
	cp.ID = int64(len(m.rows) + 1)
	m.rows = append(m.rows, &cp)
	return nil
}

func (m *memLogStore) ListPage(_ context.Context, projectID string, resolve pagination.Range) ([]*imbotmodel.DeliveryLogEntity, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var filtered []*imbotmodel.DeliveryLogEntity
	for i := len(m.rows) - 1; i >= 0; i-- {
		r := m.rows[i]
		if projectID == "" {
			if r.ProjectID == nil {
				filtered = append(filtered, r)
			}
		} else if r.ProjectID != nil && *r.ProjectID == projectID {
			filtered = append(filtered, r)
		}
	}
	total := int64(len(filtered))
	offset, limit := resolve(total)
	if offset >= len(filtered) {
		return nil, total, nil
	}
	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[offset:end], total, nil
}

type fakeDriver struct {
	mu        sync.Mutex
	sent      []im.OutboundMessage
	connected chan struct{}
}

func (f *fakeDriver) Platform() im.Platform         { return im.PlatformFeishu }
func (f *fakeDriver) Capabilities() im.Capabilities { return im.Capabilities{LongConn: true} }
func (f *fakeDriver) Status() im.StatusSnapshot     { return im.StatusSnapshot{State: im.StateConnected} }
func (f *fakeDriver) Connect(ctx context.Context, _ im.EventHandler) error {
	select {
	case f.connected <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil
}
func (f *fakeDriver) Send(_ context.Context, msg im.OutboundMessage) (im.SendResult, error) {
	f.mu.Lock()
	f.sent = append(f.sent, msg)
	f.mu.Unlock()
	return im.SendResult{MessageID: "msg-fake-1"}, nil
}
func (f *fakeDriver) SendCard(_ context.Context, _ im.CardMessage) (im.SendResult, error) {
	return im.SendResult{MessageID: "card-fake-1"}, nil
}

const testImbotProjectID = "11111111-1111-1111-1111-111111111111"

type stubProjects struct{ projectcontract.ProjectReader }

func (stubProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: testImbotProjectID, Name: "主站"}}, nil
}

type stubTraffic struct{}

func (stubTraffic) Summary(_ context.Context, req *analyticscontract.SummaryReq) (*analyticscontract.SummaryResp, error) {
	return &analyticscontract.SummaryResp{ProjectID: req.ProjectID, Total: 320, Visitors: 120}, nil
}

type stubOrders struct{}

func (stubOrders) SummaryByRange(_ context.Context, req *ordercontract.OrderRangeSummaryReq) (*ordercontract.OrderRangeSummaryResp, error) {
	return &ordercontract.OrderRangeSummaryResp{ProjectID: req.ProjectID, OrderCount: 15, PaidOrderCount: 12, NetSalesLabel: "2580.00"}, nil
}

type stubInventory struct{}

func (stubInventory) WarehouseOverview(_ context.Context, _ string, _, _ string) (*inventorycontract.WarehouseOverviewStats, error) {
	return &inventorycontract.WarehouseOverviewStats{TotalAvailable: 880, OutAlertCount: 2, LowAlertCount: 5}, nil
}

func TestBotCRUDAndSecretPreservation(t *testing.T) {
	bots := newMemBotStore()
	logs := &memLogStore{}
	drv := &fakeDriver{connected: make(chan struct{}, 1)}

	svc := newServiceWithStores(bots, newMemReportStore(), logs, newMemBindingStore(), ServiceDeps{
		CipherSecret: "test-secret-32-bytes-key-material",
		DriverFactory: func(_ im.DriverConfig) (im.Driver, error) {
			return drv, nil
		},
	})

	created, err := svc.SaveBot(context.Background(), &imbotdto.BotFormReq{
		Name:      "飞书运营机器人",
		Platform:  imbotenums.PlatformFeishu,
		AppID:     "cli_1",
		AppSecret: "sec_original",
		Status:    imbotenums.StatusEnabled,
	})
	if err != nil {
		t.Fatalf("新建失败: %v", err)
	}
	if !created.Configured {
		t.Fatal("应标记 Configured=true")
	}

	// 同名冲突
	if _, err := svc.SaveBot(context.Background(), &imbotdto.BotFormReq{
		Name:      "飞书运营机器人",
		Platform:  imbotenums.PlatformDingTalk,
		AppID:     "dt_1",
		AppSecret: "dt_sec",
	}); err == nil {
		t.Fatal("重名应当拒绝")
	}

	// 编辑留空密钥应保留原密文
	origCipher := bots.rows[created.ID].SecretCipher
	if _, err := svc.SaveBot(context.Background(), &imbotdto.BotFormReq{
		ID:       created.ID,
		Name:     "飞书运营机器人-改",
		Platform: imbotenums.PlatformFeishu,
		AppID:    "cli_1",
		Status:   imbotenums.StatusDisabled,
	}); err != nil {
		t.Fatalf("编辑失败: %v", err)
	}
	if bots.rows[created.ID].Status != imbotenums.StatusEnabled {
		t.Fatal("编辑不应绕过独立启停操作")
	}
	if bots.rows[created.ID].SecretCipher != origCipher {
		t.Fatal("编辑留空密钥不应覆盖原密钥")
	}

	// 测试发送并验证投递日志
	if err := svc.TestBotSend(context.Background(), &imbotdto.BotTestReq{
		ID:         created.ID,
		TargetType: imbotenums.TargetUser,
		TargetID:   "ou_1",
		Content:    "测试一下",
	}); err != nil {
		t.Fatalf("TestBotSend 失败: %v", err)
	}
	page, err := svc.ListDeliveryLogs(context.Background(), "", 1, 20)
	if err != nil || page.Total != 1 || page.Items[0].Status != imbotenums.DeliveryStatusOK {
		t.Fatalf("投递日志异常: page=%+v err=%v", page, err)
	}
}

type failingChatAI struct{ aicontract.AIService }

func (failingChatAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return nil, errors.New("ai down")
}

func TestReportCronTickAndGracefulAIFallback(t *testing.T) {
	bots := newMemBotStore()
	reports := newMemReportStore()
	logs := &memLogStore{}
	drv := &fakeDriver{connected: make(chan struct{}, 1)}

	svc := newServiceWithStores(bots, reports, logs, newMemBindingStore(), ServiceDeps{
		CipherSecret: "test-secret-32-bytes-key-material",
		Projects:     stubProjects{},
		AI:           failingChatAI{},
		Traffic:      stubTraffic{},
		Orders:       stubOrders{},
		Inventory:    stubInventory{},
		DriverFactory: func(_ im.DriverConfig) (im.Driver, error) {
			return drv, nil
		},
	})

	bot, err := svc.SaveBot(context.Background(), &imbotdto.BotFormReq{
		Name:      "日报机器人",
		Platform:  imbotenums.PlatformWeComBot,
		AppID:     "wb_1",
		AppSecret: "wb_sec",
		Status:    imbotenums.StatusEnabled,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 非法 Cron 应拒绝
	if _, err := svc.SaveReportJob(context.Background(), &imbotdto.ReportJobFormReq{
		ProjectID:  testImbotProjectID,
		BotID:      bot.ID,
		Name:       "坏任务",
		TargetType: imbotenums.TargetChat,
		TargetID:   "chat-1",
		CronExpr:   "bad-cron",
		Status:     imbotenums.StatusEnabled,
	}); err == nil {
		t.Fatal("非法 cron 表达式应被拒绝")
	}

	// 每分钟触发的任务，即使 AI 挂掉也应降级发出纯数据日报
	job, err := svc.SaveReportJob(context.Background(), &imbotdto.ReportJobFormReq{
		ProjectID:       testImbotProjectID,
		BotID:           bot.ID,
		Name:            "每日经营日报",
		TargetType:      imbotenums.TargetChat,
		TargetID:        "chat-1",
		CronExpr:        "* * * * *",
		MetricTraffic:   "1",
		MetricOrders:    "1",
		MetricInventory: "1",
		AISummary:       "1",
		Status:          imbotenums.StatusEnabled,
	})
	if err != nil {
		t.Fatalf("保存汇报任务失败: %v", err)
	}

	svc.TickDueReports(context.Background(), time.Now().UTC())

	if len(drv.sent) != 1 {
		t.Fatalf("期望推送 1 条日报，实际 %d", len(drv.sent))
	}
	md := drv.sent[0].Markdown
	if !strings.Contains(md, "320") || !strings.Contains(md, "2580.00") || !strings.Contains(md, "880") {
		t.Fatalf("日报内容缺少指标数据:\n%s", md)
	}
	gotJob, err := svc.GetReportJob(context.Background(), testImbotProjectID, job.ID)
	if err != nil || gotJob.LastStatus != imbotenums.DeliveryStatusOK {
		t.Fatalf("汇报执行状态未更新: %+v err=%v", gotJob, err)
	}
}

func TestRuntimeManagerStartsAndReloadsCleanly(t *testing.T) {
	bots := newMemBotStore()
	drv := &fakeDriver{connected: make(chan struct{}, 2)}
	svc := newServiceWithStores(bots, newMemReportStore(), &memLogStore{}, newMemBindingStore(), ServiceDeps{
		CipherSecret: "test-secret-32-bytes-key-material",
		DriverFactory: func(_ im.DriverConfig) (im.Driver, error) {
			return drv, nil
		},
	})
	_, err := svc.SaveBot(context.Background(), &imbotdto.BotFormReq{
		Name:      "长连接机器人",
		Platform:  imbotenums.PlatformDingTalk,
		AppID:     "dt_1",
		AppSecret: "dt_sec",
		Status:    imbotenums.StatusEnabled,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.RunRuntime(ctx)
		close(done)
	}()

	select {
	case <-drv.connected:
	case <-time.After(2 * time.Second):
		t.Fatal("长连接运行时未拉起驱动")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunRuntime 未在取消后干净退出")
	}
}

func TestBotActionEligibility(t *testing.T) {
	svc := &Service{}
	for _, tc := range []struct {
		platform      string
		status        int
		test, inspect bool
		next          int
	}{
		{imbotenums.PlatformFeishu, 1, true, true, 0},
		{imbotenums.PlatformLark, 1, true, true, 0},
		{imbotenums.PlatformDingTalk, 1, true, false, 0},
		{imbotenums.PlatformWeComBot, 1, true, false, 0},
		{imbotenums.PlatformFeishu, 0, false, false, 1},
	} {
		bot := svc.toBotResp(&imbotmodel.BotEntity{Platform: tc.platform, Status: tc.status})
		if bot.CanTest != tc.test || bot.CanInspect != tc.inspect || bot.CanBindDirect != tc.inspect || bot.NextStatus != tc.next {
			t.Fatalf("动作资格错误：%+v", bot)
		}
	}
}
