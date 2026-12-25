package wecombot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"go_wp/pkg/im/provider"
	json "go_wp/pkg/jsonx"
)

const (
	defaultWSURL = "wss://openws.work.weixin.qq.com"

	cmdSubscribe     = "aibot_subscribe"
	cmdPing          = "ping"
	cmdMsgCallback   = "aibot_msg_callback"
	cmdEventCallback = "aibot_event_callback"
	cmdRespondMsg    = "aibot_respond_msg"
	cmdSendMsg       = "aibot_send_msg"

	defaultHeartbeatInterval = 30 * time.Second
	defaultAckTimeout        = 10 * time.Second
)

// Driver 实现企业微信智能机器人（WebSocket 长连接）驱动。
type Driver struct {
	cfg      provider.DriverConfig
	wsURL    string
	wsClient *http.Client

	status provider.StatusTracker

	connMu  sync.Mutex
	conn    *websocket.Conn
	writeMu sync.Mutex

	pendMu  sync.Mutex
	pending map[string]chan wecomFrame
}

// New 构造企业微信智能机器人驱动。
func New(cfg provider.DriverConfig) (*Driver, error) {
	if strings.TrimSpace(cfg.AppID) == "" || strings.TrimSpace(cfg.AppSecret) == "" {
		return nil, errors.New("wecombot: bot_id 与 secret 不能为空")
	}
	wsURL := strings.TrimSpace(cfg.WSURL)
	if wsURL == "" {
		wsURL = strings.TrimSpace(cfg.BaseURL)
	}
	if wsURL == "" {
		wsURL = defaultWSURL
	}
	return &Driver{
		cfg:      cfg,
		wsURL:    wsURL,
		wsClient: provider.NewWSHTTPClient(cfg.HTTPClient),
		pending:  make(map[string]chan wecomFrame),
	}, nil
}

func (d *Driver) Platform() provider.Platform { return provider.PlatformWeComBot }

func (d *Driver) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		LongConn:        true,
		ProactiveDM:     true,
		ProactiveChat:   true,
		ThreadReply:     false,
		InteractiveCard: true,
		QuoteReply:      true,
	}
}

func (d *Driver) Status() provider.StatusSnapshot { return d.status.Snapshot() }

type wecomHeaders struct {
	ReqID string `json:"req_id,omitempty"`
}

type wecomFrame struct {
	Cmd     string          `json:"cmd,omitempty"`
	Headers wecomHeaders    `json:"headers,omitempty"`
	Body    json.RawMessage `json:"body,omitempty"`
	ErrCode int             `json:"errcode,omitempty"`
	ErrMsg  string          `json:"errmsg,omitempty"`
}

// Connect 建立企业微信智能机器人长连接并持续消费入站事件，直至 ctx 取消或连接断开。
func (d *Driver) Connect(ctx context.Context, handler provider.EventHandler) error {
	d.status.SetConnecting()
	conn, err := d.dialAndAuth(ctx)
	if err != nil {
		d.status.SetError(err)
		return err
	}
	d.setConn(conn)
	d.status.SetConnected()

	var readErr error
	defer func() {
		d.clearConn(conn)
		_ = conn.Close(websocket.StatusNormalClosure, "closed")
		d.clearAllPending()
		if readErr == nil || ctx.Err() != nil {
			d.status.SetDisconnected()
		}
	}()

	loopCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		d.heartbeatLoop(loopCtx, cancel, conn)
	}()

	readErr = d.readLoop(loopCtx, conn, handler, &wg)
	cancel()
	wg.Wait()
	if readErr != nil && ctx.Err() == nil {
		d.status.SetError(readErr)
		return readErr
	}
	return nil
}

