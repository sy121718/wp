package livechatservice

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	imbotcontract "go_wp/internal/module/imbot/contract"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	"go_wp/pkg/clock"
	"go_wp/pkg/facing"
	"go_wp/pkg/im"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/realtime"
)

func TestWave5C_PublishConvEventNoDoubleEncode(t *testing.T) {
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	convID := uuid.NewString()
	sub, err := hub.Subscribe(context.Background(), realtime.Scope{ProjectID: testLivechatProjectID, UserID: "v1"}, "livechat-conv-"+convID)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()

	svc := newServiceWithStores(
		newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{ModuleSettings: &stubModuleSettings{}, Projects: stubLcProjects{id: testLivechatProjectID}, Hub: hub},
	)
	svc.publishConvEvent(context.Background(), testLivechatProjectID, convID, "message", map[string]any{"content": "你好"})

	select {
	case frame := <-sub.C():
		var obj map[string]any
		if err := json.Unmarshal(frame.Data, &obj); err != nil {
			t.Fatalf("BUG-182 SSE 载荷必须是 JSON 对象而非双重编码字符串，raw=%q err=%v", string(frame.Data), err)
		}
		if obj["content"] != "你好" {
			t.Fatalf("BUG-182 载荷内容不符: %+v", obj)
		}
	case <-time.After(time.Second):
		t.Fatal("未收到 SSE 事件")
	}
}

func TestWave5C_VisitorHandoffIdempotentAndBudgetZeroAndValidation(t *testing.T) {
	ctx := context.Background()
	svc := newServiceWithStores(
		newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{ModuleSettings: &stubModuleSettings{}, Projects: stubLcProjects{id: testLivechatProjectID}},
	)
	// BUG-477: DailyAIBudget=0 必须保留为 0（不限制），不得被覆盖回 200000
	saved, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:      testLivechatProjectID,
		Enabled:        true,
		HandoffEnabled: true,
		DailyAIBudget:  0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.DailyAIBudget != 0 {
		t.Fatalf("BUG-477 DailyAIBudget=0 应保留，实际=%d", saved.DailyAIBudget)
	}

	// BUG-398: 超长设置文本与非法 UUID 返回 400
	_, err = svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:   testLivechatProjectID,
		WidgetTitle: strings.Repeat("a", 81),
	})
	if status, ok := facing.StatusOf(err); !ok || status != http.StatusBadRequest {
		t.Fatalf("BUG-398 超长 WidgetTitle 应返回 400，实际=%v", err)
	}
	_, err = svc.GetConversationDetail(ctx, testLivechatProjectID, "not-a-uuid")
	if status, ok := facing.StatusOf(err); !ok || status != http.StatusBadRequest {
		t.Fatalf("BUG-398 非法会话 UUID 应返回 400，实际=%v", err)
	}

	// BUG-397: human_handoff / pending_agent 状态下重复转人工不得踢掉客服打回 AI
	sess, err := svc.OpenOrResumeSession(ctx, "vis-lock", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.AdminTakeover(ctx, 10, &livechatdto.ConvActionReq{ProjectID: testLivechatProjectID, ConversationID: sess.SessionID})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := svc.VisitorRequestHandoff(ctx, testLivechatProjectID, "vis-lock", sess.SessionID)
	if err != nil || resp.Status != livechatenums.StatusHumanHandoff {
		t.Fatalf("BUG-397 真人服务中重复转人工应保持 human_handoff，实际 status=%v err=%v", resp, err)
	}
	c, _ := svc.convs.Get(ctx, testLivechatProjectID, sess.SessionID)
	if c.Status != livechatenums.StatusHumanHandoff || c.AssignedAdminID != 10 {
		t.Fatalf("BUG-397 不得清除负责客服: %+v", c)
	}
}

