package imbotservice

import (
	"context"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	"go_wp/pkg/im"
)

type memBindingStore struct {
	mu   sync.Mutex
	seq  int64
	rows map[int64]*imbotmodel.AdminBindingEntity
}

func newMemBindingStore() *memBindingStore {
	return &memBindingStore{rows: make(map[int64]*imbotmodel.AdminBindingEntity)}
}

func (m *memBindingStore) InTx(_ context.Context, fn func(tx *gorm.DB) error) error {
	return fn(nil)
}

func (m *memBindingStore) List(_ context.Context) ([]*imbotmodel.AdminBindingEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*imbotmodel.AdminBindingEntity
	for _, r := range m.rows {
		cp := *r
		out = append(out, &cp)
	}
	return out, nil
}

func (m *memBindingStore) ListByAdmin(_ context.Context, adminUserID uint64) ([]*imbotmodel.AdminBindingEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*imbotmodel.AdminBindingEntity
	for _, r := range m.rows {
		if r.AdminUserID == adminUserID {
			cp := *r
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (m *memBindingStore) GetByID(_ context.Context, id int64) (*imbotmodel.AdminBindingEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *r
	return &cp, nil
}

func (m *memBindingStore) GetByExternal(_ context.Context, botID, externalUserID string) (*imbotmodel.AdminBindingEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.BotID == botID && r.ExternalUserID == externalUserID && r.Status == 1 {
			cp := *r
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (m *memBindingStore) GetByExternalAnyTx(_ context.Context, _ *gorm.DB, botID, externalUserID string) (*imbotmodel.AdminBindingEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.BotID == botID && r.ExternalUserID == externalUserID {
			cp := *r
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (m *memBindingStore) Upsert(_ context.Context, e *imbotmodel.AdminBindingEntity) error {
	return m.UpsertTx(context.Background(), nil, e)
}

func (m *memBindingStore) UpsertTx(_ context.Context, _ *gorm.DB, e *imbotmodel.AdminBindingEntity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.rows {
		if r.BotID == e.BotID && r.ExternalUserID == e.ExternalUserID {
			cp := *e
			cp.ID = id
			m.rows[id] = &cp
			return nil
		}
	}
	m.seq++
	cp := *e
	cp.ID = m.seq
	m.rows[cp.ID] = &cp
	return nil
}

func (m *memBindingStore) DeleteByID(_ context.Context, id int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rows[id]; !ok {
		return 0, nil
	}
	delete(m.rows, id)
	return 1, nil
}

func (m *memBindingStore) DeleteByBotTx(_ context.Context, _ *gorm.DB, botID string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for id, r := range m.rows {
		if r.BotID == botID {
			delete(m.rows, id)
			n++
		}
	}
	return n, nil
}

type recordingDriver struct {
	mu    sync.Mutex
	sent  []im.OutboundMessage
	cards []im.CardMessage
}

func (d *recordingDriver) Platform() im.Platform         { return im.PlatformFeishu }
func (d *recordingDriver) Capabilities() im.Capabilities { return im.Capabilities{LongConn: true} }
func (d *recordingDriver) Status() im.StatusSnapshot {
	return im.StatusSnapshot{State: im.StateConnected}
}
func (d *recordingDriver) Connect(ctx context.Context, _ im.EventHandler) error {
	<-ctx.Done()
	return nil
}
func (d *recordingDriver) Send(_ context.Context, msg im.OutboundMessage) (im.SendResult, error) {
	d.mu.Lock()
	d.sent = append(d.sent, msg)
	d.mu.Unlock()
	return im.SendResult{MessageID: "out-1"}, nil
}
func (d *recordingDriver) SendCard(_ context.Context, card im.CardMessage) (im.SendResult, error) {
	d.mu.Lock()
	d.cards = append(d.cards, card)
	d.mu.Unlock()
	return im.SendResult{MessageID: "card-1"}, nil
}

type mockAssistant struct {
	mu    sync.Mutex
	asked []struct {
		userID            int64
		sessionKey, input string
	}
	confirmed    []string
	cancelled    []string
	pendingReply []aicontract.ActionConfirmCardResp
}

func (m *mockAssistant) Ask(_ context.Context, userID int64, sessionKey, input string) (*aicontract.AssistantReplyResp, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, struct {
		userID            int64
		sessionKey, input string
	}{userID, sessionKey, input})
	return &aicontract.AssistantReplyResp{
		SessionID:      11,
		Answer:         "已为您预演发布首页。",
		PendingActions: m.pendingReply,
	}, nil
}

func (m *mockAssistant) ConfirmAction(_ context.Context, _ int64, actionID string) (*aicontract.PendingActionConfirmResp, error) {
	m.mu.Lock()
	m.confirmed = append(m.confirmed, actionID)
	m.mu.Unlock()
	return &aicontract.PendingActionConfirmResp{ActionID: actionID, Status: "executed", StatusCode: 200, Result: []byte(`{"ok":true}`)}, nil
}

func (m *mockAssistant) CancelAction(_ context.Context, _ int64, actionID string) (*aicontract.PendingActionConfirmResp, error) {
	m.mu.Lock()
	m.cancelled = append(m.cancelled, actionID)
	m.mu.Unlock()
	return &aicontract.PendingActionConfirmResp{ActionID: actionID, Status: "cancelled"}, nil
}

type stubAdmins struct {
	active bool
}

func (s stubAdmins) AdminsByIDs(_ context.Context, ids []uint64) (map[uint64]admincontract.AdminBasic, error) {
	out := make(map[uint64]admincontract.AdminBasic, len(ids))
	for _, id := range ids {
		out[id] = admincontract.AdminBasic{ID: id, Username: "admin1", DisplayName: "主管理员"}
	}
	return out, nil
}

func (s stubAdmins) ListActiveAdminsBasic(context.Context) ([]admincontract.AdminBasic, error) {
	return []admincontract.AdminBasic{{ID: 1, Username: "admin1", DisplayName: "主管理员"}}, nil
}

func (s stubAdmins) AdminActive(_ context.Context, _ uint64) (bool, error) {
	return s.active, nil
}

func TestBindingLifecycleAndAssistantRoundTrip(t *testing.T) {
	drv := &recordingDriver{}
	ast := &mockAssistant{
		pendingReply: []aicontract.ActionConfirmCardResp{{
			ActionID: "act-uid-99",
			Method:   "POST",
			Path:     "/api/v1/pages/p1/publish",
			Summary:  "发布首页",
		}},
	}
	svc := newServiceWithStores(newMemBotStore(), newMemReportStore(), &memLogStore{}, newMemBindingStore(), ServiceDeps{
		CipherSecret: "test-secret-32-bytes-key-material",
		Assistant:    ast,
		Admins:       stubAdmins{active: true},
		AdminStates:  stubAdmins{active: true},
		DriverFactory: func(_ im.DriverConfig) (im.Driver, error) {
			return drv, nil
		},
	})

	bot, err := svc.SaveBot(context.Background(), &imbotdto.BotFormReq{
		Name:      "飞书助手",
		Platform:  imbotenums.PlatformFeishu,
		AppID:     "cli_1",
		AppSecret: "sec_1",
		Status:    imbotenums.StatusEnabled,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. 未绑定时发私聊应返回绑定引导
	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "m1",
		ChatType:  im.TargetUser,
		ChatID:    "ou_1",
		SenderID:  "ou_1",
		Text:      "今天订单如何",
	}); err != nil {
		t.Fatal(err)
	}
	if len(drv.sent) != 1 || !strings.Contains(drv.sent[0].Text, "/bind") {
		t.Fatalf("未绑定应返回绑定指引，实际 %+v", drv.sent)
	}

	// 2. 签发一次性绑定码并在私聊 /bind 核销
	codeResp, err := svc.IssueBindCode(context.Background(), 7)
	if err != nil || len(codeResp.Code) != 6 {
		t.Fatalf("签发绑定码失败: %+v err=%v", codeResp, err)
	}
	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:   im.PlatformFeishu,
		Kind:       im.EventMessage,
		MessageID:  "m2",
		ChatType:   im.TargetUser,
		ChatID:     "ou_1",
		SenderID:   "ou_1",
		SenderName: "张三",
		Text:       "/bind " + codeResp.Code,
	}); err != nil {
		t.Fatal(err)
	}
	// 同码重用应失败
	if _, err := svc.ConsumeBindCodeAndBind(context.Background(), bot.ID, "ou_2", "李四", codeResp.Code); err == nil {
		t.Fatal("一次性绑定码不应允许重复使用")
	}

	// 3. 绑定列表越权解绑拦截
	bindings, err := svc.ListBindings(context.Background(), 7, false)
	if err != nil || len(bindings) != 1 || bindings[0].AdminName != "主管理员" {
		t.Fatalf("绑定列表异常: %+v err=%v", bindings, err)
	}
	if err := svc.DeleteBinding(context.Background(), 99, false, bindings[0].ID); err == nil {
		t.Fatal("非超管不应能解绑他人绑定")
	}

	// 4. 已绑定管理员私聊发消息 -> 调 AssistantPort.Ask 并下发确认卡
	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "m3",
		ChatType:  im.TargetUser,
		ChatID:    "ou_1",
		SenderID:  "ou_1",
		Text:      "帮我发布首页",
	}); err != nil {
		t.Fatal(err)
	}
	// 重复 MessageID 应被去重跳过
	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "m3",
		ChatType:  im.TargetUser,
		ChatID:    "ou_1",
		SenderID:  "ou_1",
		Text:      "帮我发布首页",
	}); err != nil {
		t.Fatal(err)
	}
	if len(ast.asked) != 1 || len(drv.cards) != 1 || drv.cards[0].CallbackID != "act-uid-99" {
		t.Fatalf("期望调用 1 次 Ask 并下发 1 张确认卡，实际 asked=%d cards=%d", len(ast.asked), len(drv.cards))
	}

	// 5. 提取卡片中的短码并验证文本确认 + 卡片回调取消
	md := drv.cards[0].Markdown
	idx := strings.Index(md, "短码：`")
	if idx < 0 {
		t.Fatalf("卡片中未包含短码: %s", md)
	}
	shortCode := md[idx+len("短码：`") : idx+len("短码：`")+6]
	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "m4",
		ChatType:  im.TargetUser,
		ChatID:    "ou_1",
		SenderID:  "ou_1",
		Text:      "确认 " + shortCode,
	}); err != nil {
		t.Fatal(err)
	}
	if len(ast.confirmed) != 1 || ast.confirmed[0] != "act-uid-99" {
		t.Fatalf("文本短码确认未触发 ConfirmAction: %+v", ast.confirmed)
	}

	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventCardAction,
		MessageID: "m5",
		ChatType:  im.TargetUser,
		ChatID:    "ou_1",
		SenderID:  "ou_1",
		ActionID:  "cancel:act-uid-99",
	}); err != nil {
		t.Fatal(err)
	}
	if len(ast.cancelled) != 1 || ast.cancelled[0] != "act-uid-99" {
		t.Fatalf("卡片取消未触发 CancelAction: %+v", ast.cancelled)
	}

	// 6. 群聊只读隔离：未 @机器人 静默忽略；显式 @机器人 时仅只读、不发写确认卡，且 /new 切换会话 epoch
	askedBefore := len(ast.asked)
	sentBefore := len(drv.sent)
	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "m5b",
		ChatType:  im.TargetChat,
		ChatID:    "oc_old_room",
		SenderID:  "ou_1",
		Text:      "你好",
	}); err != nil {
		t.Fatal(err)
	}
	if len(ast.asked) != askedBefore || len(drv.sent) != sentBefore {
		t.Fatalf("普通群未 @机器人 应静默忽略，实际 asked=%d->%d sent=%d->%d", askedBefore, len(ast.asked), sentBefore, len(drv.sent))
	}

	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:     im.PlatformFeishu,
		Kind:         im.EventMessage,
		MessageID:    "m6",
		ChatType:     im.TargetChat,
		ChatID:       "oc_group",
		SenderID:     "ou_1",
		Text:         "@机器人 发布首页",
		MentionedBot: true,
	}); err != nil {
		t.Fatal(err)
	}
	if len(drv.cards) != 1 || !strings.Contains(ast.asked[1].input, "只读查询") {
		t.Fatalf("群聊不应下发写确认卡并应附加只读约束: cards=%d input=%q", len(drv.cards), ast.asked[1].input)
	}

	firstSession := ast.asked[0].sessionKey
	_ = svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "m7",
		ChatType:  im.TargetUser,
		ChatID:    "ou_1",
		SenderID:  "ou_1",
		Text:      "/new",
	})
	_ = svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "m8",
		ChatType:  im.TargetUser,
		ChatID:    "ou_1",
		SenderID:  "ou_1",
		Text:      "新会话提问",
	})
	if ast.asked[2].sessionKey == firstSession {
		t.Fatalf("/new 后会话 key 未切换: %s", firstSession)
	}
}

