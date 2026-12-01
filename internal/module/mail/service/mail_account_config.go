package mailservice

import (
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/crypto"
)

// ProviderConfig 是 API 投递商（SES 等）的额外参数，加密存 config_cipher。
type ProviderConfig struct {
	Region      string `json:"region,omitempty"`
	AccessKey   string `json:"accessKey,omitempty"`
	SecretKey   string `json:"secretKey,omitempty"`
	WebhookKey  string `json:"webhookKey,omitempty"`
	EndpointURL string `json:"endpointUrl,omitempty"`
	Domain      string `json:"domain,omitempty"`
	Selector    string `json:"selector,omitempty"`
}

// encryptConfig 把投递商配置序列化后加密。
func (s *Service) encryptConfig(cfg *ProviderConfig) (string, error) {
	if cfg == nil {
		return "", nil
	}
	if strings.TrimSpace(s.cipherSecret) == "" {
		return "", errors.New("未配置加密密钥，无法保存投递商配置")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return crypto.Encrypt(string(raw), s.cipherSecret)
}

// decryptConfigSecret 解出账号的投递商配置（含 webhook 密钥）；解不出时返回空配置而不报错，
// 因为纯 SMTP 账号本来就没有 config_cipher。
func (s *Service) decryptConfigSecret(acc *mailmodel.MailAccountEntity) (webhookKey string, cfg *ProviderConfig) {
	if acc == nil || acc.ConfigCipher == nil || strings.TrimSpace(*acc.ConfigCipher) == "" ||
		strings.TrimSpace(s.cipherSecret) == "" {
		return "", nil
	}
	plain, err := crypto.Decrypt(*acc.ConfigCipher, s.cipherSecret)
	if err != nil {
		return "", nil
	}
	out := &ProviderConfig{}
	if uerr := json.Unmarshal([]byte(plain), out); uerr != nil {
		return "", nil
	}
	return out.WebhookKey, out
}

// providerConfigOf 是新建账号时按 provider 组装投递商配置；SMTP 返回 nil。
func (s *Service) providerConfigOf(req *maildto.SaveAccountReq) (*ProviderConfig, error) {
	if strings.ToLower(strings.TrimSpace(req.Provider)) == "ses" {
		if strings.TrimSpace(req.SESRegion) == "" || strings.TrimSpace(req.SESAccessKey) == "" ||
			strings.TrimSpace(req.SESSecretKey) == "" {
			return nil, mailenums.Err(mailenums.ErrAccountIncomplete)
		}
		return &ProviderConfig{
			Region:      strings.TrimSpace(req.SESRegion),
			AccessKey:   strings.TrimSpace(req.SESAccessKey),
			SecretKey:   strings.TrimSpace(req.SESSecretKey),
			EndpointURL: strings.TrimSpace(req.SESEndpointURL),
			WebhookKey:  strings.TrimSpace(req.WebhookKey),
		}, nil
	}
	if strings.TrimSpace(req.WebhookKey) != "" {
		// SMTP 账号也允许配置 webhook 密钥（外部巡检探针/未来扩展）。
		return &ProviderConfig{WebhookKey: strings.TrimSpace(req.WebhookKey)}, nil
	}
	return nil, nil
}

// providerConfigFromUpdate 是更新账号时的部分配置：只更新已提交的字段，未提交返回 nil。
func (s *Service) providerConfigFromUpdate(req *maildto.SaveAccountReq) *ProviderConfig {
	hasSES := strings.TrimSpace(req.SESRegion) != "" || strings.TrimSpace(req.SESAccessKey) != "" ||
		strings.TrimSpace(req.SESSecretKey) != "" || strings.TrimSpace(req.SESEndpointURL) != ""
	hasKey := strings.TrimSpace(req.WebhookKey) != ""
	if !hasSES && !hasKey {
		return nil
	}
	return &ProviderConfig{
		Region:      strings.TrimSpace(req.SESRegion),
		AccessKey:   strings.TrimSpace(req.SESAccessKey),
		SecretKey:   strings.TrimSpace(req.SESSecretKey),
		EndpointURL: strings.TrimSpace(req.SESEndpointURL),
		WebhookKey:  strings.TrimSpace(req.WebhookKey),
	}
}