func TestWave5C_IMInboundReadOnlyAndPermAndCrossAgentDenied(t *testing.T) {
	ctx := context.Background()
	bridge := &stubIMBridge{
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-fs", ExternalUserID: "u-ro", AdminUserID: 10, AllowWrite: false, Status: 1},
			{ID: 2, BotID: "bot-fs", ExternalUserID: "u-10", AdminUserID: 10, AllowWrite: true, Status: 1},
			{ID: 3, BotID: "bot-fs", ExternalUserID: "u-20", AdminUserID: 20, AllowWrite: true, Status: 1},
		},
	}
	svc := newServiceWithStores(
		newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{
			ModuleSettings: &stubModuleSettings{},
			Projects:       stubLcProjects{id: testLivechatProjectID},
			IMBridge:       bridge,
			PermCheck: func(_ context.Context, adminID uint64, perm string) bool {
				return adminID == 10 && (perm == "livechat:close" || perm == "livechat:release")
			},
		},
	)
	if _, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{ProjectID: testLivechatProjectID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	sess, _ := svc.OpenOrResumeSession(ctx, "vis-sec", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	_, _ = svc.AdminTakeover(ctx, 20, &livechatdto.ConvActionReq{ProjectID: testLivechatProjectID, ConversationID: sess.SessionID})
	c, _ := svc.convs.Get(ctx, testLivechatProjectID, sess.SessionID)

	// 只读绑定不能 /offline
	handled, err := svc.HandleIMInbound(ctx, "bot-fs", im.InboundEvent{ChatType: im.TargetUser, SenderID: "u-ro", Text: "/offline"})
	if err != nil || !handled {
		t.Fatalf("只读指令应被拦截处理: handled=%v err=%v", handled, err)
	}
	ag, _ := svc.agents.Get(ctx, 10)
	if ag != nil && ag.Presence == livechatenums.PresenceOffline {
		t.Fatal("BUG-184 只读绑定不得修改坐席在线状态")
	}

	// 可写绑定 10 无权跨坐席 /close 属于 20 的会话
	_, _ = svc.HandleIMInbound(ctx, "bot-fs", im.InboundEvent{ChatType: im.TargetUser, SenderID: "u-10", Text: "/close #" + strconvItoa(c.ShortCode)})
	cAfter, _ := svc.convs.Get(ctx, testLivechatProjectID, sess.SessionID)
	if cAfter.Status != livechatenums.StatusHumanHandoff {
		t.Fatalf("BUG-184 不得跨坐席强行结束他人会话，实际=%s", cAfter.Status)
	}
}

func TestWave5C_AdminTakeoverResetsOldIMRoute(t *testing.T) {
	ctx := context.Background()
	convs := newMemConvStore()
	svc := newServiceWithStores(
		newMemAgentStore(), convs, newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{ModuleSettings: &stubModuleSettings{}, Projects: stubLcProjects{id: testLivechatProjectID}},
	)
	if _, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{ProjectID: testLivechatProjectID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	sess, _ := svc.OpenOrResumeSession(ctx, "vis-rt", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	convs.mu.Lock()
	convs.rows[sess.SessionID].AssignedAdminID = 10
	convs.rows[sess.SessionID].IMBotID = "bot-old"
	convs.rows[sess.SessionID].IMExternalUserID = "ou-old"
	convs.rows[sess.SessionID].IMChatID = "oc-old"
	convs.mu.Unlock()

	_, err := svc.AdminTakeover(ctx, 20, &livechatdto.ConvActionReq{ProjectID: testLivechatProjectID, ConversationID: sess.SessionID})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := convs.Get(ctx, testLivechatProjectID, sess.SessionID)
	if c.IMBotID != "" || c.IMExternalUserID != "" || c.IMChatID != "" {
		t.Fatalf("BUG-187 接管变更负责客服时必须重置旧 IM 路由，实际=%+v", c)
	}
}

type failingBindRoomStore struct {
	*memConvStore
	fail error
}

func (s *failingBindRoomStore) BindRoomTx(_ context.Context, _ *gorm.DB, _, _, _, _, _ string, _ time.Time) error {
	return s.fail
}

func TestWave5C_ClaimAndOpenRoomSurfacesWriteErrorAndMatchesBotUser(t *testing.T) {
	ctx := context.Background()
	baseConvs := newMemConvStore()
	bridge := &stubIMBridge{
		roomSupported: true,
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-room", ExternalUserID: "ou-room-user", AdminUserID: 10, AllowWrite: true, Status: 1},
		},
	}
	svc := newServiceWithStores(
		newMemAgentStore(), &failingBindRoomStore{memConvStore: baseConvs, fail: errors.New("room persist failed")}, newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{ModuleSettings: &stubModuleSettings{}, Projects: stubLcProjects{id: testLivechatProjectID}, IMBridge: bridge},
	)
	if _, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{ProjectID: testLivechatProjectID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	sess, _ := svc.OpenOrResumeSession(ctx, "vis-err", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	c, _ := baseConvs.Get(ctx, testLivechatProjectID, sess.SessionID)

	err := svc.claimAndOpenRoomFromDM(ctx, "bot-dm", "ou-dm-user", 10, c, "")
	if err == nil || !strings.Contains(err.Error(), "room persist failed") {
		t.Fatalf("BUG-399 建群写库失败不得被吞掉，实际=%v", err)
	}
}

func TestWave5C_ProcessTimeoutsOnlyCountsOnceConcurrently(t *testing.T) {
	fakeClk := clock.NewFake(time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC))
	ctx := fakeClk.With(context.Background())
	bridge := &stubIMBridge{
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-fs", ExternalUserID: "u-10", AdminUserID: 10, AllowWrite: true, Status: 1},
		},
	}
	agents := newMemAgentStore()
	svc := newServiceWithStores(
		agents, newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{ModuleSettings: &stubModuleSettings{}, Projects: stubLcProjects{id: testLivechatProjectID}, IMBridge: bridge},
	)
	if _, err := svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID: testLivechatProjectID, Enabled: true, HandoffEnabled: true,
		FirstReplyTimeoutSec: 10, MaxConsecutiveTimeouts: 5,
	}); err != nil {
		t.Fatal(err)
	}
	sess, _ := svc.OpenOrResumeSession(ctx, "vis-to", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	_, _ = svc.VisitorRequestHandoff(ctx, testLivechatProjectID, "vis-to", sess.SessionID)
	fakeClk.Advance(20 * time.Second)

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = svc.ProcessTimeouts(ctx)
		}()
	}
	wg.Wait()

	ag, _ := agents.Get(ctx, 10)
	if ag == nil || ag.ConsecutiveTimeouts != 1 {
		t.Fatalf("BUG-427 并发 ProcessTimeouts 应仅累计 1 次超时，实际=%+v", ag)
	}
}
