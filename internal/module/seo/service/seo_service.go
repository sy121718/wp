package seoservice

import (
	"context"
	"strings"

	"gorm.io/gorm"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	"go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
)

// Service 是 SEO/流量外部连接的设置服务；P1 只做凭据保存与能力探测。
type Service struct {
	m            *seomodel.Model
	cipherSecret string
}

// NewService 构造服务；cipherSecret 为空时拒绝保存密钥。
func NewService(db *gorm.DB, cipherSecret string) *Service {
	return &Service{m: seomodel.New(db), cipherSecret: cipherSecret}
}

type googleSecret struct {
	ClientSecret string `json:"client_secret"`
}

type dataForSEOSecret struct {
	Password string `json:"api_password"`
}

// GoogleSettings 返回 Google OAuth 客户端配置和连接状态。
func (s *Service) GoogleSettings(ctx context.Context) (*seodto.GoogleSettingsPageResp, error) {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return nil, err
	}
	resp := &seodto.GoogleSettingsPageResp{}
	if conn == nil {
		return resp, nil
	}
	resp.ClientID, _ = conn.PublicConfig["client_id"].(string)
	resp.HasSecret = conn.CredentialCiphertext != ""
	resp.Status = conn.Status
	resp.Configured = resp.ClientID != "" && resp.HasSecret
	return resp, nil
}

// SaveGoogleClient 保存客户端 ID/密钥；密钥留空表示不改已保存值。
func (s *Service) SaveGoogleClient(ctx context.Context, req *seodto.GoogleClientReq) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrProviderInvalid)
	}
	existing, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return err
	}
	credential := ""
	if existing != nil {
		credential = existing.CredentialCiphertext
	}
	if plain := strings.TrimSpace(req.ClientSecret); plain != "" {
		credential, err = s.encrypt(googleSecret{ClientSecret: plain})
		if err != nil {
			return err
		}
	}
	status := seoenums.StatusDisconnected
	if strings.TrimSpace(req.ClientID) != "" && credential != "" {
		status = seoenums.StatusConfigured
	}
	return s.m.UpsertConnection(ctx, &seomodel.Connection{
		Provider:             seoenums.ProviderGoogle,
		PublicConfig:         seomodel.JSONMap{"client_id": strings.TrimSpace(req.ClientID)},
		CredentialCiphertext: credential,
		Status:               status,
	})
}

// DataForSEOSettings 返回 DataForSEO 凭据状态。
func (s *Service) DataForSEOSettings(ctx context.Context) (*seodto.DataForSEOSettingsPageResp, error) {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderDataForSEO)
	if err != nil {
		return nil, err
	}
	resp := &seodto.DataForSEOSettingsPageResp{}
	if conn == nil {
		return resp, nil
	}
	resp.Login, _ = conn.PublicConfig["login"].(string)
	resp.HasSecret = conn.CredentialCiphertext != ""
	resp.Status = conn.Status
	resp.Configured = resp.Login != "" && resp.HasSecret
	return resp, nil
}

// SaveDataForSEO 保存 DataForSEO 凭据；密码留空表示不改已保存值。
func (s *Service) SaveDataForSEO(ctx context.Context, req *seodto.DataForSEOReq) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrProviderInvalid)
	}
	existing, err := s.m.GetConnection(ctx, seoenums.ProviderDataForSEO)
	if err != nil {
		return err
	}
	credential := ""
	if existing != nil {
		credential = existing.CredentialCiphertext
	}
	if plain := strings.TrimSpace(req.Password); plain != "" {
		credential, err = s.encrypt(dataForSEOSecret{Password: plain})
		if err != nil {
			return err
		}
	}
	status := seoenums.StatusDisconnected
	if strings.TrimSpace(req.Login) != "" && credential != "" {
		status = seoenums.StatusConfigured
	}
	return s.m.UpsertConnection(ctx, &seomodel.Connection{
		Provider:             seoenums.ProviderDataForSEO,
		PublicConfig:         seomodel.JSONMap{"login": strings.TrimSpace(req.Login)},
		CredentialCiphertext: credential,
		Status:               status,
	})
}

// Extensions 返回 pg_trgm/vector/zhparser/pg_jieba 的安装与可用状态。
func (s *Service) Extensions(ctx context.Context) (*seodto.ExtensionsPageResp, error) {
	names := []string{"pg_trgm", "vector", "zhparser", "pg_jieba"}
	installed, err := s.m.ListInstalledExtensions(ctx, names)
	if err != nil {
		return nil, err
	}
	available, err := s.m.ListAvailableExtensions(ctx, names)
	if err != nil {
		return nil, err
	}
	installedBy := make(map[string]string, len(installed))
	for _, row := range installed {
		installedBy[row.Extname] = row.Extversion
	}
	availableBy := make(map[string]string, len(available))
	for _, row := range available {
		availableBy[row.Extname] = row.DefaultVersion
	}
	resp := &seodto.ExtensionsPageResp{
		Rows:         make([]seodto.ExtensionRow, 0, len(names)),
		InstallCmd:   "scripts/init-db-extensions.sh --apply --with-pgvector --with-zhparser --with-pg-jieba",
		CheckCommand: "scripts/init-db-extensions.sh --check",
	}
	for _, name := range names {
		installedVersion := installedBy[name]
		resp.Rows = append(resp.Rows, seodto.ExtensionRow{
			Name:      name,
			Installed: installedVersion,
			Available: availableBy[name],
			Enabled:   installedVersion != "",
		})
	}
	resp.Enhanced = installedBy["vector"] != ""
	return resp, nil
}

func (s *Service) encrypt(value any) (string, error) {
	if strings.TrimSpace(s.cipherSecret) == "" {
		return "", seoenums.Err(seoenums.ErrNoCipher)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return crypto.Encrypt(string(raw), s.cipherSecret)
}
