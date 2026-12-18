package wecombot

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

func TestWeComBotWSAuthInboundAndSend(t *testing.T) {
	var mu sync.Mutex
	var received []map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close(websocket.StatusNormalClosure, "done") }()

		// 1. 读订阅帧
		_, subBytes, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		var sub map[string]any
		_ = json.Unmarshal(subBytes, &sub)
		hdr, _ := sub["headers"].(map[string]any)
		reqID, _ := hdr["req_id"].(string)
		ack, _ := json.Marshal(map[string]any{
			"headers": map[string]string{"req_id": reqID},
			"errcode": 0,
			"errmsg":  "ok",
		})
		_ = conn.Write(r.Context(), websocket.MessageText, ack)

		// 2. 下发一条入站消息
		inbound, _ := json.Marshal(map[string]any{
			"cmd":     cmdMsgCallback,
			"headers": map[string]string{"req_id": "cb-1"},
			"body": map[string]any{
				"msgid":    "msg-100",
				"chattype": "single",
				"from":     map[string]string{"userid": "zhangsan"},
				"msgtype":  "text",
				"text":     map[string]string{"content": "你好"},
				"quote":    map[string]string{"msgid": "msg-99"},
			},
		})
		_ = conn.Write(r.Context(), websocket.MessageText, inbound)

		// 3. 接收主动发送与卡片命令并回 ACK
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			var frame map[string]any
			if err := json.Unmarshal(data, &frame); err != nil {
				continue
			}
			mu.Lock()
			received = append(received, frame)
			mu.Unlock()

			fh, _ := frame["headers"].(map[string]any)
			rID, _ := fh["req_id"].(string)
			resp, _ := json.Marshal(map[string]any{
				"headers": map[string]string{"req_id": rID},
				"errcode": 0,
				"errmsg":  "ok",
			})
			_ = conn.Write(r.Context(), websocket.MessageText, resp)
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	drv, err := New(provider.DriverConfig{
		Platform:   provider.PlatformWeComBot,
		AppID:      "bot-1",
		AppSecret:  "sec-1",
		WSURL:      wsURL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gotEvent := make(chan provider.InboundEvent, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- drv.Connect(ctx, func(_ context.Context, ev provider.InboundEvent) error {
			gotEvent <- ev
			return nil
		})
	}()

	var ev provider.InboundEvent
	select {
	case ev = <-gotEvent:
	case <-time.After(2 * time.Second):
		t.Fatal("等待入站事件超时")
	}
	if ev.SenderID != "zhangsan" || ev.Text != "你好" || ev.ParentMsgID != "msg-99" || ev.ReplyToken != "cb-1" {
		t.Fatalf("入站解析不符合预期: %+v", ev)
	}
	if snap := drv.Status(); snap.State != provider.StateConnected {
		t.Fatalf("期望状态为 connected，实际 %s", snap.State)
	}

	if _, err := drv.Send(ctx, provider.OutboundMessage{
		TargetType: provider.TargetUser,
		TargetID:   "zhangsan",
		Title:      "日报",
		Markdown:   "PV: 100",
	}); err != nil {
		t.Fatalf("Send 失败: %v", err)
	}
	if _, err := drv.SendCard(ctx, provider.CardMessage{
		TargetType: provider.TargetUser,
		TargetID:   "zhangsan",
		Title:      "确认操作",
		Markdown:   "发布首页",
		Buttons:    []provider.CardActionButton{{ID: "confirm", Label: "确认", Style: "primary"}},
	}); err != nil {
		t.Fatalf("SendCard 失败: %v", err)
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Connect 退出报错: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(received) < 2 {
		t.Fatalf("期望至少收到 2 条主动发送帧，实际 %d", len(received))
	}
}

func TestWeComBotOneshotSendWhenDisconnected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close(websocket.StatusNormalClosure, "done") }()
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			var f map[string]any
			_ = json.Unmarshal(data, &f)
			hdr, _ := f["headers"].(map[string]any)
			rID, _ := hdr["req_id"].(string)
			ack, _ := json.Marshal(map[string]any{
				"headers": map[string]string{"req_id": rID},
				"errcode": 0,
			})
			_ = conn.Write(r.Context(), websocket.MessageText, ack)
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	drv, err := New(provider.DriverConfig{
		Platform:   provider.PlatformWeComBot,
		AppID:      "bot-1",
		AppSecret:  "sec-1",
		WSURL:      wsURL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := drv.Send(context.Background(), provider.OutboundMessage{
		TargetType: provider.TargetUser,
		TargetID:   "lisi",
		Text:       "hello",
	}); err != nil {
		t.Fatalf("离线按需发送失败: %v", err)
	}
}