func (d *Driver) dialAndAuth(ctx context.Context) (*websocket.Conn, error) {
	conn, _, err := websocket.Dial(ctx, d.wsURL, &websocket.DialOptions{
		HTTPClient: d.wsClient,
	})
	if err != nil {
		return nil, fmt.Errorf("wecombot dial: %w", err)
	}
	conn.SetReadLimit(2 << 20)

	reqID := newReqID(cmdSubscribe)
	sub := map[string]any{
		"cmd":     cmdSubscribe,
		"headers": map[string]string{"req_id": reqID},
		"body": map[string]string{
			"bot_id": d.cfg.AppID,
			"secret": d.cfg.AppSecret,
		},
	}
	raw, err := json.Marshal(sub)
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "marshal")
		return nil, err
	}
	if err := conn.Write(ctx, websocket.MessageText, raw); err != nil {
		_ = conn.Close(websocket.StatusInternalError, "write auth")
		return nil, fmt.Errorf("wecombot subscribe write: %w", err)
	}

	authCtx, cancel := context.WithTimeout(ctx, defaultAckTimeout)
	defer cancel()
	_, msg, err := conn.Read(authCtx)
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "auth read")
		return nil, fmt.Errorf("wecombot auth read: %w", err)
	}
	var ack wecomFrame
	if err := json.Unmarshal(msg, &ack); err != nil {
		_ = conn.Close(websocket.StatusInternalError, "auth decode")
		return nil, fmt.Errorf("wecombot auth decode: %w", err)
	}
	if ack.ErrCode != 0 {
		_ = conn.Close(websocket.StatusNormalClosure, "auth failed")
		return nil, fmt.Errorf("wecombot auth failed (%d): %s", ack.ErrCode, ack.ErrMsg)
	}
	return conn, nil
}

func (d *Driver) heartbeatLoop(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn) {
	ticker := time.NewTicker(defaultHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			frame := map[string]any{
				"cmd":     cmdPing,
				"headers": map[string]string{"req_id": newReqID(cmdPing)},
			}
			if err := d.writeJSON(ctx, conn, frame); err != nil {
				cancel()
				_ = conn.CloseNow()
				return
			}
		}
	}
}

func (d *Driver) readLoop(ctx context.Context, conn *websocket.Conn, handler provider.EventHandler, wg *sync.WaitGroup) error {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		var frame wecomFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			continue
		}
		if frame.Cmd == "" && frame.Headers.ReqID != "" {
			d.resolvePending(frame.Headers.ReqID, frame)
			continue
		}
		if frame.Headers.ReqID != "" && d.hasPending(frame.Headers.ReqID) {
			d.resolvePending(frame.Headers.ReqID, frame)
			continue
		}
		ev, ok := d.parseEvent(frame, data)
		if !ok || handler == nil {
			continue
		}
		d.status.TouchEvent()
		wg.Add(1)
		go func(event provider.InboundEvent) {
			defer wg.Done()
			if err := handler(ctx, event); err != nil && d.cfg.OnHandlerError != nil {
				d.cfg.OnHandlerError(event, err)
			}
		}(ev)
	}
}

// Send 通过企微智能机器人主动推送或回复 Markdown/文本消息。
func (d *Driver) Send(ctx context.Context, msg provider.OutboundMessage) (provider.SendResult, error) {
	content := strings.TrimSpace(msg.Markdown)
	if content == "" {
		content = strings.TrimSpace(msg.Text)
	}
	if msg.Title != "" && !strings.HasPrefix(content, "#") {
		content = "**" + msg.Title + "**\n\n" + content
	}
	if content == "" {
		return provider.SendResult{}, errors.New("wecombot: 消息内容不能为空")
	}

	cmd := cmdSendMsg
	body := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"content": content,
		},
	}
	reqID := newReqID(cmd)
	if strings.TrimSpace(msg.ReplyToken) != "" {
		cmd = cmdRespondMsg
		reqID = msg.ReplyToken
	} else {
		if strings.TrimSpace(msg.TargetID) == "" {
			return provider.SendResult{}, errors.New("wecombot: 目标 ID 不能为空")
		}
		body["chatid"] = strings.TrimSpace(msg.TargetID)
	}

	ack, err := d.sendFrameAndWait(ctx, cmd, reqID, body)
	if err != nil {
		return provider.SendResult{}, err
	}
	rawAck, _ := json.Marshal(ack)
	return provider.SendResult{MessageID: reqID, Raw: rawAck}, nil
}

