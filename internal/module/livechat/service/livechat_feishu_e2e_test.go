package livechatservice

import (
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	imbotcontract "go_wp/internal/module/imbot/contract"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	"go_wp/pkg/clock"
	"go_wp/pkg/im"
	"go_wp/pkg/im/provider/feishu"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/realtime"
)

// feishuTestBridge 把 livechat 的 BridgePort 直接接到真实 pkg/im/provider/feishu 驱动上。
type feishuTestBridge struct {
	mu          sync.Mutex
	driver      im.Driver
	enableRooms bool
	bindings    []imbotcontract.AdminBindingResp
	inboxLog    map[string][]string // open_id or chat_id -> 收到的机器人消息
	onSent      func(targetID, msgID, text string)
}

func (b *feishuTestBridge) ListAdminBindings(context.Context) ([]imbotcontract.AdminBindingResp, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]imbotcontract.AdminBindingResp(nil), b.bindings...), nil
}

func (b *feishuTestBridge) FindBindingByExternal(_ context.Context, botID, externalUserID string) (*imbotcontract.AdminBindingResp, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, row := range b.bindings {
		if row.BotID == botID && row.ExternalUserID == externalUserID && row.Status == 1 {
			cp := row
			return &cp, nil
		}
	}
	return nil, nil
}

func (b *feishuTestBridge) SendDirectToAdmin(ctx context.Context, adminUserID uint64, text string) (string, string, string, error) {
	b.mu.Lock()
	var target *imbotcontract.AdminBindingResp
	for _, row := range b.bindings {
		if row.AdminUserID == adminUserID && row.Status == 1 {
			cp := row
			target = &cp
			break
		}
	}
	b.mu.Unlock()
	if target == nil {
		return "", "", "", io.EOF
	}
	msgID, err := b.SendDirectViaBinding(ctx, target.BotID, target.ExternalUserID, text)
	if err != nil {
		return "", "", "", err
	}
	return target.BotID, target.ExternalUserID, msgID, nil
}

func (b *feishuTestBridge) SendDirectViaBinding(ctx context.Context, _, externalUserID, text string) (string, error) {
	res, err := b.driver.Send(ctx, im.OutboundMessage{
		TargetType: im.TargetUser,
		TargetID:   externalUserID,
		Text:       text,
		Markdown:   text,
	})
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	if b.inboxLog == nil {
		b.inboxLog = make(map[string][]string)
	}
	b.inboxLog[externalUserID] = append(b.inboxLog[externalUserID], text)
	cb := b.onSent
	b.mu.Unlock()
	if cb != nil {
		cb(externalUserID, res.MessageID, text)
	}
	return res.MessageID, nil
}

func (b *feishuTestBridge) OpenDedicatedRoom(ctx context.Context, adminUserID uint64, name, description string) (string, string, string, bool, error) {
	if !b.enableRooms {
		return "", "", "", false, nil
	}
	rm, ok := b.driver.(im.RoomManager)
	if !ok {
		return "", "", "", false, nil
	}
	b.mu.Lock()
	var target *imbotcontract.AdminBindingResp
	for _, row := range b.bindings {
		if row.AdminUserID == adminUserID && row.Status == 1 {
			cp := row
			target = &cp
			break
		}
	}
	b.mu.Unlock()
	if target == nil {
		return "", "", "", false, nil
	}
	chatID, err := rm.CreateRoom(ctx, name, description, []string{target.ExternalUserID})
	if err != nil {
		return "", "", "", false, err
	}
	return target.BotID, target.ExternalUserID, chatID, true, nil
}

func (b *feishuTestBridge) SendToRoom(ctx context.Context, _, chatID, text string) (string, error) {
	res, err := b.driver.Send(ctx, im.OutboundMessage{
		TargetType: im.TargetChat,
		TargetID:   chatID,
		Text:       text,
		Markdown:   text,
	})
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	if b.inboxLog == nil {
		b.inboxLog = make(map[string][]string)
	}
	b.inboxLog[chatID] = append(b.inboxLog[chatID], text)
	cb := b.onSent
	b.mu.Unlock()
	if cb != nil {
		cb(chatID, res.MessageID, text)
	}
	return res.MessageID, nil
}

func (b *feishuTestBridge) CloseDedicatedRoom(ctx context.Context, _, chatID string) error {
	rm, ok := b.driver.(im.RoomManager)
	if !ok {
		return nil
	}
	return rm.DissolveRoom(ctx, chatID)
}

func encodeTestPBBP2EventFrame(seq uint64, evPayload []byte) []byte {
	var buf []byte
	appendVarint := func(field uint64, v uint64) {
		buf = binary.AppendUvarint(buf, (field<<3)|0)
		buf = binary.AppendUvarint(buf, v)
	}
	appendBytes := func(dst []byte, field uint64, val []byte) []byte {
		dst = binary.AppendUvarint(dst, (field<<3)|2)
		dst = binary.AppendUvarint(dst, uint64(len(val)))
		return append(dst, val...)
	}
	appendVarint(1, seq)
	appendVarint(2, seq)
	appendVarint(3, 12)
	appendVarint(4, 1) // frameMethodData
	var hb []byte
	hb = appendBytes(hb, 1, []byte("type"))
	hb = appendBytes(hb, 2, []byte("event"))
	buf = appendBytes(buf, 5, hb)
	buf = appendBytes(buf, 8, evPayload)
	return buf
}

