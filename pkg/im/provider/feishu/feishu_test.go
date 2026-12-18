package feishu

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"go_wp/pkg/im/provider"
	json "go_wp/pkg/jsonx"
)

func TestPBBP2RoundTrip(t *testing.T) {
	in := pbbp2Frame{
		SeqID:           42,
		LogID:           99,
		Service:         7,
		Method:          frameMethodData,
		Headers:         []pbbp2Header{{Key: "type", Value: "event"}, {Key: "message_id", Value: "m1"}},
		PayloadEncoding: "json",
		PayloadType:     "application/json",
		Payload:         []byte(`{"ok":true}`),
		LogIDNew:        "log-42",
	}
	out, err := unmarshalPBBP2Frame(in.marshal())
	if err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if out.SeqID != in.SeqID || out.LogID != in.LogID || out.Service != in.Service || out.Method != in.Method {
		t.Fatalf("头部字段不一致: got %+v want %+v", out, in)
	}
	if out.headerValue("type") != "event" || string(out.Payload) != `{"ok":true}` || out.LogIDNew != "log-42" {
		t.Fatalf("负载或扩展字段不一致: %+v", out)
	}
}

func TestFeishuWSAndSend(t *testing.T) {
	var mu sync.Mutex
	var sentPaths []string

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/callback/ws/endpoint":
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?service_id=12"
			writeTestJSON(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"URL":          wsURL,
					"ClientConfig": map[string]int{"PingInterval": 120},
				},
			})
		case "/ws":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close(websocket.StatusNormalClosure, "done") }()

			evPayload, _ := json.Marshal(map[string]any{
				"schema": "2.0",
				"header": map[string]string{
					"event_type":  "im.message.receive_v1",
					"create_time": "1730000000000",
				},
				"event": map[string]any{
					"sender": map[string]any{
						"sender_id": map[string]string{"open_id": "ou_123"},
					},
					"message": map[string]any{
						"message_id":   "om_1",
						"root_id":      "om_root",
						"parent_id":    "om_parent",
						"chat_id":      "oc_1",
						"chat_type":    "p2p",
						"message_type": "text",
						"content":      `{"text":"查一下昨天订单"}`,
					},
				},
			})
			frame := pbbp2Frame{
				SeqID:   1,
				LogID:   1,
				Service: 12,
				Method:  frameMethodData,
				Headers: []pbbp2Header{{Key: "type", Value: "event"}},
				Payload: evPayload,
			}
			_ = conn.Write(r.Context(), websocket.MessageBinary, frame.marshal())

			// 读回 ACK
			_, ackBytes, err := conn.Read(r.Context())
			if err == nil {
				if ack, uerr := unmarshalPBBP2Frame(ackBytes); uerr != nil || string(ack.Payload) != `{"code":200}` {
					t.Errorf("ACK 帧异常: err=%v ack=%+v", uerr, ack)
				}
			}
			<-r.Context().Done()
		case "/open-apis/auth/v3/tenant_access_token/internal":
			writeTestJSON(w, map[string]any{
				"code":                0,
				"tenant_access_token": "t-abc",
				"expire":              7200,
			})
		case "/open-apis/bot/v3/info":
			writeTestJSON(w, map[string]any{
				"code": 0,
				"bot":  map[string]string{"open_id": "ou_bot"},
			})
		default:
			mu.Lock()
			sentPaths = append(sentPaths, r.URL.RequestURI())
			mu.Unlock()
			writeTestJSON(w, map[string]any{
				"code": 0,
				"data": map[string]string{"message_id": "om_sent_1"},
			})
		}
	}))
	defer srv.Close()

	drv, err := New(provider.DriverConfig{
		Platform:   provider.PlatformFeishu,
		AppID:      "cli_a",
		AppSecret:  "sec_a",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gotEv := make(chan provider.InboundEvent, 1)
	go func() {
		_ = drv.Connect(ctx, func(_ context.Context, ev provider.InboundEvent) error {
			gotEv <- ev
			return nil
		})
	}()

	select {
	case ev := <-gotEv:
		if ev.SenderID != "ou_123" || ev.Text != "查一下昨天订单" || ev.ThreadRootID != "om_root" {
			t.Fatalf("入站事件解析不符: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待飞书 WS 入站超时")
	}

	res, err := drv.Send(ctx, provider.OutboundMessage{
		TargetType: provider.TargetUser,
		TargetID:   "ou_123",
		Title:      "日报",
		Markdown:   "订单 10 单",
	})
	if err != nil || res.MessageID != "om_sent_1" {
		t.Fatalf("Send 失败: res=%+v err=%v", res, err)
	}
	if _, err := drv.SendCard(ctx, provider.CardMessage{
		TargetType: provider.TargetChat,
		TargetID:   "oc_1",
		Title:      "确认",
		Markdown:   "确认发布",
		Buttons:    []provider.CardActionButton{{ID: "ok", Label: "确认", Style: "primary"}},
	}); err != nil {
		t.Fatalf("SendCard 失败: %v", err)
	}

	cancel()
	mu.Lock()
	defer mu.Unlock()
	if len(sentPaths) != 2 {
		t.Fatalf("期望调用 2 次发送接口，实际 %v", sentPaths)
	}
}

func TestFeishuRoomCapabilitiesAndDirectory(t *testing.T) {
	var deletedPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal":
			writeTestJSON(w, map[string]any{"code": 0, "tenant_access_token": "t-cap", "expire": 7200})
		case r.URL.Path == "/open-apis/im/v1/chats" && r.Method == http.MethodPost:
			writeTestJSON(w, map[string]any{"code": 0, "data": map[string]string{"chat_id": "oc_room_101"}})
		case r.URL.Path == "/open-apis/im/v1/chats/oc_room_101" && r.Method == http.MethodDelete:
			deletedPath = r.URL.Path
			writeTestJSON(w, map[string]any{"code": 0, "data": map[string]any{}})
		case r.URL.Path == "/open-apis/application/v6/applications/cli_1":
			writeTestJSON(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"app": map[string]any{
						"app_name": "Klnea",
						"scopes": []map[string]string{
							{"scope": "im:message"},
							{"scope": "im:message:send_as_bot"},
							{"scope": "im:message.p2p_msg:readonly"},
							{"scope": "im:chat:create"},
							{"scope": "im:chat:delete"},
							{"scope": "im:message.group_msg"},
							{"scope": "contact:contact.base:readonly"},
						},
					},
				},
			})
		case r.URL.Path == "/open-apis/contact/v3/scopes":
			writeTestJSON(w, map[string]any{"code": 0, "data": map[string]any{"user_ids": []string{"ou_1", "ou_2"}}})
		case r.URL.Path == "/open-apis/contact/v3/users/find_by_department":
			writeTestJSON(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"items": []map[string]any{
						{"open_id": "ou_1", "user_id": "u1", "name": "宋洋", "status": map[string]bool{"is_activated": true}},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	drv, err := New(provider.DriverConfig{
		Platform: provider.PlatformFeishu, AppID: "cli_1", AppSecret: "sec_1", BaseURL: srv.URL, HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	chatID, err := drv.CreateRoom(context.Background(), "客户 | 张三 (#101)", "desc", []string{"ou_1"})
	if err != nil || chatID != "oc_room_101" {
		t.Fatalf("CreateRoom 失败: chatID=%q err=%v", chatID, err)
	}
	if err := drv.DissolveRoom(context.Background(), chatID); err != nil || deletedPath != "/open-apis/im/v1/chats/oc_room_101" {
		t.Fatalf("DissolveRoom 失败: path=%q err=%v", deletedPath, err)
	}
	rep, err := drv.InspectCapabilities(context.Background())
	if err != nil || rep.AppName != "Klnea" || rep.ScopeCount != 7 || rep.ContactScopeCount != 2 {
		t.Fatalf("InspectCapabilities 异常: rep=%+v err=%v", rep, err)
	}
	users, err := drv.ListDirectoryUsers(context.Background(), 20)
	if err != nil || len(users) != 1 || users[0].Name != "宋洋" || !users[0].Activated {
		t.Fatalf("ListDirectoryUsers 异常: users=%+v err=%v", users, err)
	}

	selfEcho, _ := json.Marshal(map[string]any{
		"header": map[string]string{"event_type": "im.message.receive_v1"},
		"event": map[string]any{
			"sender":  map[string]any{"sender_type": "app", "sender_id": map[string]string{"open_id": "ou_bot"}},
			"message": map[string]any{"message_id": "m1", "chat_id": "oc_room_101", "chat_type": "group", "message_type": "text", "content": `{"text":"bot self"}`},
		},
	})
	if _, ok := parseEventPayload(selfEcho); ok {
		t.Fatal("sender_type=app 的群内自发消息必须被忽略")
	}

	groupPlain, _ := json.Marshal(map[string]any{
		"header": map[string]string{"event_type": "im.message.receive_v1"},
		"event": map[string]any{
			"sender":  map[string]any{"sender_type": "user", "sender_id": map[string]string{"open_id": "ou_user1"}},
			"message": map[string]any{"message_id": "m2", "chat_id": "oc_room_101", "chat_type": "group", "message_type": "text", "content": `{"text":"你好"}`},
		},
	})
	if ev, ok := parseEventPayloadWithBot(groupPlain, "ou_bot"); !ok || ev.MentionedBot {
		t.Fatalf("普通群未 @ 的消息 MentionedBot 应为 false: ok=%v ev=%+v", ok, ev)
	}

	mentionOther, _ := json.Marshal(map[string]any{
		"header": map[string]string{"event_type": "im.message.receive_v1"},
		"event": map[string]any{
			"sender": map[string]any{"sender_type": "user", "sender_id": map[string]string{"open_id": "ou_user1"}},
			"message": map[string]any{
				"message_id": "m3", "chat_id": "oc_room_101", "chat_type": "group", "message_type": "text",
				"content": `{"text":"@_user_1 同事看下"}`,
				"mentions": []map[string]any{
					{"key": "@_user_1", "id": map[string]string{"open_id": "ou_colleague", "user_id": "u_colleague"}, "name": "同事"},
				},
			},
		},
	})
	if ev, ok := parseEventPayloadWithBot(mentionOther, "ou_bot"); !ok || ev.MentionedBot {
		t.Fatalf("群内 @ 其他同事 MentionedBot 应为 false: ok=%v ev=%+v", ok, ev)
	}

	mentionBot, _ := json.Marshal(map[string]any{
		"header": map[string]string{"event_type": "im.message.receive_v1"},
		"event": map[string]any{
			"sender": map[string]any{"sender_type": "user", "sender_id": map[string]string{"open_id": "ou_user1"}},
			"message": map[string]any{
				"message_id": "m4", "chat_id": "oc_room_101", "chat_type": "group", "message_type": "text",
				"content": `{"text":"@_user_1 查下数据"}`,
				"mentions": []map[string]any{
					{"key": "@_user_1", "id": map[string]string{"open_id": "ou_bot"}, "name": "Klnea"},
				},
			},
		},
	})
	if ev, ok := parseEventPayloadWithBot(mentionBot, "ou_bot"); !ok || !ev.MentionedBot {
		t.Fatalf("群内 @ 机器人 MentionedBot 应为 true: ok=%v ev=%+v", ok, ev)
	}

	larkDrv, err := New(provider.DriverConfig{Platform: provider.PlatformLark, AppID: "cli_lk", AppSecret: "sec_lk"})
	if err != nil {
		t.Fatalf("New lark 失败: %v", err)
	}
	if larkDrv.Platform() != provider.PlatformLark || larkDrv.baseURL != defaultLarkBaseURL {
		t.Fatalf("Lark 默认配置异常: platform=%s baseURL=%q", larkDrv.Platform(), larkDrv.baseURL)
	}
	fsDrv, err := New(provider.DriverConfig{Platform: provider.PlatformFeishu, AppID: "cli_fs", AppSecret: "sec_fs"})
	if err != nil {
		t.Fatalf("New feishu 失败: %v", err)
	}
	if fsDrv.Platform() != provider.PlatformFeishu || fsDrv.baseURL != defaultBaseURL {
		t.Fatalf("飞书默认配置异常: platform=%s baseURL=%q", fsDrv.Platform(), fsDrv.baseURL)
	}
	if ev, ok := parseEventPayloadWithPlatform(mentionBot, provider.PlatformLark); !ok || ev.Platform != provider.PlatformLark {
		t.Fatalf("Lark 入站事件平台标记异常: ok=%v platform=%s", ok, ev.Platform)
	}
}

func writeTestJSON(w http.ResponseWriter, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
