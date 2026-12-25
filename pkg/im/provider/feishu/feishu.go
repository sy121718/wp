package feishu

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"go_wp/pkg/im/provider"
	json "go_wp/pkg/jsonx"
)

const (
	defaultBaseURL      = "https://open.feishu.cn"
	defaultLarkBaseURL  = "https://open.larksuite.com"
	defaultPingInterval = 120 * time.Second
)

// Driver 实现飞书（国内版）与 Lark（海外版）统一的长连接及 OpenAPI 发送驱动。
type Driver struct {
	cfg        provider.DriverConfig
	platform   provider.Platform
	baseURL    string
	httpClient *http.Client
	wsClient   *http.Client

	status provider.StatusTracker

	tokenMu     sync.Mutex
	token       string
	tokenExpiry time.Time
	botOpenID   string
}

// New 构造飞书/Lark 驱动：platform=lark 且未显式指定网关时自动直连 open.larksuite.com。
func New(cfg provider.DriverConfig) (*Driver, error) {
	if strings.TrimSpace(cfg.AppID) == "" || strings.TrimSpace(cfg.AppSecret) == "" {
		return nil, errors.New("feishu: AppID 与 AppSecret 不能为空")
	}
	plat := provider.PlatformFeishu
	if cfg.Platform == provider.PlatformLark {
		plat = provider.PlatformLark
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		if plat == provider.PlatformLark {
			baseURL = defaultLarkBaseURL
		} else {
			baseURL = defaultBaseURL
		}
	}
	return &Driver{
		cfg:        cfg,
		platform:   plat,
		baseURL:    baseURL,
		httpClient: provider.NewHTTPClient(cfg.HTTPClient, 15*time.Second),
		wsClient:   provider.NewWSHTTPClient(cfg.HTTPClient),
	}, nil
}

func (d *Driver) Platform() provider.Platform { return d.platform }

func (d *Driver) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		LongConn:        true,
		ProactiveDM:     true,
		ProactiveChat:   true,
		ThreadReply:     true,
		InteractiveCard: true,
		QuoteReply:      true,
		DedicatedRoom:   true,
		DirectorySync:   true,
		CapabilityProbe: true,
	}
}

func (d *Driver) Status() provider.StatusSnapshot { return d.status.Snapshot() }

// Connect 向飞书换取长连接地址并维持 PBBP2 长连接，直至 ctx 取消或连接断开。
func (d *Driver) Connect(ctx context.Context, handler provider.EventHandler) error {
	d.status.SetConnecting()
	wsURL, pingEvery, err := d.fetchWSEndpoint(ctx)
	if err != nil {
		d.status.SetError(err)
		return err
	}
	serviceID := parseServiceID(wsURL)

	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPClient: d.wsClient,
	})
	if err != nil {
		d.status.SetError(err)
		return fmt.Errorf("feishu ws dial: %w", err)
	}
	conn.SetReadLimit(4 << 20)
	d.status.SetConnected()

	var readErr error
	defer func() {
		_ = conn.Close(websocket.StatusNormalClosure, "closed")
		if readErr == nil || ctx.Err() != nil {
			d.status.SetDisconnected()
		}
	}()

	loopCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	infoCtx, infoCancel := context.WithTimeout(loopCtx, 3*time.Second)
	d.loadBotOpenID(infoCtx)
	infoCancel()

	var writeMu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		d.pingLoop(loopCtx, cancel, conn, serviceID, pingEvery, &writeMu)
	}()

	readErr = d.readLoop(loopCtx, conn, handler, &writeMu, &wg)
	cancel()
	wg.Wait()
	if readErr != nil && ctx.Err() == nil {
		d.status.SetError(readErr)
		return readErr
	}
	return nil
}

