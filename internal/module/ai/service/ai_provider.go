package aiservice

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/crypto"
	"go_wp/pkg/database"
	"go_wp/pkg/utils"
)

func (s *Service) ListProviders(ctx context.Context) (res []aidto.Provider, err error) {
	rows, err := s.m.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]aidto.Provider, 0, len(rows))
	for i := range rows {
		out = append(out, s.providerOf(&rows[i]))
	}
	return out, nil
}

func (s *Service) GetProvider(ctx context.Context, id int64) (res *aidto.Provider, err error) {
	if id <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	e, err := s.m.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrProviderNotFound
	}
	out := s.providerOf(e)
	return &out, nil
}

func (s *Service) SaveProvider(ctx context.Context, req *aidto.SaveProviderReq) (res *aidto.Provider, err error) {
	if req == nil {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	// 显示名与协议的「留空」是两组不同的事实，归一的依据是**这个 key 是不是内置预设**：
	//
	//   · 预设（provider_create.html 的下拉）：页面承诺「留空使用提供商默认名称」「按提供商预设」，
	//     所以留空取 presetProviders 里的 DisplayName / primaryEndpoint().Protocol；
	//   · 自定义网关（同一页面另一张表单）：没有内置清单可依据，名称必须由用户给。
	//
	// 归一放在这里而不是 Controller：它是「请求缺什么就按业务补什么」，Controller 只绑定与转发。
	key := strings.ToLower(strings.TrimSpace(req.ProviderKey))
	// 预设默认值只在**新建**时兜底：更新路径上留空名是 400，不能因为该 key
	// 恰好命中内置目录就把用户的清空动作悄悄改成预设名。协议的空值默认
	// （openai）不属于预设回退，见下面的分支，更新时照旧生效。
	var preset aidto.PresetOption
	hasPreset := false
	if req.ID == 0 {
		preset, hasPreset = BuiltinPreset(key)
	}

	name := strings.TrimSpace(req.DisplayName)
	if name == "" && hasPreset {
		name = preset.DisplayName
	}
	if name == "" {
		return nil, aienums.Err(aienums.ErrDisplayNameRequired)
	}
	protocol := strings.TrimSpace(req.Protocol)
	if protocol == "" {
		if hasPreset {
			// 已知预设就取它的协议原值（可能为空，交给 IsSupportedProtocol 拒）——
			// 不能替 bedrock 这类没有标准协议的预设编一个 openai。
			protocol = preset.Protocol
		} else {
			// 自定义网关的空协议沿用既有默认，不在本批改语义。
			protocol = aienums.ProtocolOpenAIChatCompletions
		}
	}
	if !aienums.IsSupportedProtocol(protocol) {
		return nil, aienums.Err(aienums.ErrProtocolUnsupported)
	}
	baseURL := strings.TrimSpace(req.BaseURL)
	if baseURL == "" && hasPreset {
		baseURL = preset.BaseURL
	}
	if baseURL != "" {
		if verr := validateBaseURLScheme(baseURL); verr != nil {
			return nil, verr
		}
	}

	status := aienums.StatusEnabled
	if req.Status != nil {
		status = normalizeStatus(*req.Status)
	}

	if req.ID == 0 {
		if key == "" {
			return nil, aienums.Err(aienums.ErrProviderKeyRequired)
		}
		dup, derr := s.m.FindByKey(ctx, key)
		if derr != nil {
			return nil, derr
		}
		if dup != nil {
			return nil, ErrProviderKeyExists
		}
		cipherText, cerr := s.encryptSecret(req.APIKey)
		if cerr != nil {
			return nil, cerr
		}
		initConfig := aimodel.JSONMap{}
		if defaults, ok := BuiltinModels(key); ok && len(defaults) > 0 {
			initConfig = modelsToConfig(initConfig, defaults)
		}
		entity := &aimodel.AIProviderEntity{
			ProviderKey:  key,
			DisplayName:  name,
			BaseURL:      baseURL,
			Protocol:     protocol,
			APIKeyCipher: cipherText,
			Status:       status,
			Sort:         req.Sort,
			ConfigData:   initConfig,
			Version:      1,
			CreateBy:     req.UpdateBy,
			UpdateBy:     req.UpdateBy,
		}
		if err = s.m.Create(ctx, entity); err != nil {

			if database.IsUniqueViolation(err) {
				return nil, ErrProviderKeyExists
			}
			return nil, err
		}
		out := s.providerOf(entity)
		return &out, nil
	}

	current, err := s.m.FindByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrProviderNotFound
	}
	fields := map[string]any{
		"display_name": name,
		"base_url":     baseURL,
		"protocol":     protocol,
		"sort":         req.Sort,
	}
	if req.Status != nil {
		fields["status"] = status
	}
	cipherText, cerr := s.encryptSecret(req.APIKey)
	if cerr != nil {
		return nil, cerr
	}

	baseURLChanged := baseURL != strings.TrimSpace(current.BaseURL)
	if cipherText != "" {
		fields["api_key_cipher"] = cipherText
	} else if baseURLChanged {
		if strings.TrimSpace(current.APIKeyCipher) != "" {
			return nil, ErrAPIKeyRequiredOnBaseURLChange
		}
		fields["api_key_cipher"] = ""
	}
	if err = s.updateWithVersion(ctx, req.ID, req.Version, fields, req.UpdateBy); err != nil {
		return nil, err
	}
	return s.GetProvider(ctx, req.ID)
}

