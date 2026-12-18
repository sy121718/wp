package feishu

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"go_wp/pkg/im/provider"
	json "go_wp/pkg/jsonx"
)

// CallAPI 使用当前应用的 tenant_access_token 调用任意飞书 OpenAPI（通用扩展底座）。
func (d *Driver) CallAPI(ctx context.Context, method, path string, body any) ([]byte, error) {
	if strings.TrimSpace(method) == "" {
		method = http.MethodGet
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	token, err := d.tenantAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	var reqBody io.Reader
	if body != nil {
		rawBody, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(rawBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.baseURL+path, reqBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("feishu api request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var envelope struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("feishu api decode (http %d): %w", resp.StatusCode, err)
	}
	if envelope.Code != 0 {
		return nil, fmt.Errorf("feishu api error (%d): %s", envelope.Code, envelope.Msg)
	}
	return raw, nil
}

// CreateRoom 创建「一客一专属群」并把对应销售拉入群聊（同时机器人自动在群中）。
func (d *Driver) CreateRoom(ctx context.Context, name, description string, memberOpenIDs []string) (string, error) {
	cleaned := make([]string, 0, len(memberOpenIDs))
	for _, id := range memberOpenIDs {
		if id = strings.TrimSpace(id); id != "" {
			cleaned = append(cleaned, id)
		}
	}
	if len(cleaned) == 0 {
		return "", errors.New("feishu: 创建专属群至少需要一名成员 open_id")
	}
	payload := map[string]any{
		"name":         strings.TrimSpace(name),
		"description":  strings.TrimSpace(description),
		"chat_mode":    "group",
		"chat_type":    "private",
		"user_id_list": cleaned,
	}
	raw, err := d.CallAPI(ctx, http.MethodPost, "/open-apis/im/v1/chats?user_id_type=open_id", payload)
	if err != nil {
		return "", err
	}
	var out struct {
		Data struct {
			ChatID string `json:"chat_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || strings.TrimSpace(out.Data.ChatID) == "" {
		return "", fmt.Errorf("feishu: 解析创建群 chat_id 失败: %w", err)
	}
	return strings.TrimSpace(out.Data.ChatID), nil
}

// DissolveRoom 在结单或交回 AI 时自动解散访客专属接待群。
func (d *Driver) DissolveRoom(ctx context.Context, chatID string) error {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return nil
	}
	_, err := d.CallAPI(ctx, http.MethodDelete, "/open-apis/im/v1/chats/"+url.PathEscape(chatID), nil)
	return err
}

// InspectCapabilities 探测飞书应用当前实际开通的 API 权限与通讯录覆盖范围。
func (d *Driver) InspectCapabilities(ctx context.Context) (*provider.CapabilityReport, error) {
	rawApp, err := d.CallAPI(ctx, http.MethodGet, "/open-apis/application/v6/applications/"+url.PathEscape(d.cfg.AppID)+"?lang=zh_cn", nil)
	if err != nil {
		return nil, err
	}
	var appOut struct {
		Data struct {
			App struct {
				AppName string `json:"app_name"`
				Scopes  []struct {
					Scope string `json:"scope"`
				} `json:"scopes"`
			} `json:"app"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawApp, &appOut); err != nil {
		return nil, err
	}

	scopeSet := make(map[string]bool, len(appOut.Data.App.Scopes))
	rawScopes := make([]string, 0, len(appOut.Data.App.Scopes))
	for _, s := range appOut.Data.App.Scopes {
		sc := strings.TrimSpace(s.Scope)
		if sc == "" || scopeSet[sc] {
			continue
		}
		scopeSet[sc] = true
		rawScopes = append(rawScopes, sc)
	}
	sort.Strings(rawScopes)

	contactCount := 0
	if rawScope, serr := d.CallAPI(ctx, http.MethodGet, "/open-apis/contact/v3/scopes", nil); serr == nil {
		var cs struct {
			Data struct {
				UserIDs []string `json:"user_ids"`
			} `json:"data"`
		}
		if json.Unmarshal(rawScope, &cs) == nil {
			contactCount = len(cs.Data.UserIDs)
		}
	}

	hasAll := func(req ...string) ([]string, bool) {
		var miss []string
		for _, k := range req {
			if !scopeSet[k] {
				miss = append(miss, k)
			}
		}
		return miss, len(miss) == 0
	}
	hasAny := func(cands ...string) ([]string, bool) {
		for _, c := range cands {
			if scopeSet[c] {
				return nil, true
			}
		}
		return cands, false
	}
	hasPrefix := func(prefixes ...string) bool {
		for sc := range scopeSet {
			for _, p := range prefixes {
				if strings.HasPrefix(sc, p) {
					return true
				}
			}
		}
		return false
	}

	dmMiss, dmOk := hasAll("im:message", "im:message:send_as_bot", "im:message.p2p_msg:readonly")
	roomMiss, roomOk := hasAll("im:chat:create", "im:chat:delete", "im:message.group_msg")
	cReadMiss, cReadOk := hasAny("contact:contact.base:readonly", "contact:user.base:readonly")
	cWriteMiss, cWriteOk := hasAny("contact:contact", "directory:employee.create:write")
	docsOk := hasPrefix("wiki:", "docs:", "docx:", "drive:")
	bitableOk := hasPrefix("bitable:", "base:", "calendar:", "task:")

	items := []provider.CapabilityItem{
		{
			Key:     "im_dm",
			Label:   "基础私聊与 AI 助手对话",
			Ready:   dmOk,
			Missing: dmMiss,
			Detail:  "允许收发单聊消息、推送日报卡片与机器人直连后台 AI 助手",
		},
		{
			Key:     "im_room",
			Label:   "一客一专属群（免 # 号接待）",
			Ready:   roomOk,
			Missing: roomMiss,
			Detail:  "私聊派单确认（#短号 接待）后自动拉起专属客户群，免 # 号互回、回头客复用原群，支持主动解散",
		},
		{
			Key:     "contact_read",
			Label:   "通讯录读取与直连绑定",
			Ready:   cReadOk,
			Missing: cReadMiss,
			Detail:  fmt.Sprintf("支持在后台直接选飞书员工绑定管理员（当前通讯录可见 %d 人）", contactCount),
		},
		{
			Key:     "contact_write",
			Label:   "创建/同步飞书成员",
			Ready:   cWriteOk,
			Missing: cWriteMiss,
			Detail:  "支持通过 API 创建或维护测试/销售员工账号（需同步放开通讯录数据范围）",
		},
		{
			Key:     "docs_wiki",
			Label:   "云文档 / 知识库联动",
			Ready:   docsOk,
			Missing: missingIf(!docsOk, "wiki:wiki:readonly / docx:document:readonly"),
			Detail:  "后续可将飞书知识库直接导入 go_wp AI 知识库供客服与网站问答",
		},
		{
			Key:     "bitable_task",
			Label:   "多维表格 / 日历 / 任务联动",
			Ready:   bitableOk,
			Missing: missingIf(!bitableOk, "bitable:app / task:task:write"),
			Detail:  "后续可将线索、订单或待办直接同步进飞书多维表格与任务",
		},
	}

	return &provider.CapabilityReport{
		Platform:          d.platform,
		AppID:             d.cfg.AppID,
		AppName:           appOut.Data.App.AppName,
		ScopeCount:        len(rawScopes),
		ContactScopeCount: contactCount,
		Items:             items,
		RawScopes:         rawScopes,
	}, nil
}

func missingIf(cond bool, items ...string) []string {
	if !cond {
		return nil
	}
	return items
}

// ListDirectoryUsers 读取飞书通讯录成员列表；无根部门权限时自动回退到逐个拉取已授权 open_id。
func (d *Driver) ListDirectoryUsers(ctx context.Context, limit int) ([]provider.ExternalUser, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	type userItem struct {
		OpenID string `json:"open_id"`
		UserID string `json:"user_id"`
		Name   string `json:"name"`
		Email  string `json:"email"`
		Status struct {
			IsActivated bool `json:"is_activated"`
		} `json:"status"`
	}
	toExt := func(u userItem) provider.ExternalUser {
		return provider.ExternalUser{
			OpenID:    u.OpenID,
			UserID:    u.UserID,
			Name:      strings.TrimSpace(u.Name),
			Email:     strings.TrimSpace(u.Email),
			Activated: u.Status.IsActivated,
		}
	}

	raw, err := d.CallAPI(ctx, http.MethodGet, fmt.Sprintf("/open-apis/contact/v3/users/find_by_department?department_id=0&user_id_type=open_id&page_size=%d", limit), nil)
	if err == nil {
		var deptOut struct {
			Data struct {
				Items []userItem `json:"items"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &deptOut) == nil {
			out := make([]provider.ExternalUser, 0, len(deptOut.Data.Items))
			for _, u := range deptOut.Data.Items {
				out = append(out, toExt(u))
			}
			return out, nil
		}
	}

	// 回退：只读 /contact/v3/scopes 返回的授权成员名单，逐个查询基本信息。
	rawScopes, serr := d.CallAPI(ctx, http.MethodGet, "/open-apis/contact/v3/scopes?user_id_type=open_id", nil)
	if serr != nil {
		return nil, err
	}
	var scOut struct {
		Data struct {
			UserIDs []string `json:"user_ids"`
		} `json:"data"`
	}
	if jerr := json.Unmarshal(rawScopes, &scOut); jerr != nil {
		return nil, jerr
	}
	out := make([]provider.ExternalUser, 0, len(scOut.Data.UserIDs))
	for i, oid := range scOut.Data.UserIDs {
		if i >= limit {
			break
		}
		uRaw, uerr := d.CallAPI(ctx, http.MethodGet, "/open-apis/contact/v3/users/"+url.PathEscape(oid)+"?user_id_type=open_id", nil)
		if uerr != nil {
			out = append(out, provider.ExternalUser{OpenID: oid, Name: oid})
			continue
		}
		var uOut struct {
			Data struct {
				User userItem `json:"user"`
			} `json:"data"`
		}
		if json.Unmarshal(uRaw, &uOut) == nil && uOut.Data.User.OpenID != "" {
			out = append(out, toExt(uOut.Data.User))
		} else {
			out = append(out, provider.ExternalUser{OpenID: oid, Name: oid})
		}
	}
	return out, nil
}