func (d *Driver) fetchWSEndpoint(ctx context.Context) (string, time.Duration, error) {
	if strings.TrimSpace(d.cfg.WSURL) != "" {
		return strings.TrimSpace(d.cfg.WSURL), defaultPingInterval, nil
	}
	body, _ := json.Marshal(map[string]string{
		"AppID":     d.cfg.AppID,
		"AppSecret": d.cfg.AppSecret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+"/callback/ws/endpoint", bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("feishu endpoint request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if rerr != nil {
		return "", 0, fmt.Errorf("feishu endpoint read: %w", rerr)
	}
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			URL          string `json:"URL"`
			ClientConfig struct {
				PingInterval int `json:"PingInterval"`
			} `json:"ClientConfig"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", 0, fmt.Errorf("feishu endpoint decode: %w", err)
	}
	if out.Code != 0 || out.Data.URL == "" {
		return "", 0, fmt.Errorf("feishu endpoint error (%d): %s", out.Code, out.Msg)
	}
	ping := defaultPingInterval
	if out.Data.ClientConfig.PingInterval > 0 {
		ping = time.Duration(out.Data.ClientConfig.PingInterval) * time.Second
	}
	return out.Data.URL, ping, nil
}

func (d *Driver) pingLoop(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, serviceID int32, every time.Duration, writeMu *sync.Mutex) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			f := pbbp2Frame{
				Service: serviceID,
				Method:  frameMethodControl,
				Headers: []pbbp2Header{{Key: "type", Value: "ping"}},
			}
			writeMu.Lock()
			werr := conn.Write(ctx, websocket.MessageBinary, f.marshal())
			writeMu.Unlock()
			if werr != nil {
				cancel()
				_ = conn.CloseNow()
				return
			}
		}
	}
}

func (d *Driver) readLoop(ctx context.Context, conn *websocket.Conn, handler provider.EventHandler, writeMu *sync.Mutex, wg *sync.WaitGroup) error {
	for {
		msgType, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		if msgType != websocket.MessageBinary {
			continue
		}
		frame, err := unmarshalPBBP2Frame(data)
		if err != nil {
			continue
		}
		if frame.Method != frameMethodData {
			continue
		}
		// 立即回 ACK，避免飞书 3 秒超时重投。
		ack := pbbp2Frame{
			SeqID:    frame.SeqID,
			LogID:    frame.LogID,
			Service:  frame.Service,
			Method:   frameMethodData,
			Headers:  frame.Headers,
			LogIDNew: frame.LogIDNew,
			Payload:  []byte(`{"code":200}`),
		}
		writeMu.Lock()
		ackErr := conn.Write(ctx, websocket.MessageBinary, ack.marshal())
		writeMu.Unlock()
		if ackErr != nil && ctx.Err() == nil {
			return fmt.Errorf("feishu event ack write: %w", ackErr)
		}

		ev, ok := parseEventPayloadWithContext(frame.Payload, d.cachedBotOpenID(), d.platform)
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

// Send 通过飞书 IM OpenAPI 主动发送或回复消息。
func (d *Driver) Send(ctx context.Context, msg provider.OutboundMessage) (provider.SendResult, error) {
	msgType, contentJSON, err := encodeOutboundContent(msg)
	if err != nil {
		return provider.SendResult{}, err
	}
	if strings.TrimSpace(msg.ReplyToMsgID) != "" {
		return d.postMessage(ctx, "/open-apis/im/v1/messages/"+url.PathEscape(strings.TrimSpace(msg.ReplyToMsgID))+"/reply", map[string]any{
			"msg_type":        msgType,
			"content":         contentJSON,
			"reply_in_thread": strings.TrimSpace(msg.ThreadRootID) != "",
		})
	}
	if strings.TrimSpace(msg.TargetID) == "" {
		return provider.SendResult{}, errors.New("feishu: 目标 ID 不能为空")
	}
	idType := "open_id"
	if msg.TargetType == provider.TargetChat {
		idType = "chat_id"
	}
	return d.postMessage(ctx, "/open-apis/im/v1/messages?receive_id_type="+idType, map[string]any{
		"receive_id": strings.TrimSpace(msg.TargetID),
		"msg_type":   msgType,
		"content":    contentJSON,
	})
}

// SendCard 发送带互动按钮的飞书卡片消息。
func (d *Driver) SendCard(ctx context.Context, card provider.CardMessage) (provider.SendResult, error) {
	actions := make([]map[string]any, 0, len(card.Buttons))
	for _, b := range card.Buttons {
		btnType := "default"
		switch b.Style {
		case "primary":
			btnType = "primary"
		case "danger":
			btnType = "danger"
		}
		actions = append(actions, map[string]any{
			"tag":  "button",
			"text": map[string]string{"tag": "plain_text", "content": b.Label},
			"type": btnType,
			"value": map[string]string{
				"action_id": b.ID,
				"value":     b.Value,
			},
		})
	}
	elements := []map[string]any{
		{"tag": "markdown", "content": card.Markdown},
	}
	if len(actions) > 0 {
		elements = append(elements, map[string]any{
			"tag":     "action",
			"actions": actions,
		})
	}
	cardBody := map[string]any{
		"config": map[string]any{"wide_screen_mode": true},
		"header": map[string]any{
			"title": map[string]string{"tag": "plain_text", "content": card.Title},
		},
		"elements": elements,
	}
	contentBytes, _ := json.Marshal(cardBody)
	if strings.TrimSpace(card.ReplyToMsgID) != "" {
		return d.postMessage(ctx, "/open-apis/im/v1/messages/"+url.PathEscape(strings.TrimSpace(card.ReplyToMsgID))+"/reply", map[string]any{
			"msg_type":        "interactive",
			"content":         string(contentBytes),
			"reply_in_thread": strings.TrimSpace(card.ThreadRootID) != "",
		})
	}
	if strings.TrimSpace(card.TargetID) == "" {
		return provider.SendResult{}, errors.New("feishu: 卡片目标 ID 不能为空")
	}
	idType := "open_id"
	if card.TargetType == provider.TargetChat {
		idType = "chat_id"
	}
	return d.postMessage(ctx, "/open-apis/im/v1/messages?receive_id_type="+idType, map[string]any{
		"receive_id": strings.TrimSpace(card.TargetID),
		"msg_type":   "interactive",
		"content":    string(contentBytes),
	})
}

func (d *Driver) postMessage(ctx context.Context, path string, payload map[string]any) (provider.SendResult, error) {
	token, err := d.tenantAccessToken(ctx)
	if err != nil {
		return provider.SendResult{}, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return provider.SendResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return provider.SendResult{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return provider.SendResult{}, fmt.Errorf("feishu send: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if rerr != nil {
		return provider.SendResult{}, fmt.Errorf("feishu send read: %w", rerr)
	}
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			MessageID string `json:"message_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return provider.SendResult{}, fmt.Errorf("feishu response decode: %w", err)
	}
	if out.Code != 0 {
		return provider.SendResult{}, fmt.Errorf("feishu api error (%d): %s", out.Code, out.Msg)
	}
	return provider.SendResult{MessageID: out.Data.MessageID, Raw: raw}, nil
}

func (d *Driver) tenantAccessToken(ctx context.Context) (string, error) {
	d.tokenMu.Lock()
	if d.token != "" && time.Now().Add(5*time.Minute).Before(d.tokenExpiry) {
		tok := d.token
		d.tokenMu.Unlock()
		return tok, nil
	}
	d.tokenMu.Unlock()

	body, _ := json.Marshal(map[string]string{
		"app_id":     d.cfg.AppID,
		"app_secret": d.cfg.AppSecret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+"/open-apis/auth/v3/tenant_access_token/internal", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("feishu token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if rerr != nil {
		return "", fmt.Errorf("feishu token read: %w", rerr)
	}
	var out struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("feishu token decode: %w", err)
	}
	if out.Code != 0 || out.TenantAccessToken == "" {
		return "", fmt.Errorf("feishu token error (%d): %s", out.Code, out.Msg)
	}
	ttl := time.Duration(out.Expire) * time.Second
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	d.tokenMu.Lock()
	d.token = out.TenantAccessToken
	d.tokenExpiry = time.Now().Add(ttl)
	d.tokenMu.Unlock()
	return out.TenantAccessToken, nil
}

func encodeOutboundContent(msg provider.OutboundMessage) (string, string, error) {
	if strings.TrimSpace(msg.Title) != "" || strings.TrimSpace(msg.Markdown) != "" {
		md := strings.TrimSpace(msg.Markdown)
		if md == "" {
			md = strings.TrimSpace(msg.Text)
		}
		if md == "" {
			return "", "", errors.New("feishu: 消息内容不能为空")
		}
		card := map[string]any{
			"config": map[string]any{"wide_screen_mode": true},
			"elements": []map[string]any{
				{"tag": "markdown", "content": md},
			},
		}
		if strings.TrimSpace(msg.Title) != "" {
			card["header"] = map[string]any{
				"title": map[string]string{"tag": "plain_text", "content": strings.TrimSpace(msg.Title)},
			}
		}
		b, _ := json.Marshal(card)
		return "interactive", string(b), nil
	}
	txt := strings.TrimSpace(msg.Text)
	if txt == "" {
		return "", "", errors.New("feishu: 消息内容不能为空")
	}
	b, _ := json.Marshal(map[string]string{"text": txt})
	return "text", string(b), nil
}

func (d *Driver) cachedBotOpenID() string {
	d.tokenMu.Lock()
	defer d.tokenMu.Unlock()
	return d.botOpenID
}

func (d *Driver) loadBotOpenID(ctx context.Context) {
	raw, err := d.CallAPI(ctx, http.MethodGet, "/open-apis/bot/v3/info", nil)
	if err != nil {
		return
	}
	var out struct {
		Bot struct {
			OpenID string `json:"open_id"`
		} `json:"bot"`
		Data struct {
			Bot struct {
				OpenID string `json:"open_id"`
			} `json:"bot"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return
	}
	oid := strings.TrimSpace(out.Bot.OpenID)
	if oid == "" {
		oid = strings.TrimSpace(out.Data.Bot.OpenID)
	}
	if oid == "" {
		return
	}
	d.tokenMu.Lock()
	d.botOpenID = oid
	d.tokenMu.Unlock()
}

func parseEventPayload(raw []byte) (provider.InboundEvent, bool) {
	return parseEventPayloadWithContext(raw, "", provider.PlatformFeishu)
}

func parseEventPayloadWithBot(raw []byte, botOpenID string) (provider.InboundEvent, bool) {
	return parseEventPayloadWithContext(raw, botOpenID, provider.PlatformFeishu)
}

func parseEventPayloadWithPlatform(raw []byte, plat provider.Platform) (provider.InboundEvent, bool) {
	return parseEventPayloadWithContext(raw, "", plat)
}

func parseEventPayloadWithContext(raw []byte, botOpenID string, plat provider.Platform) (provider.InboundEvent, bool) {
	if plat == "" {
		plat = provider.PlatformFeishu
	}
	var envelope struct {
		Header struct {
			EventType  string `json:"event_type"`
			CreateTime string `json:"create_time"`
		} `json:"header"`
		Event json.RawMessage `json:"event"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return provider.InboundEvent{}, false
	}
	ts := time.Now().UTC()
	if ms, err := strconv.ParseInt(envelope.Header.CreateTime, 10, 64); err == nil && ms > 0 {
		ts = time.UnixMilli(ms).UTC()
	}

	switch envelope.Header.EventType {
	case "im.message.receive_v1":
		var msgEv struct {
			Sender struct {
				SenderType string `json:"sender_type"`
				SenderID   struct {
					OpenID string `json:"open_id"`
				} `json:"sender_id"`
			} `json:"sender"`
			Message struct {
				MessageID   string `json:"message_id"`
				RootID      string `json:"root_id"`
				ParentID    string `json:"parent_id"`
				ChatID      string `json:"chat_id"`
				ChatType    string `json:"chat_type"`
				MessageType string `json:"message_type"`
				Content     string `json:"content"`
				Mentions    []struct {
					Key string `json:"key"`
					ID  struct {
						OpenID string `json:"open_id"`
						UserID string `json:"user_id"`
					} `json:"id"`
					Name string `json:"name"`
				} `json:"mentions"`
			} `json:"message"`
		}
		if err := json.Unmarshal(envelope.Event, &msgEv); err != nil {
			return provider.InboundEvent{}, false
		}
		// 群聊下机器人自己发出的消息也会广播回来，必须忽略以防止自我回声循环。
		if strings.EqualFold(strings.TrimSpace(msgEv.Sender.SenderType), "app") {
			return provider.InboundEvent{}, false
		}
		text := msgEv.Message.Content
		if msgEv.Message.MessageType == "text" {
			var t struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal([]byte(msgEv.Message.Content), &t); err == nil {
				text = t.Text
			}
		}
		ct := provider.TargetChat
		chatID := msgEv.Message.ChatID
		if msgEv.Message.ChatType == "p2p" {
			ct = provider.TargetUser
			chatID = msgEv.Sender.SenderID.OpenID
		}
		mentionedBot := false
		if ct == provider.TargetChat && len(msgEv.Message.Mentions) > 0 {
			for _, m := range msgEv.Message.Mentions {
				oid := strings.TrimSpace(m.ID.OpenID)
				if botOpenID != "" {
					if oid == botOpenID {
						mentionedBot = true
						break
					}
				} else if oid != "" && strings.TrimSpace(m.ID.UserID) == "" {
					mentionedBot = true
					break
				}
			}
		}
		return provider.InboundEvent{
			Platform:     plat,
			Kind:         provider.EventMessage,
			MessageID:    msgEv.Message.MessageID,
			ParentMsgID:  msgEv.Message.ParentID,
			ThreadRootID: msgEv.Message.RootID,
			ChatType:     ct,
			ChatID:       chatID,
			SenderID:     msgEv.Sender.SenderID.OpenID,
			Text:         strings.TrimSpace(text),
			MentionedBot: mentionedBot,
			OccurredAt:   ts,
			Raw:          raw,
		}, true
	case "card.action.trigger":
		var cardEv struct {
			Operator struct {
				OpenID string `json:"open_id"`
			} `json:"operator"`
			Action struct {
				Value map[string]string `json:"value"`
			} `json:"action"`
			Context struct {
				OpenMessageID string `json:"open_message_id"`
				OpenChatID    string `json:"open_chat_id"`
			} `json:"context"`
		}
		if err := json.Unmarshal(envelope.Event, &cardEv); err != nil {
			return provider.InboundEvent{}, false
		}
		return provider.InboundEvent{
			Platform:    plat,
			Kind:        provider.EventCardAction,
			MessageID:   cardEv.Context.OpenMessageID,
			ChatType:    provider.TargetChat,
			ChatID:      cardEv.Context.OpenChatID,
			SenderID:    cardEv.Operator.OpenID,
			ActionID:    cardEv.Action.Value["action_id"],
			ActionValue: cardEv.Action.Value["value"],
			OccurredAt:  ts,
			Raw:         raw,
		}, true
	default:
		return provider.InboundEvent{}, false
	}
}

func parseServiceID(rawURL string) int32 {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0
	}
	v, err := strconv.ParseInt(u.Query().Get("service_id"), 10, 32)
	if err != nil {
		return 0
	}
	return int32(v)
}