func TestMultiAgentFeishuPBBP2RoutingAndMutualReply(t *testing.T) {
	var wsMu sync.Mutex
	var wsConn *websocket.Conn
	wsReady := make(chan struct{}, 1)
	wsDone := make(chan struct{})

	var apiMu sync.Mutex
	var feishuMsgSeq int
	deliveredToFeishu := make(map[string][]string) // open_id -> 收到的飞书文本列表
	ackCount := 0

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch {
		case r.URL.Path == "/callback/ws/endpoint":
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?service_id=12"
			raw, _ := json.Marshal(map[string]any{
				"code": 0,
				"data": map[string]any{
					"URL":          wsURL,
					"ClientConfig": map[string]int{"PingInterval": 120},
				},
			})
			_, _ = w.Write(raw)
		case r.URL.Path == "/ws":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			wsMu.Lock()
			wsConn = conn
			wsMu.Unlock()
			select {
			case wsReady <- struct{}{}:
			default:
			}
			// 读回驱动发来的 PBBP2 ACK 帧
			go func() {
				defer close(wsDone)
				for {
					_, _, rerr := conn.Read(r.Context())
					if rerr != nil {
						return
					}
					apiMu.Lock()
					ackCount++
					apiMu.Unlock()
				}
			}()
			<-r.Context().Done()
			_ = conn.Close(websocket.StatusNormalClosure, "done")
		case r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal":
			raw, _ := json.Marshal(map[string]any{
				"code":                0,
				"tenant_access_token": "t-lark-test",
				"expire":              7200,
			})
			_, _ = w.Write(raw)
		case strings.HasPrefix(r.URL.Path, "/open-apis/im/v1/messages"):
			rawBody, _ := io.ReadAll(r.Body)
			var reqPayload struct {
				ReceiveID string `json:"receive_id"`
				Content   string `json:"content"`
			}
			_ = json.Unmarshal(rawBody, &reqPayload)
			var contentObj struct {
				Text     string `json:"text"`
				Elements []struct {
					Content string `json:"content"`
				} `json:"elements"`
			}
			_ = json.Unmarshal([]byte(reqPayload.Content), &contentObj)
			extracted := contentObj.Text
			if extracted == "" && len(contentObj.Elements) > 0 {
				extracted = contentObj.Elements[0].Content
			}

			apiMu.Lock()
			feishuMsgSeq++
			msgID := "om_feishu_out_" + strconv.Itoa(feishuMsgSeq)
			deliveredToFeishu[reqPayload.ReceiveID] = append(deliveredToFeishu[reqPayload.ReceiveID], extracted)
			apiMu.Unlock()

			resp, _ := json.Marshal(map[string]any{
				"code": 0,
				"data": map[string]string{"message_id": msgID},
			})
			_, _ = w.Write(resp)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// 1. 构造真实飞书长连接驱动并建链
	drv, err := feishu.New(im.DriverConfig{
		Platform:   im.PlatformFeishu,
		AppID:      "cli_test_multi_sales",
		AppSecret:  "sec_test_multi_sales",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("feishu.New 失败: %v", err)
	}

	bridge := &feishuTestBridge{
		driver: drv,
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-feishu-1", BotName: "Klnea", BotPlatform: "feishu", ExternalUserID: "ou_sales_wang", ExternalName: "销售小王", AdminUserID: 101, AllowWrite: true, Status: 1},
			{ID: 2, BotID: "bot-feishu-1", BotName: "Klnea", BotPlatform: "feishu", ExternalUserID: "ou_sales_li", ExternalName: "销售小李", AdminUserID: 102, AllowWrite: true, Status: 1},
		},
	}

	admins := stubLcAdmins{
		names: map[uint64]string{101: "销售小王", 102: "销售小李"},
		roles: map[string][]uint64{"sales": {101, 102}},
	}
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	svc := newServiceWithStores(
		newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{
			ModuleSettings: &stubModuleSettings{},
			CookieSecret:   "e2e-feishu-secret",
			Projects:       stubLcProjects{id: testLivechatProjectID},
			AI:             &stubLcAI{},
			Admins:         admins,
			RoleMembers:    admins,
			IMBridge:       bridge,
			Hub:            hub,
		},
	)

	fakeClk := clock.NewFake(time.Date(2026, 12, 18, 22, 0, 0, 0, time.UTC))
	ctx, cancel := context.WithCancel(fakeClk.With(context.Background()))
	defer cancel()

	processedCh := make(chan string, 16)
	connErrCh := make(chan error, 1)
	go func() {
		connErrCh <- drv.Connect(ctx, func(evCtx context.Context, ev im.InboundEvent) error {
			handled, herr := svc.HandleIMInbound(evCtx, "bot-feishu-1", ev)
			if herr != nil {
				return herr
			}
			if handled {
				processedCh <- ev.SenderID + ":" + ev.Text
			}
			return nil
		})
	}()

	select {
	case <-wsReady:
	case cerr := <-connErrCh:
		t.Fatalf("飞书 PBBP2 握手提前失败: %v", cerr)
	case <-time.After(3 * time.Second):
		t.Fatal("等待飞书 PBBP2 长连接超时")
	}

	// 开启在线客服并设置 roleCode=sales
	_, err = svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:            testLivechatProjectID,
		Enabled:              true,
		HandoffEnabled:       true,
		RoleCode:             "sales",
		FirstReplyTimeoutSec: 300,
		MaxConcurrent:        5,
	})
	if err != nil {
		t.Fatalf("SaveSettings 失败: %v", err)
	}

	// 辅助函数：通过真实 PBBP2 协议向飞书长连接推送一条来自某个销售员工的回复消息
	var seq uint64
	sendFromFeishuUser := func(openID, msgID, text string) {
		seq++
		evPayload, _ := json.Marshal(map[string]any{
			"schema": "2.0",
			"header": map[string]string{
				"event_type":  "im.message.receive_v1",
				"create_time": "1797602400000",
			},
			"event": map[string]any{
				"sender": map[string]any{
					"sender_id": map[string]string{"open_id": openID},
				},
				"message": map[string]any{
					"message_id":   msgID,
					"chat_id":      "oc_" + openID,
					"chat_type":    "p2p",
					"message_type": "text",
					"content":      `{"text":"` + text + `"}`,
				},
			},
		})
		frameBytes := encodeTestPBBP2EventFrame(seq, evPayload)
		wsMu.Lock()
		c := wsConn
		wsMu.Unlock()
		if werr := c.Write(ctx, websocket.MessageBinary, frameBytes); werr != nil {
			t.Fatalf("写入 PBBP2 帧失败: %v", werr)
		}
		select {
		case got := <-processedCh:
			t.Logf("[飞书 PBBP2 入站] 已消费 -> %s", got)
		case <-time.After(3 * time.Second):
			t.Fatalf("等待飞书事件处理超时 (%s: %s)", openID, text)
		}
	}

	// 2. 访客-张三 & 访客-李四 几乎同时进线转人工 -> 分别派给 销售小王(ou_sales_wang) 与 销售小李(ou_sales_li)
	sA, _ := svc.OpenOrResumeSession(ctx, "vis-zhangsan", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-张三"})
	sB, _ := svc.OpenOrResumeSession(ctx, "vis-lisi", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-李四"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-zhangsan", sA.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "请转人工，我想问企业版套餐报价"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-lisi", sB.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "我要转人工，咨询商城多语言功能"})

	cA, _ := svc.convs.Get(ctx, testLivechatProjectID, sA.SessionID)
	cB, _ := svc.convs.Get(ctx, testLivechatProjectID, sB.SessionID)
	if cA.AssignedAdminID == cB.AssignedAdminID {
		t.Fatalf("两位并发访客应分配给两位不同销售，实际=%d", cA.AssignedAdminID)
	}
	t.Logf("[分派结果] 访客-张三(#%d) -> admin=%d; 访客-李四(#%d) -> admin=%d",
		cA.ShortCode, cA.AssignedAdminID, cB.ShortCode, cB.AssignedAdminID)

	openIDOf := func(adminID uint64) string {
		if adminID == 101 {
			return "ou_sales_wang"
		}
		return "ou_sales_li"
	}
	openA := openIDOf(cA.AssignedAdminID)
	openB := openIDOf(cB.AssignedAdminID)

	// 3. 两位销售分别在自己的飞书窗口里直接回复（互不干扰）
	sendFromFeishuUser(openA, "om_in_a1", "你好张三，企业版支持多语言独立站与可视化建站，我发一份报价给你。")
	sendFromFeishuUser(openB, "om_in_b1", "你好李四，商城原生支持中英日等多语种自动切换。")

	// 验证访客各自收到的客服回复精确隔离
	msgsA, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-zhangsan", sA.SessionID)
	msgsB, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-lisi", sB.SessionID)
	lastA := msgsA.Messages[len(msgsA.Messages)-1]
	lastB := msgsB.Messages[len(msgsB.Messages)-1]
	if lastA.SenderType != livechatenums.SenderAdmin || !strings.Contains(lastA.Content, "你好张三") {
		t.Fatalf("张三应收到负责销售的回复，实际=%+v", lastA)
	}
	if lastB.SenderType != livechatenums.SenderAdmin || !strings.Contains(lastB.Content, "你好李四") {
		t.Fatalf("李四应收到负责销售的回复，实际=%+v", lastB)
	}
	t.Logf("[双向互回] 张三收到 -> %q | 李四收到 -> %q", lastA.Content, lastB.Content)

	// 4. 两位访客继续各自追问 -> 精确投递给各自飞书账号（绝不交叉）
	_, _ = svc.VisitorSendMessage(ctx, "vis-zhangsan", sA.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "能开专票吗？"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-lisi", sB.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "货币汇率会自动换算吗？"})

	apiMu.Lock()
	listA := strings.Join(deliveredToFeishu[openA], "\n")
	listB := strings.Join(deliveredToFeishu[openB], "\n")
	apiMu.Unlock()
	if !strings.Contains(listA, "能开专票吗") || strings.Contains(listA, "货币汇率") {
		t.Fatalf("%s 消息路由出现串线或丢失: %s", openA, listA)
	}
	if !strings.Contains(listB, "货币汇率") || strings.Contains(listB, "能开专票吗") {
		t.Fatalf("%s 消息路由出现串线或丢失: %s", openB, listB)
	}
	t.Logf("[零串线验证] %s 只收到张三的「能开专票吗？」; %s 只收到李四的「货币汇率会自动换算吗？」", openA, openB)

	// 5. 第 3 位访客-王五 进来 -> 验证单人并发 2 客户时盲发防串线 & #短号 精准回复
	sC, _ := svc.OpenOrResumeSession(ctx, "vis-wangwu", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-王五"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-wangwu", sC.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "请转人工"})
	cC, _ := svc.convs.Get(ctx, testLivechatProjectID, sC.SessionID)
	openC := openIDOf(cC.AssignedAdminID)

	sendFromFeishuUser(openC, "om_in_blind", "请问哪位？这句盲发测试会不会回错人")
	apiMu.Lock()
	latestPrompt := deliveredToFeishu[openC][len(deliveredToFeishu[openC])-1]
	apiMu.Unlock()
	if !strings.Contains(latestPrompt, "防止回复串线") {
		t.Fatalf("并发多客户时盲发应被拦截提示防串线，实际=%s", latestPrompt)
	}
	sendFromFeishuUser(openC, "om_in_c1", "#"+strconv.Itoa(cC.ShortCode)+" 王五您好，收到您的咨询。")
	msgsC, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-wangwu", sC.SessionID)
	lastC := msgsC.Messages[len(msgsC.Messages)-1]
	if !strings.Contains(lastC.Content, "王五您好") {
		t.Fatalf("#短号 前缀精准回复未送达王五，实际=%+v", lastC)
	}
	t.Logf("[并发防串线验证] %s 盲发被拦截并提示，使用 #%d 精准回复王五成功", openC, cC.ShortCode)

	cancel()
	<-wsDone
	apiMu.Lock()
	if ackCount != 4 {
		t.Fatalf("PBBP2 ACK 数量异常: got=%d want=4", ackCount)
	}
	apiMu.Unlock()
}

func TestFeishuDedicatedRoomZeroCrosstalkLifecycle(t *testing.T) {
	var wsMu sync.Mutex
	var wsConn *websocket.Conn
	wsReady := make(chan struct{}, 1)
	wsDone := make(chan struct{})

	var apiMu sync.Mutex
	var roomSeq, msgSeq int
	createdRooms := make(map[string][]string) // chat_id -> member open_ids
	roomNames := make(map[string]string)      // chat_id -> name
	dissolvedRooms := make([]string, 0)       // 已解散 chat_id
	deliveredToFeishu := make(map[string][]string)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch {
		case r.URL.Path == "/callback/ws/endpoint":
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?service_id=12"
			raw, _ := json.Marshal(map[string]any{
				"code": 0,
				"data": map[string]any{"URL": wsURL, "ClientConfig": map[string]int{"PingInterval": 120}},
			})
			_, _ = w.Write(raw)
		case r.URL.Path == "/ws":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			wsMu.Lock()
			wsConn = conn
			wsMu.Unlock()
			select {
			case wsReady <- struct{}{}:
			default:
			}
			go func() {
				defer close(wsDone)
				for {
					if _, _, rerr := conn.Read(r.Context()); rerr != nil {
						return
					}
				}
			}()
			<-r.Context().Done()
			_ = conn.Close(websocket.StatusNormalClosure, "done")
		case r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal":
			raw, _ := json.Marshal(map[string]any{"code": 0, "tenant_access_token": "t-lark-room", "expire": 7200})
			_, _ = w.Write(raw)
		case r.Method == http.MethodPost && r.URL.Path == "/open-apis/im/v1/chats":
			rawBody, _ := io.ReadAll(r.Body)
			var req struct {
				Name       string   `json:"name"`
				UserIDList []string `json:"user_id_list"`
			}
			_ = json.Unmarshal(rawBody, &req)
			apiMu.Lock()
			roomSeq++
			chatID := "oc_room_" + strconv.Itoa(roomSeq)
			createdRooms[chatID] = append([]string(nil), req.UserIDList...)
			roomNames[chatID] = req.Name
			apiMu.Unlock()
			resp, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]string{"chat_id": chatID}})
			_, _ = w.Write(resp)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/open-apis/im/v1/chats/"):
			chatID := strings.TrimPrefix(r.URL.Path, "/open-apis/im/v1/chats/")
			apiMu.Lock()
			dissolvedRooms = append(dissolvedRooms, chatID)
			apiMu.Unlock()
			_, _ = w.Write([]byte(`{"code":0}`))
		case strings.HasPrefix(r.URL.Path, "/open-apis/im/v1/messages"):
			rawBody, _ := io.ReadAll(r.Body)
			var reqPayload struct {
				ReceiveID string `json:"receive_id"`
				Content   string `json:"content"`
			}
			_ = json.Unmarshal(rawBody, &reqPayload)
			var contentObj struct {
				Text     string `json:"text"`
				Elements []struct {
					Content string `json:"content"`
				} `json:"elements"`
			}
			_ = json.Unmarshal([]byte(reqPayload.Content), &contentObj)
			extracted := contentObj.Text
			if extracted == "" && len(contentObj.Elements) > 0 {
				extracted = contentObj.Elements[0].Content
			}
			apiMu.Lock()
			msgSeq++
			msgID := "om_room_out_" + strconv.Itoa(msgSeq)
			deliveredToFeishu[reqPayload.ReceiveID] = append(deliveredToFeishu[reqPayload.ReceiveID], extracted)
			apiMu.Unlock()
			resp, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]string{"message_id": msgID}})
			_, _ = w.Write(resp)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	drv, err := feishu.New(im.DriverConfig{
		Platform:   im.PlatformFeishu,
		AppID:      "cli_test_room",
		AppSecret:  "sec_test_room",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("feishu.New 失败: %v", err)
	}

	bridge := &feishuTestBridge{
		driver:      drv,
		enableRooms: true,
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-room-1", BotName: "Klnea", BotPlatform: "feishu", ExternalUserID: "ou_sales_wang", ExternalName: "销售小王", AdminUserID: 101, AllowWrite: true, Status: 1},
		},
	}
	admins := stubLcAdmins{
		names: map[uint64]string{101: "销售小王"},
		roles: map[string][]uint64{"sales": {101}},
	}
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	svc := newServiceWithStores(
		newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{
			ModuleSettings: &stubModuleSettings{},
			CookieSecret:   "e2e-room-secret",
			Projects:       stubLcProjects{id: testLivechatProjectID},
			AI:             &stubLcAI{},
			Admins:         admins,
			RoleMembers:    admins,
			IMBridge:       bridge,
			Hub:            hub,
		},
	)

	fakeClk := clock.NewFake(time.Date(2026, 12, 18, 22, 30, 0, 0, time.UTC))
	ctx, cancel := context.WithCancel(fakeClk.With(context.Background()))
	defer cancel()

	processedCh := make(chan string, 16)
	go func() {
		_ = drv.Connect(ctx, func(evCtx context.Context, ev im.InboundEvent) error {
			handled, herr := svc.HandleIMInbound(evCtx, "bot-room-1", ev)
			if herr != nil {
				return herr
			}
			if handled {
				processedCh <- ev.ChatID + ":" + ev.Text
			}
			return nil
		})
	}()

	select {
	case <-wsReady:
	case <-time.After(3 * time.Second):
		t.Fatal("等待飞书长连接超时")
	}

	_, err = svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:            testLivechatProjectID,
		Enabled:              true,
		HandoffEnabled:       true,
		RoleCode:             "sales",
		FirstReplyTimeoutSec: 300,
		MaxConcurrent:        5,
	})
	if err != nil {
		t.Fatalf("SaveSettings 失败: %v", err)
	}

	var seq uint64
	sendGroupEvent := func(chatID, msgID, text string) {
		seq++
		evPayload, _ := json.Marshal(map[string]any{
			"schema": "2.0",
			"header": map[string]string{"event_type": "im.message.receive_v1", "create_time": "1797602400000"},
			"event": map[string]any{
				"sender": map[string]any{"sender_type": "user", "sender_id": map[string]string{"open_id": "ou_sales_wang"}},
				"message": map[string]any{
					"message_id":   msgID,
					"chat_id":      chatID,
					"chat_type":    "group",
					"message_type": "text",
					"content":      `{"text":"` + text + `"}`,
				},
			},
		})
		frameBytes := encodeTestPBBP2EventFrame(seq, evPayload)
		wsMu.Lock()
		c := wsConn
		wsMu.Unlock()
		if werr := c.Write(ctx, websocket.MessageBinary, frameBytes); werr != nil {
			t.Fatalf("写入 PBBP2 帧失败: %v", werr)
		}
		select {
		case <-processedCh:
		case <-time.After(3 * time.Second):
			t.Fatalf("等待群事件处理超时: %s", text)
		}
	}

	sendDMEvent := func(msgID, text string) {
		seq++
		evPayload, _ := json.Marshal(map[string]any{
			"schema": "2.0",
			"header": map[string]string{"event_type": "im.message.receive_v1", "create_time": "1797602400000"},
			"event": map[string]any{
				"sender": map[string]any{"sender_type": "user", "sender_id": map[string]string{"open_id": "ou_sales_wang"}},
				"message": map[string]any{
					"message_id":   msgID,
					"chat_id":      "oc_dm_ou_sales_wang",
					"chat_type":    "p2p",
					"message_type": "text",
					"content":      `{"text":"` + text + `"}`,
				},
			},
		})
		frameBytes := encodeTestPBBP2EventFrame(seq, evPayload)
		wsMu.Lock()
		c := wsConn
		wsMu.Unlock()
		if werr := c.Write(ctx, websocket.MessageBinary, frameBytes); werr != nil {
			t.Fatalf("写入 DM PBBP2 帧失败: %v", werr)
		}
		select {
		case <-processedCh:
		case <-time.After(3 * time.Second):
			t.Fatalf("等待 DM 事件处理超时: %s", text)
		}
	}

	// 同一个销售同时接到两位客户 -> 先私聊派单询问确认（不提前建群）
	sA, _ := svc.OpenOrResumeSession(ctx, "vis-room-a", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-张三"})
	sB, _ := svc.OpenOrResumeSession(ctx, "vis-room-b", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-李四"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-room-a", sA.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "转人工，询价"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-room-b", sB.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "转人工，咨询售后"})

	cAPre, _ := svc.convs.Get(ctx, testLivechatProjectID, sA.SessionID)
	cBPre, _ := svc.convs.Get(ctx, testLivechatProjectID, sB.SessionID)
	apiMu.Lock()
	roomsBeforeClaim := roomSeq
	apiMu.Unlock()
	if roomsBeforeClaim != 0 || cAPre.IMChatID != "" || cBPre.IMChatID != "" {
		t.Fatalf("未确认接待前不应提前建群: roomSeq=%d cA=%q cB=%q", roomsBeforeClaim, cAPre.IMChatID, cBPre.IMChatID)
	}

	// 销售在机器人私聊分别发送 "#短号 接待" 确认后，才拉起 2 个独立专属群
	sendDMEvent("om_dm_claim_a", "#"+strconv.Itoa(cAPre.ShortCode)+" 接待")
	sendDMEvent("om_dm_claim_b", "#"+strconv.Itoa(cBPre.ShortCode)+" 接待")

	cA, _ := svc.convs.Get(ctx, testLivechatProjectID, sA.SessionID)
	cB, _ := svc.convs.Get(ctx, testLivechatProjectID, sB.SessionID)
	if cA.IMChatID == "" || cB.IMChatID == "" || cA.IMChatID == cB.IMChatID || cA.Status != livechatenums.StatusHumanHandoff {
		t.Fatalf("确认接待后应为两位客户分别建专属群并切为 human_handoff: cA=%q(%s) cB=%q(%s)", cA.IMChatID, cA.Status, cB.IMChatID, cB.Status)
	}
	apiMu.Lock()
	nameA := roomNames[cA.IMChatID]
	membersA := createdRooms[cA.IMChatID]
	apiMu.Unlock()
	if !strings.Contains(nameA, "访客-张三") || len(membersA) != 1 || membersA[0] != "ou_sales_wang" {
		t.Fatalf("专属群元数据异常: name=%q members=%v", nameA, membersA)
	}

	// 1) 在群 A 直接发纯文本（无 #短号）-> 只发给张三，不会串线给李四
	sendGroupEvent(cA.IMChatID, "om_room_1", "张三您好，企业版我直接报价给您。")
	msgsA, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-room-a", sA.SessionID)
	msgsB, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-room-b", sB.SessionID)
	if last := msgsA.Messages[len(msgsA.Messages)-1]; last.Content != "张三您好，企业版我直接报价给您。" {
		t.Fatalf("张三未收到群内直接回复: %+v", last)
	}
	for _, m := range msgsB.Messages {
		if strings.Contains(m.Content, "张三您好") {
			t.Fatalf("发生串线！李四收到了张三群的回复: %+v", m)
		}
	}

	// 2) `//` 内部备注（含 @ 机器人前缀）不得发给访客
	sendGroupEvent(cA.IMChatID, "om_room_2", "@_user_1 // 内部备注：报价给九折")
	msgsA2, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-room-a", sA.SessionID)
	if len(msgsA2.Messages) != len(msgsA.Messages) {
		t.Fatalf("// 内部备注不应发给访客: before=%d after=%d", len(msgsA.Messages), len(msgsA2.Messages))
	}

	// 3) 群 A 发送 /close -> 结束本轮会话，但保留专属群聊以便访客回访复用（不自动解散）
	origChatA := cA.IMChatID
	sendGroupEvent(origChatA, "om_room_3", "/close")
	cAClosed, _ := svc.convs.Get(ctx, testLivechatProjectID, sA.SessionID)
	if cAClosed.Status != livechatenums.StatusClosed || cAClosed.IMChatID != origChatA {
		t.Fatalf("/close 后应结束会话但保留 IMChatID: status=%s chat=%q want=%q", cAClosed.Status, cAClosed.IMChatID, origChatA)
	}
	apiMu.Lock()
	dissolvedBefore := len(dissolvedRooms)
	roomSeqAfterClose := roomSeq
	apiMu.Unlock()
	if dissolvedBefore != 0 {
		t.Fatalf("/close 不应自动解散专属群，实际解散=%d", dissolvedBefore)
	}

	// 4) 访客-张三 回访再次发起咨询并转人工 -> 私聊确认 #短号 接待后直接复用原群 origChatA，不另建新群
	fakeClk.Advance(2 * time.Second)
	sA2, _ := svc.OpenOrResumeSession(ctx, "vis-room-a", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-张三"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-room-a", sA2.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "转人工，再问下发货周期"})
	cA2Pre, _ := svc.convs.Get(ctx, testLivechatProjectID, sA2.SessionID)
	sendDMEvent("om_dm_revisit", "#"+strconv.Itoa(cA2Pre.ShortCode)+" 接待")
	cA2, _ := svc.convs.Get(ctx, testLivechatProjectID, sA2.SessionID)
	cAOldAfter, _ := svc.convs.Get(ctx, testLivechatProjectID, sA.SessionID)
	apiMu.Lock()
	roomSeqAfterRevisit := roomSeq
	apiMu.Unlock()
	if cA2.IMChatID != origChatA || roomSeqAfterRevisit != roomSeqAfterClose || cAOldAfter.IMChatID != "" {
		t.Fatalf("回头客应复用原群 %q 且不递增建群数: cA2=%q old=%q seq=%d->%d",
			origChatA, cA2.IMChatID, cAOldAfter.IMChatID, roomSeqAfterClose, roomSeqAfterRevisit)
	}

	// 5) 群内主动发送 /dissolve -> 才真正调用飞书解散群接口并清空 IMChatID
	sendGroupEvent(origChatA, "om_room_4", "/dissolve")
	cA2After, _ := svc.convs.Get(ctx, testLivechatProjectID, sA2.SessionID)
	apiMu.Lock()
	dissolvedCopy := append([]string(nil), dissolvedRooms...)
	apiMu.Unlock()
	if len(dissolvedCopy) != 1 || dissolvedCopy[0] != origChatA || cA2After.IMChatID != "" {
		t.Fatalf("/dissolve 后应主动解散专属群 %q 并清空 IMChatID，实际 dissolved=%v chat=%q", origChatA, dissolvedCopy, cA2After.IMChatID)
	}

	cancel()
	<-wsDone
}

