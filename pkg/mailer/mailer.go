package mailer

import (
	"context"
	"fmt"
	"net"

	"go_wp/pkg/mailer/provider"
)

type (
	Address = provider.Address

	Attachment = provider.Attachment

	Message = provider.Message

	Result = provider.Result

	Sender = provider.Sender

	MemorySender = provider.MemorySender

	Error = provider.Error

	Kind = provider.Kind

	SMTPConfig = provider.SMTPConfig
)

const (
	KindTemporary     = provider.KindTemporary
	KindPermanent     = provider.KindPermanent
	KindConfiguration = provider.KindConfiguration
)

const (
	EncryptionNone     = provider.EncryptionNone
	EncryptionSSL      = provider.EncryptionSSL
	EncryptionStartTLS = provider.EncryptionStartTLS
)

type Config struct {
	Provider   string
	Host       string
	Port       int
	Username   string
	Password   string
	Encryption string
	From       Address

	// SMTP 出站策略（与保存/测试连接/worker 发送共用 CheckSMTPTarget）。
	AllowedHosts []string
	LookupIP     func(ctx context.Context, host string) ([]net.IPAddr, error)

	// API 投递商（SES）的额外参数；SMTP 忽略。
	Region    string
	AccessKey string
	SecretKey string
	Endpoint  string
}

func NewSender(cfg Config) (Sender, error) {
	switch cfg.Provider {
	case "", "smtp":
		return provider.NewSMTPSender(provider.SMTPConfig{
			Host:         cfg.Host,
			Port:         cfg.Port,
			Username:     cfg.Username,
			Password:     cfg.Password,
			Encryption:   cfg.Encryption,
			From:         cfg.From,
			AllowedHosts: cfg.AllowedHosts,
			LookupIP:     cfg.LookupIP,
		})
	case "ses":
		return provider.NewSESSender(provider.SESConfig{
			Region:    cfg.Region,
			AccessKey: cfg.AccessKey,
			SecretKey: cfg.SecretKey,
			Endpoint:  cfg.Endpoint,
			From:      cfg.From,
		})
	case "memory":
		return provider.NewMemorySender(), nil
	}
	return nil, fmt.Errorf("不支持的邮件发送方式: %s", cfg.Provider)
}

// NewMemorySender 返回测试用内存邮件发送器（对标 laravel/go mailtest）。
func NewMemorySender() *MemorySender {
	return provider.NewMemorySender()
}

func AsError(providerName string, err error) *Error { return provider.AsError(providerName, err) }

func Send(ctx context.Context, s Sender, msg *Message) (*Result, error) {
	if s == nil {
		return nil, &Error{Kind: KindConfiguration, Message: "发送器未初始化"}
	}
	return s.Send(ctx, msg)
}

// NoticeOutcome 区分提供方接收、明确未发送和结果未知；accepted不代表最终送达。
type NoticeOutcome struct {
	State             string
	FailureKind       string
	ProviderMessageID string
	Retryable         bool
}