// SendCard 通过企微智能机器人发送模板卡片（template_card）。
func (d *Driver) SendCard(ctx context.Context, card provider.CardMessage) (provider.SendResult, error) {
	buttons := make([]map[string]any, 0, len(card.Buttons))
	for _, b := range card.Buttons {
		style := 1
		if b.Style == "default" {
			style = 2
		}
		buttons = append(buttons, map[string]any{
			"text":  b.Label,
			"style": style,
			"key":   b.ID,
		})
	}
	taskID := card.CallbackID
	if taskID == "" {
		taskID = newReqID("card")
	}
	templateCard := map[string]any{
		"card_type": "button_interaction",
		"main_title": map[string]string{
			"title": card.Title,
		},
		"sub_title_text": card.Markdown,
		"task_id":        taskID,
		"button_list":    buttons,
	}

	cmd := cmdSendMsg
	reqID := newReqID(cmd)
	body := map[string]any{
		"msgtype":       "template_card",
		"template_card": templateCard,
	}
	if strings.TrimSpace(card.ReplyToken) != "" {
		cmd = cmdRespondMsg
		reqID = card.ReplyToken
	} else {
		if strings.TrimSpace(card.TargetID) == "" {
			return provider.SendResult{}, errors.New("wecombot: 卡片目标 ID 不能为空")
		}
		body["chatid"] = strings.TrimSpace(card.TargetID)
	}

	ack, err := d.sendFrameAndWait(ctx, cmd, reqID, body)
	if err != nil {
		return provider.SendResult{}, err
	}
	rawAck, _ := json.Marshal(ack)
	return provider.SendResult{MessageID: taskID, Raw: rawAck}, nil
}

func (d *Driver) sendFrameAndWait(ctx context.Context, cmd, reqID string, body map[string]any) (wecomFrame, error) {
	payload := map[string]any{
		"cmd":     cmd,
		"headers": map[string]string{"req_id": reqID},
		"body":    body,
	}

	if conn := d.getConn(); conn != nil {
		ch := d.registerPending(reqID)
		defer d.unregisterPending(reqID)

		if err := d.writeJSON(ctx, conn, payload); err != nil {
			return wecomFrame{}, err
		}
		waitCtx, cancel := context.WithTimeout(ctx, defaultAckTimeout)
		defer cancel()
		select {
		case <-waitCtx.Done():
			return wecomFrame{}, fmt.Errorf("wecombot ack timeout: %w", waitCtx.Err())
		case ack, ok := <-ch:
			if !ok {
				return wecomFrame{}, errors.New("wecombot: 连接已关闭")
			}
			if ack.ErrCode != 0 {
				return ack, fmt.Errorf("wecombot send failed (%d): %s", ack.ErrCode, ack.ErrMsg)
			}
			return ack, nil
		}
	}

	// 无长连接常驻时按需建立一次性 WS 会话完成推送（如后台测试发送或独立 CLI）。
	conn, err := d.dialAndAuth(ctx)
	if err != nil {
		return wecomFrame{}, err
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "oneshot") }()

	raw, err := json.Marshal(payload)
	if err != nil {
		return wecomFrame{}, err
	}
	if err := conn.Write(ctx, websocket.MessageText, raw); err != nil {
		return wecomFrame{}, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, defaultAckTimeout)
	defer cancel()
	for {
		_, data, err := conn.Read(waitCtx)
		if err != nil {
			return wecomFrame{}, err
		}
		var ack wecomFrame
		if err := json.Unmarshal(data, &ack); err != nil {
			continue
		}
		if ack.Headers.ReqID != reqID {
			continue
		}
		if ack.ErrCode != 0 {
			return ack, fmt.Errorf("wecombot send failed (%d): %s", ack.ErrCode, ack.ErrMsg)
		}
		return ack, nil
	}
}