func TestFeishuDedicatedRoomPoolClaimBackAndExclusivity(t *testing.T) {
	var wsMu sync.Mutex
	var wsConn *websocket.Conn
	wsReady := make(chan struct{}, 1)
	wsDone := make(chan struct{})

	var apiMu sync.Mutex
	var roomSeq, msgSeq int
	dissolvedRooms := make([]string, 0)
	deliveredToFeishu := make(map[string][]string)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch {
		case r.URL.Path == "/callback/ws/endpoint":
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?service_id=12"
			raw, _ := json.Marshal(map[string]any{
				"code": 0,
				"data": map[string]any{"URL": wsURL, "ClientConfig": map[string]int{"PingInterval": 120}},
			})
			_, _ = w.Write(raw)
		case r.URL.Path == "/ws":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			wsMu.Lock()
			wsConn = conn
			wsMu.Unlock()
			select {
			case wsReady <- struct{}{}:
			default:
			}
			go func() {
				defer close(wsDone)
				for {
					if _, _, rerr := conn.Read(r.Context()); rerr != nil {
						return
					}
				}
			}()
			<-r.Context().Done()
			_ = conn.Close(websocket.StatusNormalClosure, "done")
		case r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal":
			raw, _ := json.Marshal(map[string]any{"code": 0, "tenant_access_token": "t-lark-pool", "expire": 7200})
			_, _ = w.Write(raw)
		case r.URL.Path == "/open-apis/bot/v3/info":
			_, _ = w.Write([]byte(`{"code":0,"bot":{"open_id":"ou_bot"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/open-apis/im/v1/chats":
			apiMu.Lock()
			roomSeq++
			chatID := "oc_pool_" + strconv.Itoa(roomSeq)
			apiMu.Unlock()
			resp, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]string{"chat_id": chatID}})
			_, _ = w.Write(resp)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/open-apis/im/v1/chats/"):
			chatID := strings.TrimPrefix(r.URL.Path, "/open-apis/im/v1/chats/")
			apiMu.Lock()
			dissolvedRooms = append(dissolvedRooms, chatID)
			apiMu.Unlock()
			_, _ = w.Write([]byte(`{"code":0}`))
		case strings.HasPrefix(r.URL.Path, "/open-apis/im/v1/messages"):
			rawBody, _ := io.ReadAll(r.Body)
			var reqPayload struct {
				ReceiveID string `json:"receive_id"`
				Content   string `json:"content"`
			}
			_ = json.Unmarshal(rawBody, &reqPayload)
			var contentObj struct {
				Text     string `json:"text"`
				Elements []struct {
					Content string `json:"content"`
				} `json:"elements"`
			}
			_ = json.Unmarshal([]byte(reqPayload.Content), &contentObj)
			extracted := contentObj.Text
			if extracted == "" && len(contentObj.Elements) > 0 {
				extracted = contentObj.Elements[0].Content
			}
			apiMu.Lock()
			msgSeq++
			msgID := "om_pool_out_" + strconv.Itoa(msgSeq)
			deliveredToFeishu[reqPayload.ReceiveID] = append(deliveredToFeishu[reqPayload.ReceiveID], extracted)
			apiMu.Unlock()
			resp, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]string{"message_id": msgID}})
			_, _ = w.Write(resp)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	drv, err := feishu.New(im.DriverConfig{
		Platform:   im.PlatformFeishu,
		AppID:      "cli_test_pool",
		AppSecret:  "sec_test_pool",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("feishu.New 失败: %v", err)
	}

	bridge := &feishuTestBridge{
		driver:      drv,
		enableRooms: true,
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-pool-1", BotName: "Klnea", BotPlatform: "feishu", ExternalUserID: "ou_sales_wang", ExternalName: "销售小王", AdminUserID: 101, AllowWrite: true, Status: 1},
			{ID: 2, BotID: "bot-pool-1", BotName: "Klnea", BotPlatform: "feishu", ExternalUserID: "ou_sales_li", ExternalName: "销售小李", AdminUserID: 102, AllowWrite: true, Status: 1},
		},
	}
	admins := stubLcAdmins{
		names: map[uint64]string{101: "销售小王", 102: "销售小李"},
		roles: map[string][]uint64{"sales": {101, 102}},
	}
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	svc := newServiceWithStores(
		newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{
			ModuleSettings: &stubModuleSettings{},
			CookieSecret:   "e2e-pool-secret",
			Projects:       stubLcProjects{id: testLivechatProjectID},
			AI:             &stubLcAI{},
			Admins:         admins,
			RoleMembers:    admins,
			IMBridge:       bridge,
			Hub:            hub,
		},
	)

	fakeClk := clock.NewFake(time.Date(2026, 12, 18, 23, 0, 0, 0, time.UTC))
	ctx, cancel := context.WithCancel(fakeClk.With(context.Background()))
	defer cancel()

	processedCh := make(chan string, 16)
	go func() {
		_ = drv.Connect(ctx, func(evCtx context.Context, ev im.InboundEvent) error {
			handled, herr := svc.HandleIMInbound(evCtx, "bot-pool-1", ev)
			if herr != nil {
				return herr
			}
			if handled {
				processedCh <- ev.ChatID + ":" + ev.Text
			}
			return nil
		})
	}()

	select {
	case <-wsReady:
	case <-time.After(3 * time.Second):
		t.Fatal("等待飞书长连接超时")
	}

	_, err = svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:              testLivechatProjectID,
		Enabled:                true,
		HandoffEnabled:         true,
		RoleCode:               "sales",
		FirstReplyTimeoutSec:   60,
		MaxConcurrent:          5,
		MaxConsecutiveTimeouts: 3,
	})
	if err != nil {
		t.Fatalf("SaveSettings 失败: %v", err)
	}

	var seq uint64
	sendGroupEvent := func(openID, chatID, msgID, text string) {
		seq++
		evPayload, _ := json.Marshal(map[string]any{
			"schema": "2.0",
			"header": map[string]string{"event_type": "im.message.receive_v1", "create_time": "1797602400000"},
			"event": map[string]any{
				"sender": map[string]any{"sender_type": "user", "sender_id": map[string]string{"open_id": openID}},
				"message": map[string]any{
					"message_id":   msgID,
					"chat_id":      chatID,
					"chat_type":    "group",
					"message_type": "text",
					"content":      `{"text":"` + text + `"}`,
				},
			},
		})
		frameBytes := encodeTestPBBP2EventFrame(seq, evPayload)
		wsMu.Lock()
		c := wsConn
		wsMu.Unlock()
		if werr := c.Write(ctx, websocket.MessageBinary, frameBytes); werr != nil {
			t.Fatalf("写入 PBBP2 帧失败: %v", werr)
		}
		select {
		case <-processedCh:
		case <-time.After(3 * time.Second):
			t.Fatalf("等待群事件处理超时: %s", text)
		}
	}

	openIDOf := func(adminID uint64) string {
		if adminID == 101 {
			return "ou_sales_wang"
		}
		return "ou_sales_li"
	}

	sendDMEvent := func(openID, msgID, text string) {
		seq++
		evPayload, _ := json.Marshal(map[string]any{
			"schema": "2.0",
			"header": map[string]string{"event_type": "im.message.receive_v1", "create_time": "1797602400000"},
			"event": map[string]any{
				"sender": map[string]any{"sender_type": "user", "sender_id": map[string]string{"open_id": openID}},
				"message": map[string]any{
					"message_id":   msgID,
					"chat_id":      "oc_" + openID,
					"chat_type":    "p2p",
					"message_type": "text",
					"content":      `{"text":"` + text + `"}`,
				},
			},
		})
		frameBytes := encodeTestPBBP2EventFrame(seq, evPayload)
		wsMu.Lock()
		c := wsConn
		wsMu.Unlock()
		if werr := c.Write(ctx, websocket.MessageBinary, frameBytes); werr != nil {
			t.Fatalf("写入 DM PBBP2 帧失败: %v", werr)
		}
		select {
		case <-processedCh:
		case <-time.After(3 * time.Second):
			t.Fatalf("等待 DM 事件处理超时: %s", text)
		}
	}

	// 1. 访客转人工先私聊分配给 A（未确认不建群）
	s1, _ := svc.OpenOrResumeSession(ctx, "vis-pool-1", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-陈总"})
	_, _ = svc.VisitorSendMessage(ctx, "vis-pool-1", s1.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "转人工，询价"})
	c1, _ := svc.convs.Get(ctx, testLivechatProjectID, s1.SessionID)
	adminA := c1.AssignedAdminID
	apiMu.Lock()
	r1 := roomSeq
	apiMu.Unlock()
	if r1 != 0 || c1.IMChatID != "" {
		t.Fatalf("派单阶段未确认不应建群: roomSeq=%d chat=%q", r1, c1.IMChatID)
	}

	// 2. 推进 65 秒触发超时重派给 B（仍仅私聊通知，不建垃圾群；A 私聊收到可抢回提示）
	fakeClk.Advance(65 * time.Second)
	if err := svc.ProcessTimeouts(ctx); err != nil {
		t.Fatalf("ProcessTimeouts 失败: %v", err)
	}
	c2, _ := svc.convs.Get(ctx, testLivechatProjectID, s1.SessionID)
	adminB := c2.AssignedAdminID
	apiMu.Lock()
	r2 := roomSeq
	dmALogs := strings.Join(deliveredToFeishu[openIDOf(adminA)], "\n")
	apiMu.Unlock()
	if adminB == adminA || r2 != 0 {
		t.Fatalf("超时重派阶段仅轮询私聊不得提前建群: A=%d B=%d roomSeq=%d", adminA, adminB, r2)
	}
	if !strings.Contains(dmALogs, "接手") {
		t.Fatalf("A 私聊应收到对方认领前仍可接手提示，实际=%s", dmALogs)
	}

	// 3. 在 B 尚未认领前，A 在私聊发送 "#短号 接待" -> 原子抢单并拉起 1 个专属群 oc_pool_1
	sendDMEvent(openIDOf(adminA), "om_pool_claim_a", "#"+strconv.Itoa(c2.ShortCode)+" 接待")
	c3, _ := svc.convs.Get(ctx, testLivechatProjectID, s1.SessionID)
	chatA := c3.IMChatID
	apiMu.Lock()
	r3 := roomSeq
	apiMu.Unlock()
	if c3.AssignedAdminID != adminA || c3.Status != livechatenums.StatusHumanHandoff || chatA == "" || r3 != 1 {
		t.Fatalf("A 确认接待后应原子抢单并只建 1 个群: admin=%d(want %d) status=%s chat=%q roomSeq=%d",
			c3.AssignedAdminID, adminA, c3.Status, chatA, r3)
	}

	// 4. 随后 B 在私聊发 "#短号 接待" -> 拦截提示已被 A 抢先接手，且不为 B 建群（roomSeq 仍为 1）
	sendDMEvent(openIDOf(adminB), "om_pool_late_b", "#"+strconv.Itoa(c2.ShortCode)+" 接待")
	apiMu.Lock()
	r4 := roomSeq
	dmBLogs := strings.Join(deliveredToFeishu[openIDOf(adminB)], "\n")
	apiMu.Unlock()
	if r4 != 1 || !strings.Contains(dmBLogs, "抢先接手") {
		t.Fatalf("B 晚到确认不应建群并应提示已被抢先接手: roomSeq=%d dmB=%s", r4, dmBLogs)
	}

	// 5. A 在专属群 chatA 直接发言送达访客，随后发 /dissolve 主动解散
	sendGroupEvent(openIDOf(adminA), chatA, "om_pool_reply_a", "陈总您好，已为您建立专属群，请随时沟通！")
	msgs, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-pool-1", s1.SessionID)
	if last := msgs.Messages[len(msgs.Messages)-1]; !strings.Contains(last.Content, "已为您建立专属群") {
		t.Fatalf("访客应收到 A 在专属群内的回复，实际=%+v", last)
	}
	sendGroupEvent(openIDOf(adminA), chatA, "om_pool_dis_a", "/dissolve")
	c4, _ := svc.convs.Get(ctx, testLivechatProjectID, s1.SessionID)
	apiMu.Lock()
	dissolvedCopy := append([]string(nil), dissolvedRooms...)
	apiMu.Unlock()
	if len(dissolvedCopy) != 1 || dissolvedCopy[0] != chatA || c4.IMChatID != "" {
		t.Fatalf("/dissolve 后应主动解散群 %q: dissolved=%v chat=%q", chatA, dissolvedCopy, c4.IMChatID)
	}

	cancel()
	<-wsDone
}
