package dingtalk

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

func TestDingTalkStreamAndSend(t *testing.T) {
	var mu sync.Mutex
	var sentPaths []string

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0/gateway/connections/open":
			writeTestJSON(w, map[string]string{
				"endpoint": "ws" + strings.TrimPrefix(srv.URL, "http") + "/stream",
				"ticket":   "tk-1",
			})
		case "/stream":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close(websocket.StatusNormalClosure, "done") }()

			dataBytes, _ := json.Marshal(map[string]any{
				"msgId":            "dt-1",
				"senderStaffId":    "staff-1",
				"senderNick":       "张三",
				"conversationId":   "cid-1",
				"conversationType": "1",
				"createAt":         1730000000000,
				"text":             map[string]string{"content": "今天销售额"},
				"repliedMsg":       map[string]string{"msgId": "dt-0"},
			})
			frame, _ := json.Marshal(map[string]any{
				"type": "CALLBACK",
				"headers": map[string]string{
					"messageId": "m-cb-1",
					"topic":     "/v1.0/im/bot/messages/get",
				},
				"data": string(dataBytes),
			})
			_ = conn.Write(r.Context(), websocket.MessageText, frame)

			_, ackBytes, err := conn.Read(r.Context())
			if err == nil {
				var ack map[string]any
				_ = json.Unmarshal(ackBytes, &ack)
				if code, _ := ack["code"].(float64); code != 200 {
					t.Errorf("期望 ACK code 200，实际 %+v", ack)
				}
			}
			<-r.Context().Done()
		case "/v1.0/oauth2/accessToken":
			writeTestJSON(w, map[string]any{
				"accessToken": "dt-tok",
				"expireIn":    7200,
			})
		default:
			mu.Lock()
			sentPaths = append(sentPaths, r.URL.Path)
			mu.Unlock()
			writeTestJSON(w, map[string]string{
				"processQueryKey": "pqk-1",
			})
		}
	}))
	defer srv.Close()

	drv, err := New(provider.DriverConfig{
		Platform:   provider.PlatformDingTalk,
		AppID:      "dt_app",
		AppSecret:  "dt_sec",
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
		if ev.SenderID != "staff-1" || ev.Text != "今天销售额" || ev.ParentMsgID != "dt-0" {
			t.Fatalf("钉钉事件解析不符: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待钉钉入站超时")
	}

	res, err := drv.Send(ctx, provider.OutboundMessage{
		TargetType: provider.TargetUser,
		TargetID:   "staff-1",
		Title:      "日报",
		Markdown:   "营收 1000",
	})
	if err != nil || res.MessageID != "pqk-1" {
		t.Fatalf("Send 失败: res=%+v err=%v", res, err)
	}
	if _, err := drv.SendCard(ctx, provider.CardMessage{
		TargetType: provider.TargetChat,
		TargetID:   "cid-group",
		Title:      "审批",
		Markdown:   "请确认",
		Buttons:    []provider.CardActionButton{{ID: "confirm", Label: "确认"}},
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

func writeTestJSON(w http.ResponseWriter, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