// TestReadOnlyBindingRejectsWriteDelegation 验证 AllowWrite=false 的绑定：
// 私聊也附加只读约束、不下发写确认卡，且卡片确认与文本确认都会被拒绝。
func TestReadOnlyBindingRejectsWriteDelegation(t *testing.T) {
	drv := &recordingDriver{}
	ast := &mockAssistant{
		pendingReply: []aicontract.ActionConfirmCardResp{{
			ActionID: "act-ro-1",
			Method:   "POST",
			Path:     "/api/v1/pages/p1/publish",
			Summary:  "发布首页",
		}},
	}
	svc := newServiceWithStores(newMemBotStore(), newMemReportStore(), &memLogStore{}, newMemBindingStore(), ServiceDeps{
		CipherSecret: "test-secret-32-bytes-key-material",
		Assistant:    ast,
		Admins:       stubAdmins{active: true},
		AdminStates:  stubAdmins{active: true},
		DriverFactory: func(_ im.DriverConfig) (im.Driver, error) {
			return drv, nil
		},
	})
	bot, err := svc.SaveBot(context.Background(), &imbotdto.BotFormReq{
		Name:      "只读测试机器人",
		Platform:  imbotenums.PlatformFeishu,
		AppID:     "cli_ro",
		AppSecret: "sec_ro",
		Status:    imbotenums.StatusEnabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	allowWrite := false
	if err := svc.DirectBindAdmin(context.Background(), 7, false, &imbotdto.DirectBindReq{
		BotID:          bot.ID,
		AdminUserID:    7,
		ExternalUserID: "ou_ro",
		ExternalName:   "只读用户",
		AllowWrite:     &allowWrite,
	}); err != nil {
		t.Fatalf("DirectBindAdmin(AllowWrite=false): %v", err)
	}

	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "ro-m1",
		ChatType:  im.TargetUser,
		ChatID:    "ou_ro",
		SenderID:  "ou_ro",
		Text:      "帮我发布首页",
	}); err != nil {
		t.Fatal(err)
	}
	if len(ast.asked) != 1 || !strings.Contains(ast.asked[0].input, "只读委托") {
		t.Fatalf("只读绑定私聊应附加只读委托提示，实际 %+v", ast.asked)
	}
	if len(drv.cards) != 0 {
		t.Fatalf("只读绑定不得下发写确认卡，实际 %d 张", len(drv.cards))
	}

	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventCardAction,
		MessageID: "ro-m2",
		ChatType:  im.TargetUser,
		ChatID:    "ou_ro",
		SenderID:  "ou_ro",
		ActionID:  "confirm:act-ro-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.handleInboundEvent(context.Background(), bot.ID, im.InboundEvent{
		Platform:  im.PlatformFeishu,
		Kind:      im.EventMessage,
		MessageID: "ro-m3",
		ChatType:  im.TargetUser,
		ChatID:    "ou_ro",
		SenderID:  "ou_ro",
		Text:      "确认 act-ro-1",
	}); err != nil {
		t.Fatal(err)
	}
	if len(ast.confirmed) != 0 {
		t.Fatalf("只读绑定不得执行 ConfirmAction，实际 %+v", ast.confirmed)
	}
	if len(drv.sent) < 2 || !strings.Contains(drv.sent[len(drv.sent)-1].Text, "只读委托") {
		t.Fatalf("应回复只读委托拒绝文案，实际 %+v", drv.sent)
	}
}