func (s *Service) DeleteProvider(ctx context.Context, id int64) (err error) {
	if id <= 0 {
		return aienums.Err(aienums.ErrInvalidParam)
	}
	rows, derr := s.m.DeleteByID(ctx, id)
	if derr != nil {
		return derr
	}
	if rows == 0 {
		return ErrProviderNotFound
	}
	return nil
}

func (s *Service) SetProviderStatus(ctx context.Context, req *aidto.SetStatusReq) (res *aidto.Provider, err error) {
	if req == nil || req.ID <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	current, err := s.m.FindByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrProviderNotFound
	}
	status := req.Status
	if status != aienums.StatusEnabled && status != aienums.StatusDisabled {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	if current.Status == status {
		return s.GetProvider(ctx, req.ID)
	}
	if nextProviderStatus(current.Status) != status {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	if err = s.updateWithVersion(ctx, req.ID, req.Version, map[string]any{"status": status}, req.UpdateBy); err != nil {
		return nil, err
	}
	return s.GetProvider(ctx, req.ID)
}

func nextProviderStatus(current int) int {
	switch current {
	case aienums.StatusEnabled:
		return aienums.StatusDisabled
	case aienums.StatusDisabled:
		return aienums.StatusEnabled
	default:
		return -1
	}
}

func normalizeStatus(v int) int {
	if v == aienums.StatusEnabled {
		return aienums.StatusEnabled
	}
	return aienums.StatusDisabled
}

const (
	tokenPlainPrefix = "wp_"

	tokenRandomBytes = 32

	tokenPrefixLen = 12

	tokenListDefaultLimit = 50

	tokenListMaxLimit = 200

	// maxTokenNameLen 对齐 ai_access_token.name varchar(80)（BUG-380/470）。
	maxTokenNameLen = 80
)

// ScopeValidator 判定权限点能否作为令牌 scope。
//
// 带 ctx：真实实现要查数据库目录（admin 的已启用权限点），
// 查询失败必须按拒绝处理，不能静默放行未知码。
type ScopeValidator func(ctx context.Context, perm string) bool

// TokenIdentity 是令牌校验通过后的事实：权限判定与审计都沿这些字段走。
type TokenIdentity struct {
	TokenID int64
	UserID  int64

	Name   string
	Prefix string

	Scopes []string

	// Kind 是令牌种类（pat / acting_as）；acting_as 只用于会话级代调。
	Kind string
	// ProjectID 是令牌绑定的工程范围；空表示不限定到单一工程。
	ProjectID string
	// SessionID 是 acting_as 令牌关联的会话。
	SessionID int64
}

// HasScope 判断令牌是否声明了某权限点。通配 "*" 放行到 Casbin 层再判定。
func (t *TokenIdentity) HasScope(perm string) bool {
	if t == nil || perm == "" {
		return false
	}
	for _, sc := range t.Scopes {
		if sc == perm || sc == "*" {
			return true
		}
	}
	return false
}

// ActingAsTTL 是会话级代调令牌的有效期。
const ActingAsTTL = 15 * time.Minute

// IssueActingAs 签发一枚会话级短期代调令牌（kind=acting_as）。
// 口令只回明文一次；库里只存哈希。工程绑定与过期时间一并写入。
func (s *AccessTokenService) IssueActingAs(ctx context.Context, userID int64, projectID string, sessionID int64) (string, *TokenIdentity, error) {
	if userID <= 0 {
		return "", nil, aienums.Err(aienums.ErrUserRequired)
	}
	plain, prefix, hash, err := generateToken()
	if err != nil {
		return "", nil, err
	}
	expires := time.Now().Add(ActingAsTTL)
	e := &aimodel.AIAccessTokenEntity{
		Name:        "acting_as:" + strconv.FormatInt(sessionID, 10),
		UserID:      userID,
		TokenPrefix: prefix,
		TokenHash:   hash,
		Scopes:      aimodel.StringList{"*"},
		Status:      int16(aienums.TokenStatusActive),
		Kind:        "acting_as",
		ProjectID:   strings.TrimSpace(projectID),
		SessionID:   sessionID,
		ExpiresAt:   &expires,
	}
	if err := s.tokens.Insert(ctx, e); err != nil {
		return "", nil, err
	}
	return plain, &TokenIdentity{
		TokenID:   e.ID,
		UserID:    e.UserID,
		Name:      e.Name,
		Prefix:    e.TokenPrefix,
		Scopes:    []string(e.Scopes),
		Kind:      e.Kind,
		ProjectID: e.ProjectID,
		SessionID: e.SessionID,
	}, nil
}

type AccessTokenService struct {
	tokens  *aimodel.AccessTokenModel
	scopeOK ScopeValidator
	admins  AdminStatusReader
}

// AdminStatusReader 是管理员账号状态只读端口（由组合根注入 admin 服务实现）。
type AdminStatusReader interface {
	AdminActive(ctx context.Context, id uint64) (bool, error)
}

// NewAccessTokenService 构造访问令牌服务：scope 校验器是构造型依赖。
//
// scopeOK 由启动层给出（同时看「目录项已启用」与「真实登记过路由」）；
// 为 nil 时任何 scope 都不被接受 —— 对外入口宁可不通，不可放过未校验的码。
func NewAccessTokenService(db *gorm.DB, scopeOK ScopeValidator, admins AdminStatusReader) *AccessTokenService {
	return &AccessTokenService{tokens: aimodel.NewAccessTokenModel(db), scopeOK: scopeOK, admins: admins}
}

func (s *AccessTokenService) Create(ctx context.Context, req *aidto.TokenCreateReq) (*aidto.TokenCreateResp, error) {
	if req == nil {
		return nil, aienums.Err(aienums.ErrTokenNameRequired)
	}
	if req.UserID <= 0 {

		return nil, aienums.Err(aienums.ErrUserRequired)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, aienums.Err(aienums.ErrTokenNameRequired)
	}
	if utf8.RuneCountInString(name) > maxTokenNameLen {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	scopes, err := s.normalizeScopes(ctx, req.Scopes)
	if err != nil {
		return nil, err
	}
	expiresAt, err := s.parseExpiry(req.ExpiresAt, time.Now())
	if err != nil {
		return nil, err
	}

	plain, prefix, hash, err := generateToken()
	if err != nil {
		return nil, err
	}
	e := &aimodel.AIAccessTokenEntity{
		Name:        name,
		UserID:      req.UserID,
		TokenPrefix: prefix,
		TokenHash:   hash,
		Scopes:      aimodel.StringList(scopes),
		Status:      int16(aienums.TokenStatusActive),
		Kind:        "pat",
		ExpiresAt:   expiresAt,
	}
	if err := s.tokens.Insert(ctx, e); err != nil {
		return nil, err
	}
	return &aidto.TokenCreateResp{Token: plain, Item: tokenItemOf(e)}, nil
}

func (s *AccessTokenService) List(ctx context.Context, req *aidto.TokenListReq) ([]aidto.TokenItem, error) {
	if req == nil {
		return nil, aienums.Err(aienums.ErrUserRequired)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = tokenListDefaultLimit
	}
	if limit > tokenListMaxLimit {
		limit = tokenListMaxLimit
	}
	owner := req.UserID
	if req.All {
		owner = 0
	} else if owner <= 0 {
		return nil, aienums.Err(aienums.ErrUserRequired)
	}
	rows, err := s.tokens.List(ctx, owner, limit)
	if err != nil {
		return nil, err
	}
	out := make([]aidto.TokenItem, 0, len(rows))
	for i := range rows {
		out = append(out, tokenItemOf(&rows[i]))
	}
	return out, nil
}

// TokenRows 按清理前的列表判断是否有已撤销令牌，隐藏行不影响清理资格。
func TokenRows(items []aidto.TokenItem, hideRevoked bool) ([]aidto.TokenRow, bool) {
	rows := make([]aidto.TokenRow, 0, len(items))
	hasRevoked := false
	for _, it := range items {
		if it.Status == int16(aienums.TokenStatusRevoked) {
			hasRevoked = true
			if hideRevoked {
				continue
			}
		}
		rows = append(rows, TokenRow(it))
	}
	return rows, hasRevoked
}

func TokenRow(it aidto.TokenItem) aidto.TokenRow {
	return aidto.TokenRow{
		ID: it.ID, Name: it.Name, Prefix: it.TokenPrefix, Scopes: it.Scopes,
		Status: it.Status, CanRevoke: it.Status == int16(aienums.TokenStatusActive),
		LastUsed: it.LastUsedTime, ExpiresAt: it.ExpiresAt,
	}
}

func (s *AccessTokenService) Revoke(ctx context.Context, id int64, ownerID int64) error {
	_, err := s.RevokeWithFact(ctx, id, ownerID)
	return err
}

// RevokeWithFact 吊销一把令牌，并把**吊销之后**的事实交回调用方。
//
// 页面按 id 就地换掉那一行，需要的是 status / revokedTime；让前端拿旧状态去猜不行。
// 所以：原子 UPDATE（status=active → revoked，同时写 revoked_time）→ 按 id 精确回读。
//
// 为什么回读不翻列表：List(limit) 有上限，被撤销的那把可能排在 limit 之外，
// 于是页面拿到空 item 却以为撤销成功。按 id 取一次就没有这个悬空。
// 并发两次撤销时后一次 UPDATE 命中 0 行，仍然按「不存在」打回。
// PurgeRevoked 清理已撤销令牌：非超管只能清自己的，超管可清全站。
// 返回实际删除行数，调用方据此给一句「已清理 N 把」。
func (s *AccessTokenService) PurgeRevoked(ctx context.Context, req *aidto.TokenPurgeReq) (int64, error) {
	if req == nil {
		return 0, aienums.Err(aienums.ErrUserRequired)
	}
	owner := req.UserID
	if req.All {
		owner = 0
	} else if owner <= 0 {
		return 0, aienums.Err(aienums.ErrUserRequired)
	}
	return s.tokens.PurgeRevoked(ctx, owner)
}

func (s *AccessTokenService) RevokeWithFact(ctx context.Context, id int64, ownerID int64) (aidto.TokenItem, error) {
	if id <= 0 {
		return aidto.TokenItem{}, aienums.Err(aienums.ErrTokenNotFound)
	}
	if ownerID > 0 {
		row, err := s.tokens.FindByID(ctx, id)
		if err != nil {
			return aidto.TokenItem{}, err
		}
		if row == nil || row.UserID != ownerID {
			return aidto.TokenItem{}, aienums.Err(aienums.ErrTokenNotFound)
		}
	}
	n, err := s.tokens.Revoke(ctx, id)
	if err != nil {
		return aidto.TokenItem{}, err
	}
	if n == 0 {
		return aidto.TokenItem{}, aienums.Err(aienums.ErrTokenNotFound)
	}
	row, err := s.tokens.FindByID(ctx, id)
	if err != nil {
		return aidto.TokenItem{}, err
	}
	if row == nil {
		// UPDATE 命中却读不回来：这是数据层异常，不是「已成功」。
		return aidto.TokenItem{}, aienums.Err(aienums.ErrInternal)
	}
	return tokenItemOf(row), nil
}

func (s *AccessTokenService) Verify(ctx context.Context, plain string) (*TokenIdentity, error) {
	invalid := aienums.Err(aienums.ErrTokenInvalid)
	plain = strings.TrimSpace(plain)
	if plain == "" || !strings.HasPrefix(plain, tokenPlainPrefix) {
		return nil, invalid
	}
	row, err := s.tokens.FindByHash(ctx, crypto.Sha256(plain))
	if err != nil {
		return nil, err
	}
	if row == nil || row.Status != int16(aienums.TokenStatusActive) {
		return nil, invalid
	}

	if row.ExpiresAt != nil && !row.ExpiresAt.After(time.Now()) {
		return nil, invalid
	}
	if s.admins == nil || row.UserID <= 0 {
		return nil, invalid
	}
	active, aerr := s.admins.AdminActive(ctx, uint64(row.UserID))
	if aerr != nil {
		return nil, aerr
	}
	if !active {
		return nil, invalid
	}
	_ = s.tokens.TouchUsed(ctx, row.ID)
	return &TokenIdentity{
		TokenID:   row.ID,
		UserID:    row.UserID,
		Name:      row.Name,
		Prefix:    row.TokenPrefix,
		Scopes:    []string(row.Scopes),
		Kind:      row.Kind,
		ProjectID: row.ProjectID,
		SessionID: row.SessionID,
	}, nil
}

func (s *AccessTokenService) normalizeScopes(ctx context.Context, raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		p := strings.TrimSpace(item)
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		if s.scopeOK == nil || !s.scopeOK(ctx, p) {

			return nil, aienums.Err(aienums.ErrTokenScopeUnknown)
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, aienums.Err(aienums.ErrTokenScopeRequired)
	}
	return out, nil
}

func (s *AccessTokenService) parseExpiry(raw string, now time.Time) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	day, err := time.ParseInLocation(utils.LayoutDay, raw, time.UTC)
	if err != nil {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	end := day.AddDate(0, 0, 1)
	if !end.After(now) {

		return nil, aienums.Err(aienums.ErrTokenExpiredInPast)
	}
	return &end, nil
}

func tokenItemOf(e *aimodel.AIAccessTokenEntity) aidto.TokenItem {
	if e == nil {
		return aidto.TokenItem{}
	}
	return aidto.TokenItem{
		ID:           e.ID,
		Name:         e.Name,
		UserID:       e.UserID,
		TokenPrefix:  e.TokenPrefix,
		Scopes:       []string(e.Scopes),
		Status:       e.Status,
		Kind:         e.Kind,
		ProjectID:    e.ProjectID,
		SessionID:    e.SessionID,
		ExpiresAt:    utils.NewJSONTimePtr(e.ExpiresAt),
		LastUsedTime: utils.NewJSONTimePtr(e.LastUsedTime),
		RevokedTime:  utils.NewJSONTimePtr(e.RevokedTime),
		CreateTime:   utils.NewJSONTime(e.CreateTime),
	}
}

func generateToken() (plain, prefix, hash string, err error) {
	buf := make([]byte, tokenRandomBytes)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	plain = tokenPlainPrefix + base64.RawURLEncoding.EncodeToString(buf)
	prefix = plain
	if len(prefix) > tokenPrefixLen {
		prefix = prefix[:tokenPrefixLen]
	}
	return plain, prefix, crypto.Sha256(plain), nil
}