func (d *Driver) parseEvent(frame wecomFrame, raw []byte) (provider.InboundEvent, bool) {
	switch frame.Cmd {
	case cmdMsgCallback:
		var body struct {
			MsgID    string `json:"msgid"`
			ChatID   string `json:"chatid"`
			ChatType string `json:"chattype"`
			From     struct {
				UserID string `json:"userid"`
			} `json:"from"`
			MsgType string `json:"msgtype"`
			Text    struct {
				Content string `json:"content"`
			} `json:"text"`
			Quote *struct {
				MsgID string `json:"msgid"`
			} `json:"quote"`
			CreateTime int64 `json:"create_time"`
		}
		if err := json.Unmarshal(frame.Body, &body); err != nil {
			return provider.InboundEvent{}, false
		}
		ct := provider.TargetUser
		chatID := body.From.UserID
		if strings.EqualFold(body.ChatType, "group") {
			ct = provider.TargetChat
			chatID = body.ChatID
		}
		parentID := ""
		if body.Quote != nil {
			parentID = body.Quote.MsgID
		}
		ts := time.Now().UTC()
		if body.CreateTime > 0 {
			ts = time.Unix(body.CreateTime, 0).UTC()
		}
		return provider.InboundEvent{
			Platform:    provider.PlatformWeComBot,
			Kind:        provider.EventMessage,
			MessageID:   body.MsgID,
			ParentMsgID: parentID,
			ReplyToken:  frame.Headers.ReqID,
			ChatType:    ct,
			ChatID:      chatID,
			SenderID:     body.From.UserID,
			Text:         strings.TrimSpace(body.Text.Content),
			MentionedBot: ct == provider.TargetChat,
			OccurredAt:   ts,
			Raw:         raw,
		}, true
	case cmdEventCallback:
		var body struct {
			MsgID string `json:"msgid"`
			From  struct {
				UserID string `json:"userid"`
			} `json:"from"`
			ChatID string `json:"chatid"`
			Event  struct {
				EventType         string `json:"eventtype"`
				TemplateCardEvent *struct {
					EventKey string `json:"event_key"`
					TaskID   string `json:"task_id"`
				} `json:"template_card_event"`
			} `json:"event"`
		}
		if err := json.Unmarshal(frame.Body, &body); err != nil {
			return provider.InboundEvent{}, false
		}
		ev := provider.InboundEvent{
			Platform:   provider.PlatformWeComBot,
			Kind:       provider.EventEnterChat,
			MessageID:  body.MsgID,
			ReplyToken: frame.Headers.ReqID,
			ChatType:   provider.TargetUser,
			ChatID:     body.From.UserID,
			SenderID:   body.From.UserID,
			OccurredAt: time.Now().UTC(),
			Raw:        raw,
		}
		if body.ChatID != "" {
			ev.ChatType = provider.TargetChat
			ev.ChatID = body.ChatID
		}
		if body.Event.TemplateCardEvent != nil {
			ev.Kind = provider.EventCardAction
			ev.ActionID = body.Event.TemplateCardEvent.EventKey
			ev.ActionValue = body.Event.TemplateCardEvent.TaskID
		}
		return ev, true
	default:
		return provider.InboundEvent{}, false
	}
}

func (d *Driver) setConn(c *websocket.Conn) {
	d.connMu.Lock()
	d.conn = c
	d.connMu.Unlock()
}

func (d *Driver) clearConn(c *websocket.Conn) {
	d.connMu.Lock()
	if d.conn == c {
		d.conn = nil
	}
	d.connMu.Unlock()
}

func (d *Driver) getConn() *websocket.Conn {
	d.connMu.Lock()
	c := d.conn
	d.connMu.Unlock()
	return c
}

func (d *Driver) writeJSON(ctx context.Context, conn *websocket.Conn, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	return conn.Write(ctx, websocket.MessageText, raw)
}

func (d *Driver) registerPending(reqID string) chan wecomFrame {
	ch := make(chan wecomFrame, 1)
	d.pendMu.Lock()
	d.pending[reqID] = ch
	d.pendMu.Unlock()
	return ch
}

func (d *Driver) unregisterPending(reqID string) {
	d.pendMu.Lock()
	delete(d.pending, reqID)
	d.pendMu.Unlock()
}

func (d *Driver) hasPending(reqID string) bool {
	d.pendMu.Lock()
	_, ok := d.pending[reqID]
	d.pendMu.Unlock()
	return ok
}

func (d *Driver) resolvePending(reqID string, frame wecomFrame) {
	d.pendMu.Lock()
	ch, ok := d.pending[reqID]
	if ok {
		delete(d.pending, reqID)
	}
	d.pendMu.Unlock()
	if ok {
		ch <- frame
		close(ch)
	}
}

func (d *Driver) clearAllPending() {
	d.pendMu.Lock()
	for k, ch := range d.pending {
		close(ch)
		delete(d.pending, k)
	}
	d.pendMu.Unlock()
}

func newReqID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s_%d_%s", prefix, time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}
