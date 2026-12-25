package dingtalk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"go_wp/pkg/im/provider"
	json "go_wp/pkg/jsonx"
)

const defaultBaseURL = "https://api.dingtalk.com"

// Driver 实现钉钉 Stream 长连接与 OpenAPI 机器人驱动。
type Driver struct {
	cfg        provider.DriverConfig
	baseURL    string
	httpClient *http.Client
	wsClient   *http.Client

	status provider.StatusTracker

	tokenMu     sync.Mutex
	token       string
	tokenExpiry time.Time
}

// New 构造钉钉驱动。
func New(cfg provider.DriverConfig) (*Driver, error) {
	if strings.TrimSpace(cfg.AppID) == "" || strings.TrimSpace(cfg.AppSecret) == "" {
		return nil, errors.New("dingtalk: ClientID 与 ClientSecret 不能为空")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Driver{
		cfg:        cfg,
		baseURL:    baseURL,
		httpClient: provider.NewHTTPClient(cfg.HTTPClient, 15*time.Second),
		wsClient:   provider.NewWSHTTPClient(cfg.HTTPClient),
	}, nil
}

func (d *Driver) Platform() provider.Platform { return provider.PlatformDingTalk }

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

type streamFrame struct {
	SpecVersion string `json:"specVersion,omitempty"`
	Type        string `json:"type"`
	Headers     struct {
		AppID       string `json:"appId,omitempty"`
		ContentType string `json:"contentType,omitempty"`
		MessageID   string `json:"messageId,omitempty"`
		Topic       string `json:"topic,omitempty"`
	} `json:"headers"`
	Data string `json:"data"`
}

// Connect 建立钉钉 Stream 长连接并消费入站消息，直至 ctx 取消或连接断开。
func (d *Driver) Connect(ctx context.Context, handler provider.EventHandler) error {
	d.status.SetConnecting()
	wsURL, err := d.openStreamURL(ctx)
	if err != nil {
		d.status.SetError(err)
		return err
	}
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPClient: d.wsClient,
	})
	if err != nil {
		d.status.SetError(err)
		return fmt.Errorf("dingtalk stream dial: %w", err)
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

	var writeMu sync.Mutex
	var wg sync.WaitGroup
	readErr = d.readLoop(ctx, conn, handler, &writeMu, &wg)
	wg.Wait()
	if readErr != nil && ctx.Err() == nil {
		d.status.SetError(readErr)
		return readErr
	}
	return nil
}

