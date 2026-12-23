package mailservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"net/url"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/crypto"
	mailprovider "go_wp/pkg/mailer/provider"
)

// ProviderConfig 是 API 投递商（SES 等）的额外参数，加密存 config_cipher。
type ProviderConfig struct {
	Region      string `json:"region,omitempty"`
	AccessKey   string `json:"accessKey,omitempty"`
	SecretKey   string `json:"secretKey,omitempty"`
	SNSTopicARN string `json:"snsTopicArn,omitempty"`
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
	if cfg.SNSTopicARN != "" && !mailprovider.ValidSNSTopic(cfg.SNSTopicARN, cfg.Region) {
		return "", mailenums.Err(mailenums.ErrInvalidParam)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return crypto.Encrypt(string(raw), s.cipherSecret)
}

// HasCipherSecret 报告本进程是否配置了应用级密钥（app.secret）。
//
// 邮件账号的 SMTP 口令 / SES 密钥都要用它加密后落库：没有密钥时保存一定失败，
// 页面据此在顶部直接引导，而不是让运营点一次保存才吃 500。
func (s *Service) HasCipherSecret() bool {
	return s != nil && strings.TrimSpace(s.cipherSecret) != ""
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

// validateSESEndpointURL 校验自定义 SES 端点必须为合法 https URL，禁止明文 http 泄漏凭据与邮件内容。
func validateSESEndpointURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	return nil
}

// providerConfigOf 是新建账号时按 provider 组装投递商配置；SMTP 返回 nil。
func (s *Service) providerConfigOf(req *maildto.SaveAccountReq) (*ProviderConfig, error) {
	if strings.ToLower(strings.TrimSpace(req.Provider)) == "ses" {
		if strings.TrimSpace(req.SESRegion) == "" || strings.TrimSpace(req.SESAccessKey) == "" ||
			strings.TrimSpace(req.SESSecretKey) == "" {
			return nil, mailenums.Err(mailenums.ErrAccountIncomplete)
		}
		if err := validateSESEndpointURL(req.SESEndpointURL); err != nil {
			return nil, err
		}
		var topic string
		if req.SNSTopicARN != nil {
			topic = strings.TrimSpace(*req.SNSTopicARN)
		}
		return &ProviderConfig{
			SNSTopicARN: topic,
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

// mergeProviderConfig 更新账号时把提交的非空字段合并进已存的加密配置，
// 避免「只改其它字段、密钥留空」把已有凭据覆盖成空。全部未提交返回 nil（不动配置）。
// 变更 SES EndpointURL 时要求重新提供 SecretKey，防止把已存密钥外泄到自定义端点。
func (s *Service) mergeProviderConfig(ctx context.Context, req *maildto.SaveAccountReq) (*ProviderConfig, error) {
	hasSES := strings.TrimSpace(req.SESRegion) != "" || strings.TrimSpace(req.SESAccessKey) != "" ||
		strings.TrimSpace(req.SESSecretKey) != "" || strings.TrimSpace(req.SESEndpointURL) != ""
	hasKey := strings.TrimSpace(req.WebhookKey) != ""
	if !hasSES && !hasKey && req.SNSTopicARN == nil {
		return nil, nil
	}
	acc, err := s.m.GetAccount(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	_, existing := s.decryptConfigSecret(acc)
	if existing == nil {
		if acc.ConfigCipher != nil && *acc.ConfigCipher != "" {
			return nil, mailenums.Err(mailenums.ErrAccountIncomplete)
		}
		existing = &ProviderConfig{}
	}
	incomingRegion := strings.TrimSpace(req.SESRegion)
	if incomingRegion != "" {
		if !mailprovider.IsValidSESRegion(incomingRegion) {
			return nil, mailenums.Err(mailenums.ErrInvalidParam)
		}
		if existing.Region != "" && !strings.EqualFold(incomingRegion, strings.TrimSpace(existing.Region)) &&
			existing.SecretKey != "" && strings.TrimSpace(req.SESSecretKey) == "" {
			return nil, mailenums.Err(mailenums.ErrInvalidParam)
		}
	}
	incomingEndpoint := strings.TrimSpace(req.SESEndpointURL)
	if incomingEndpoint != "" {
		if err := validateSESEndpointURL(incomingEndpoint); err != nil {
			return nil, err
		}
		if !strings.EqualFold(incomingEndpoint, strings.TrimSpace(existing.EndpointURL)) &&
			existing.SecretKey != "" && strings.TrimSpace(req.SESSecretKey) == "" {
			return nil, mailenums.Err(mailenums.ErrInvalidParam)
		}
	}
	merge := func(old, incoming string) string {
		if v := strings.TrimSpace(incoming); v != "" {
			return v
		}
		return old
	}
	topic := existing.SNSTopicARN
	if req.SNSTopicARN != nil {
		topic = strings.TrimSpace(*req.SNSTopicARN)
	}
	return &ProviderConfig{
		SNSTopicARN: topic,
		Region:      merge(existing.Region, req.SESRegion),
		AccessKey:   merge(existing.AccessKey, req.SESAccessKey),
		SecretKey:   merge(existing.SecretKey, req.SESSecretKey),
		EndpointURL: merge(existing.EndpointURL, req.SESEndpointURL),
		WebhookKey:  merge(existing.WebhookKey, req.WebhookKey),
	}, nil
}
