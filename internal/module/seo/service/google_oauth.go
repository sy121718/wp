package seoservice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	pkgcrypto "go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
)

// GoogleStateCookie 是 OAuth state/verifier 的短期 Cookie 名。
const GoogleStateCookie = "seo_google_oauth"

const (
	googleStateTTL = 10 * time.Minute
	googleScopes   = "https://www.googleapis.com/auth/webmasters.readonly " +
		"https://www.googleapis.com/auth/analytics.readonly"
)

// OAuthBegin 是一次授权发起的结果：跳转地址与需要写入浏览器的 state Cookie。
type OAuthBegin struct {
	AuthURL     string
	CookieValue string
	MaxAge      int
}

// GooglePropertyList 是 GSC/GA4 可绑定属性列表。
type GooglePropertyList struct {
	GSC       []seodto.PropertyOption
	GA4       []seodto.PropertyOption
	Connected bool
}

type googleCredentials struct {
	ClientSecret string `json:"client_secret,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	AccessToken  string `json:"access_token,omitempty"`
	AccessExpiry int64  `json:"access_expiry,omitempty"`
}

func (c googleCredentials) isZero() bool {
	return c.ClientSecret == "" && c.RefreshToken == "" && c.AccessToken == "" && c.AccessExpiry == 0
}

func (c googleCredentials) expiryTime() *time.Time {
	if c.AccessExpiry <= 0 {
		return nil
	}
	t := time.Unix(c.AccessExpiry, 0)
	return &t
}

type oauthStatePayload struct {
	State       string `json:"state"`
	Verifier    string `json:"verifier"`
	RedirectURI string `json:"redirect_uri"`
	UserID      uint64 `json:"user_id,omitempty"`
	ExpiresAt   int64  `json:"expires_at"`
}

type googleTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

// BeginGoogleOAuth 生成带 PKCE 的授权地址，并返回加密后的 state Cookie（绑定当前操作人 ID）。
func (s *Service) BeginGoogleOAuth(ctx context.Context, redirectURI string, userID ...uint64) (*OAuthBegin, error) {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, seoenums.Err(seoenums.ErrConnectionMissing)
	}
	clientID, _ := conn.PublicConfig["client_id"].(string)
	creds, err := s.loadGoogleCredentials(conn)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(clientID) == "" || creds.ClientSecret == "" {
		return nil, seoenums.Err(seoenums.ErrProviderInvalid)
	}

	stateBytes := make([]byte, 16)
	if _, err := rand.Read(stateBytes); err != nil {
		return nil, err
	}
	verifierBytes := make([]byte, 32)
	if _, err := rand.Read(verifierBytes); err != nil {
		return nil, err
	}
	state := hex.EncodeToString(stateBytes)
	verifier := base64.RawURLEncoding.EncodeToString(verifierBytes)
	challengeSum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])

	var uid uint64
	if len(userID) > 0 {
		uid = userID[0]
	}
	payload := oauthStatePayload{
		State: state, Verifier: verifier, RedirectURI: redirectURI, UserID: uid,
		ExpiresAt: s.now().Add(googleStateTTL).Unix(),
	}
	encrypted, err := s.encrypt(payload)
	if err != nil {
		return nil, err
	}

	query := url.Values{}
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("response_type", "code")
	query.Set("scope", googleScopes)
	query.Set("access_type", "offline")
	query.Set("prompt", "consent")
	query.Set("state", state)
	query.Set("code_challenge", challenge)
	query.Set("code_challenge_method", "S256")

	return &OAuthBegin{
		AuthURL:     s.authURL + "?" + query.Encode(),
		CookieValue: base64.RawURLEncoding.EncodeToString([]byte(encrypted)),
		MaxAge:      int(googleStateTTL.Seconds()),
	}, nil
}

// CompleteGoogleOAuth 校验 state/PKCE 与操作人绑定并换取 refresh token。
func (s *Service) CompleteGoogleOAuth(ctx context.Context, code, state, cookieValue string, userID ...uint64) error {
	if strings.TrimSpace(code) == "" || strings.TrimSpace(state) == "" || strings.TrimSpace(cookieValue) == "" {
		return seoenums.Err(seoenums.ErrOAuthState)
	}
	raw, err := base64.RawURLEncoding.DecodeString(cookieValue)
	if err != nil {
		return seoenums.Err(seoenums.ErrOAuthState)
	}
	plain, err := pkgcrypto.Decrypt(string(raw), s.cipherSecret)
	if err != nil {
		return seoenums.Err(seoenums.ErrOAuthState)
	}
	var payload oauthStatePayload
	if err := json.Unmarshal([]byte(plain), &payload); err != nil {
		return seoenums.Err(seoenums.ErrOAuthState)
	}
	var uid uint64
	if len(userID) > 0 {
		uid = userID[0]
	}
	if payload.State != state || payload.ExpiresAt < s.now().Unix() || payload.RedirectURI == "" ||
		(payload.UserID != 0 && payload.UserID != uid) {
		return seoenums.Err(seoenums.ErrOAuthState)
	}

	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return err
	}
	if conn == nil {
		return seoenums.Err(seoenums.ErrConnectionMissing)
	}
	clientID, _ := conn.PublicConfig["client_id"].(string)
	creds, err := s.loadGoogleCredentials(conn)
	if err != nil {
		return err
	}
	if strings.TrimSpace(clientID) == "" || creds.ClientSecret == "" {
		return seoenums.Err(seoenums.ErrProviderInvalid)
	}

	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("client_secret", creds.ClientSecret)
	form.Set("redirect_uri", payload.RedirectURI)
	form.Set("grant_type", "authorization_code")
	form.Set("code_verifier", payload.Verifier)
	token, err := s.googleTokenRequest(ctx, form)
	if err != nil {
		return err
	}

	if token.RefreshToken != "" {
		creds.RefreshToken = token.RefreshToken
	}
	creds.AccessToken = token.AccessToken
	creds.AccessExpiry = s.now().Add(time.Duration(token.ExpiresIn) * time.Second).Unix()
	return s.saveGoogleConnection(ctx, conn, creds, seoenums.StatusConnected)
}

// DisconnectGoogle 清掉令牌但保留客户端 ID/密钥，便于重新授权。
func (s *Service) DisconnectGoogle(ctx context.Context) error {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return err
	}
	if conn == nil {
		return seoenums.Err(seoenums.ErrConnectionMissing)
	}
	creds, err := s.loadGoogleCredentials(conn)
	if err != nil {
		return err
	}
	creds.RefreshToken = ""
	creds.AccessToken = ""
	creds.AccessExpiry = 0
	clientID, _ := conn.PublicConfig["client_id"].(string)
	status := seoenums.StatusDisconnected
	if clientID != "" && creds.ClientSecret != "" {
		status = seoenums.StatusConfigured
	}
	return s.saveGoogleConnection(ctx, conn, creds, status)
}

// GoogleProperties 读取 GSC 属性与 GA4 property 列表；未连接时返回空列表。
func (s *Service) GoogleProperties(ctx context.Context) (*GooglePropertyList, error) {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return &GooglePropertyList{}, nil
	}
	creds, err := s.loadGoogleCredentials(conn)
	if err != nil {
		return nil, err
	}
	if creds.RefreshToken == "" {
		return &GooglePropertyList{}, nil
	}
	token, err := s.googleAccessToken(ctx, conn, creds)
	if err != nil {
		return nil, err
	}

	out := &GooglePropertyList{Connected: true}
	var gsc struct {
		SiteEntry []struct {
			SiteURL         string `json:"siteUrl"`
			PermissionLevel string `json:"permissionLevel"`
		} `json:"siteEntry"`
	}
	if err := s.googleGetJSON(ctx, s.gscSitesURL, token, &gsc); err == nil {
		for _, entry := range gsc.SiteEntry {
			out.GSC = append(out.GSC, seodto.PropertyOption{ID: entry.SiteURL, Label: entry.SiteURL})
		}
	}

	var admin struct {
		AccountSummaries []struct {
			DisplayName       string `json:"displayName"`
			PropertySummaries []struct {
				Property    string `json:"property"`
				DisplayName string `json:"displayName"`
			} `json:"propertySummaries"`
		} `json:"accountSummaries"`
	}
	if err := s.googleGetJSON(ctx, s.ga4AdminURL, token, &admin); err == nil {
		for _, account := range admin.AccountSummaries {
			for _, property := range account.PropertySummaries {
				id := strings.TrimPrefix(property.Property, "properties/")
				if id == "" {
					continue
				}
				label := strings.TrimSpace(property.DisplayName)
				if label == "" {
					label = id
				}
				out.GA4 = append(out.GA4, seodto.PropertyOption{ID: id, Label: label + "（" + id + "）"})
			}
		}
	}
	return out, nil
}

func (s *Service) loadGoogleCredentials(conn *seomodel.Connection) (googleCredentials, error) {
	if conn == nil || conn.CredentialCiphertext == "" {
		return googleCredentials{}, nil
	}
	plain, err := pkgcrypto.Decrypt(conn.CredentialCiphertext, s.cipherSecret)
	if err != nil {
		return googleCredentials{}, err
	}
	var creds googleCredentials
	if err := json.Unmarshal([]byte(plain), &creds); err != nil {
		return googleCredentials{}, err
	}
	return creds, nil
}

func (s *Service) encryptGoogleCredentials(creds googleCredentials) (string, error) {
	if creds.isZero() {
		return "", nil
	}
	return s.encrypt(creds)
}

func (s *Service) saveGoogleConnection(ctx context.Context, conn *seomodel.Connection, creds googleCredentials, status string) error {
	updated, err := s.saveGoogleConnectionCAS(ctx, conn, creds, status)
	if err != nil {
		return err
	}
	if !updated {
		return seoenums.Err(seoenums.ErrJobState)
	}
	return nil
}

func (s *Service) saveGoogleConnectionCAS(ctx context.Context, conn *seomodel.Connection, creds googleCredentials, status string) (bool, error) {
	cipherText, err := s.encryptGoogleCredentials(creds)
	if err != nil {
		return false, err
	}
	public := conn.PublicConfig
	if public == nil {
		public = seomodel.JSONMap{}
	}
	now := s.now()
	next := &seomodel.Connection{
		ID:                   conn.ID,
		Provider:             seoenums.ProviderGoogle,
		AccountEmail:         conn.AccountEmail,
		PublicConfig:         public,
		CredentialCiphertext: cipherText,
		Status:               status,
		TokenExpiresAt:       creds.expiryTime(),
		LastRefreshedAt:      &now,
		Version:              conn.Version,
	}
	updated, err := s.m.UpdateConnectionCAS(ctx, next)
	if err != nil {
		return false, err
	}
	if updated {
		conn.Version = next.Version
	}
	return updated, nil
}

func (s *Service) googleAccessToken(ctx context.Context, conn *seomodel.Connection, creds googleCredentials) (string, error) {
	if creds.AccessToken != "" && creds.AccessExpiry > s.now().Add(60*time.Second).Unix() {
		return creds.AccessToken, nil
	}
	if creds.RefreshToken == "" {
		return "", seoenums.Err(seoenums.ErrNotConnected)
	}
	clientID, _ := conn.PublicConfig["client_id"].(string)
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", creds.RefreshToken)
	form.Set("client_id", clientID)
	form.Set("client_secret", creds.ClientSecret)
	token, err := s.googleTokenRequest(ctx, form)
	if err != nil {
		return "", err
	}
	creds.AccessToken = token.AccessToken
	creds.AccessExpiry = s.now().Add(time.Duration(token.ExpiresIn) * time.Second).Unix()
	updated, err := s.saveGoogleConnectionCAS(ctx, conn, creds, seoenums.StatusConnected)
	if err != nil {
		return "", err
	}
	if !updated {
		// 并发期间连接可能已被断开或被其他请求刷新；重新读取绝不复活已清除的 refresh token。
		latest, rerr := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
		if rerr != nil {
			return "", rerr
		}
		if latest == nil {
			return "", seoenums.Err(seoenums.ErrNotConnected)
		}
		latestCreds, lerr := s.loadGoogleCredentials(latest)
		if lerr != nil {
			return "", lerr
		}
		if latestCreds.RefreshToken == "" {
			return "", seoenums.Err(seoenums.ErrNotConnected)
		}
		if latestCreds.AccessToken != "" && latestCreds.AccessExpiry > s.now().Add(60*time.Second).Unix() {
			return latestCreds.AccessToken, nil
		}
		return "", seoenums.Err(seoenums.ErrOAuthFail)
	}
	return creds.AccessToken, nil
}

func (s *Service) googleTokenRequest(ctx context.Context, form url.Values) (*googleTokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, seoenums.Err(seoenums.ErrOAuthFail)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, seoenums.Err(seoenums.ErrOAuthFail)
	}
	if resp.StatusCode >= 400 {
		return nil, seoenums.Err(seoenums.ErrOAuthFail)
	}
	var token googleTokenResponse
	if err := json.Unmarshal(body, &token); err != nil || token.AccessToken == "" {
		return nil, seoenums.Err(seoenums.ErrOAuthFail)
	}
	return &token, nil
}

func (s *Service) googleGetJSON(ctx context.Context, endpoint, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return seoenums.Err(seoenums.ErrOAuthFail)
	}
	return json.Unmarshal(body, out)
}