func (d *Driver) openStreamURL(ctx context.Context) (string, error) {
	if strings.TrimSpace(d.cfg.WSURL) != "" {
		return strings.TrimSpace(d.cfg.WSURL), nil
	}
	payload, _ := json.Marshal(map[string]any{
		"clientId":     d.cfg.AppID,
		"clientSecret": d.cfg.AppSecret,
		"subscriptions": []map[string]string{
			{"type": "EVENT", "topic": "*"},
			{"type": "CALLBACK", "topic": "/v1.0/im/bot/messages/get"},
			{"type": "CALLBACK", "topic": "/v1.0/card/instances/callback"},
		},
		"ua":      "go-wp-im/1.0",
		"localIp": "127.0.0.1",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+"/v1.0/gateway/connections/open", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("dingtalk open stream: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if rerr != nil {
		return "", fmt.Errorf("dingtalk open stream read: %w", rerr)
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("dingtalk open stream HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		Endpoint string `json:"endpoint"`
		Ticket   string `json:"ticket"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("dingtalk open stream decode: %w", err)
	}
	if out.Endpoint == "" || out.Ticket == "" {
		return "", errors.New("dingtalk open stream returned empty endpoint/ticket")
	}
	u, err := url.Parse(out.Endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("ticket", out.Ticket)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (d *Driver) readLoop(ctx context.Context, conn *websocket.Conn, handler provider.EventHandler, writeMu *sync.Mutex, wg *sync.WaitGroup) error {
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		var frame streamFrame
		if err := json.Unmarshal(raw, &frame); err != nil {
			continue
		}
		switch frame.Type {
		case "SYSTEM":
			if frame.Headers.Topic == "ping" {
				if err := d.writeAck(ctx, conn, writeMu, frame.Headers.MessageID, frame.Data); err != nil && ctx.Err() == nil {
					return fmt.Errorf("dingtalk ping ack write: %w", err)
				}
			} else if frame.Headers.Topic == "disconnect" {
				return errors.New("dingtalk stream disconnected by server")
			}
		case "CALLBACK", "EVENT":
			if err := d.writeAck(ctx, conn, writeMu, frame.Headers.MessageID, "{}"); err != nil && ctx.Err() == nil {
				return fmt.Errorf("dingtalk event ack write: %w", err)
			}
			ev, ok := parseStreamEvent(frame)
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
}

func (d *Driver) writeAck(ctx context.Context, conn *websocket.Conn, writeMu *sync.Mutex, msgID, data string) error {
	if data == "" {
		data = "{}"
	}
	ack := map[string]any{
		"code": 200,
		"headers": map[string]string{
			"contentType": "application/json",
			"messageId":   msgID,
		},
		"message": "OK",
		"data":    data,
	}
	raw, err := json.Marshal(ack)
	if err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	return conn.Write(ctx, websocket.MessageText, raw)
}

// Send 通过钉钉机器人 OpenAPI 发送单聊或群聊消息。
func (d *Driver) Send(ctx context.Context, msg provider.OutboundMessage) (provider.SendResult, error) {
	if strings.TrimSpace(msg.TargetID) == "" {
		return provider.SendResult{}, errors.New("dingtalk: 目标 ID 不能为空")
	}
	msgKey := "sampleText"
	var msgParamBytes []byte
	if strings.TrimSpace(msg.Title) != "" || strings.TrimSpace(msg.Markdown) != "" {
		msgKey = "sampleMarkdown"
		title := strings.TrimSpace(msg.Title)
		if title == "" {
			title = "通知"
		}
		text := strings.TrimSpace(msg.Markdown)
		if text == "" {
			text = strings.TrimSpace(msg.Text)
		}
		if text == "" {
			return provider.SendResult{}, errors.New("dingtalk: 消息内容不能为空")
		}
		msgParamBytes, _ = json.Marshal(map[string]string{
			"title": title,
			"text":  text,
		})
	} else {
		txt := strings.TrimSpace(msg.Text)
		if txt == "" {
			return provider.SendResult{}, errors.New("dingtalk: 消息内容不能为空")
		}
		msgParamBytes, _ = json.Marshal(map[string]string{
			"content": txt,
		})
	}

	return d.sendRobotMessage(ctx, msg.TargetType, strings.TrimSpace(msg.TargetID), msgKey, string(msgParamBytes))
}

// SendCard 发送钉钉 Markdown/交互提示卡片。
func (d *Driver) SendCard(ctx context.Context, card provider.CardMessage) (provider.SendResult, error) {
	if strings.TrimSpace(card.TargetID) == "" {
		return provider.SendResult{}, errors.New("dingtalk: 卡片目标 ID 不能为空")
	}
	var b strings.Builder
	b.WriteString(strings.TrimSpace(card.Markdown))
	if len(card.Buttons) > 0 {
		b.WriteString("\n\n")
		for i, btn := range card.Buttons {
			if i > 0 {
				b.WriteString(" | ")
			}
			b.WriteString("**")
			b.WriteString(btn.Label)
			b.WriteString("** (`")
			b.WriteString(btn.ID)
			b.WriteString("`)")
		}
	}
	title := strings.TrimSpace(card.Title)
	if title == "" {
		title = "操作确认"
	}
	msgParamBytes, _ := json.Marshal(map[string]string{
		"title": title,
		"text":  b.String(),
	})
	return d.sendRobotMessage(ctx, card.TargetType, strings.TrimSpace(card.TargetID), "sampleMarkdown", string(msgParamBytes))
}

func (d *Driver) sendRobotMessage(ctx context.Context, targetType provider.TargetType, targetID, msgKey, msgParam string) (provider.SendResult, error) {
	token, err := d.accessToken(ctx)
	if err != nil {
		return provider.SendResult{}, err
	}
	path := "/v1.0/robot/oToMessages/batchSend"
	payload := map[string]any{
		"robotCode": d.cfg.AppID,
		"userIds":   []string{targetID},
		"msgKey":    msgKey,
		"msgParam":  msgParam,
	}
	if targetType == provider.TargetChat {
		path = "/v1.0/robot/groupMessages/send"
		payload = map[string]any{
			"robotCode":          d.cfg.AppID,
			"openConversationId": targetID,
			"msgKey":             msgKey,
			"msgParam":           msgParam,
		}
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return provider.SendResult{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("x-acs-dingtalk-access-token", token)
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return provider.SendResult{}, fmt.Errorf("dingtalk send: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if rerr != nil {
		return provider.SendResult{}, fmt.Errorf("dingtalk send read: %w", rerr)
	}
	if resp.StatusCode >= 300 {
		return provider.SendResult{}, fmt.Errorf("dingtalk send HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		ProcessQueryKey string `json:"processQueryKey"`
	}
	_ = json.Unmarshal(raw, &out)
	return provider.SendResult{MessageID: out.ProcessQueryKey, Raw: raw}, nil
}

func (d *Driver) accessToken(ctx context.Context) (string, error) {
	d.tokenMu.Lock()
	if d.token != "" && time.Now().Add(5*time.Minute).Before(d.tokenExpiry) {
		tok := d.token
		d.tokenMu.Unlock()
		return tok, nil
	}
	d.tokenMu.Unlock()

	body, _ := json.Marshal(map[string]string{
		"appKey":    d.cfg.AppID,
		"appSecret": d.cfg.AppSecret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+"/v1.0/oauth2/accessToken", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("dingtalk token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if rerr != nil {
		return "", fmt.Errorf("dingtalk token read: %w", rerr)
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("dingtalk token HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		AccessToken string `json:"accessToken"`
		ExpireIn    int    `json:"expireIn"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("dingtalk token decode: %w", err)
	}
	if out.AccessToken == "" {
		return "", errors.New("dingtalk token empty")
	}
	ttl := time.Duration(out.ExpireIn) * time.Second
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	d.tokenMu.Lock()
	d.token = out.AccessToken
	d.tokenExpiry = time.Now().Add(ttl)
	d.tokenMu.Unlock()
	return out.AccessToken, nil
}

func parseStreamEvent(frame streamFrame) (provider.InboundEvent, bool) {
	if frame.Headers.Topic != "/v1.0/im/bot/messages/get" && frame.Headers.Topic != "" {
		return provider.InboundEvent{}, false
	}
	var msg struct {
		MsgID            string `json:"msgId"`
		SenderStaffID    string `json:"senderStaffId"`
		SenderID         string `json:"senderId"`
		SenderNick       string `json:"senderNick"`
		ConversationID   string `json:"conversationId"`
		ConversationType string `json:"conversationType"`
		CreateAt         int64  `json:"createAt"`
		Text             struct {
			Content string `json:"content"`
		} `json:"text"`
		RepliedMsg *struct {
			MsgID string `json:"msgId"`
		} `json:"repliedMsg"`
		OriginalMsgID string `json:"originalMsgId"`
	}
	if err := json.Unmarshal([]byte(frame.Data), &msg); err != nil {
		return provider.InboundEvent{}, false
	}
	sender := msg.SenderStaffID
	if sender == "" {
		sender = msg.SenderID
	}
	ct := provider.TargetUser
	chatID := sender
	if msg.ConversationType == "2" {
		ct = provider.TargetChat
		chatID = msg.ConversationID
	}
	parentID := msg.OriginalMsgID
	if msg.RepliedMsg != nil && msg.RepliedMsg.MsgID != "" {
		parentID = msg.RepliedMsg.MsgID
	}
	ts := time.Now().UTC()
	if msg.CreateAt > 0 {
		ts = time.UnixMilli(msg.CreateAt).UTC()
	}
	return provider.InboundEvent{
		Platform:    provider.PlatformDingTalk,
		Kind:        provider.EventMessage,
		MessageID:   msg.MsgID,
		ParentMsgID: parentID,
		ChatType:    ct,
		ChatID:      chatID,
		SenderID:    sender,
		SenderName:   msg.SenderNick,
		Text:         strings.TrimSpace(msg.Text.Content),
		MentionedBot: ct == provider.TargetChat,
		OccurredAt:   ts,
		Raw:         []byte(frame.Data),
	}, true
}
