package paymentservice

import (
	"context"
	"errors"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/config"
	"go_wp/internal/module/order/contract"
	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
	mockdriver "go_wp/internal/module/payment/outbound/drivers/mock"
	"go_wp/pkg/cache"
	"go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
)

// Service 执行支付通道配置与资金状态迁移。
func releaseRuntime() bool {
	snap, err := config.Current()
	if err != nil || snap == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(snap.Server.Mode), "release")
}

const (
	paymentChannelCacheTTL      = 15 * time.Second
	paymentChannelCacheCapacity = 512
)

type Service struct {
	store    *model.Store
	ledger   ordercontract.PaymentLedger
	gateways map[string]outbound.Gateway
	secret   string

	channelCacheOnce sync.Once
	channelCache     *cache.LocalCache[string, model.Channel]
}

func newPaymentChannelCache() *cache.LocalCache[string, model.Channel] {
	return cache.NewLocalCache(cache.LocalOptions[string, model.Channel]{
		Capacity:        paymentChannelCacheCapacity,
		Shards:          4,
		TTL:             paymentChannelCacheTTL,
		MissingCapacity: paymentChannelCacheCapacity,
		MissingTTL:      paymentChannelCacheTTL,
	})
}

func (s *Service) ensureChannelCache() *cache.LocalCache[string, model.Channel] {
	s.channelCacheOnce.Do(func() {
		if s.channelCache == nil {
			s.channelCache = newPaymentChannelCache()
		}
	})
	return s.channelCache
}

// NewService 显式注入支付网关与订单账务端口。
func NewService(db *gorm.DB, ledger ordercontract.PaymentLedger, gateways map[string]outbound.Gateway, secret string) *Service {
	return &Service{store: model.NewStore(db), ledger: ledger, gateways: gateways, secret: secret, channelCache: newPaymentChannelCache()}
}

func (s *Service) invalidateChannelCache(projectID, code string) {
	s.ensureChannelCache().Delete(projectID + "\x00" + code)
}

func (s *Service) channelCached(ctx context.Context, projectID, code string) (model.Channel, error) {
	key := projectID + "\x00" + code
	ch, err := s.ensureChannelCache().Remember(ctx, key, func(loadCtx context.Context) (model.Channel, error) {
		var loaded model.Channel
		terr := s.store.Transaction(loadCtx, projectID, func(tx *gorm.DB) error {
			var cerr error
			loaded, cerr = s.store.ChannelTx(tx, projectID, code, false)
			return cerr
		})
		if errors.Is(terr, gorm.ErrRecordNotFound) {
			return model.Channel{}, cache.ErrNotFound
		}
		return loaded, terr
	})
	if errors.Is(err, cache.ErrNotFound) {
		return model.Channel{}, gorm.ErrRecordNotFound
	}
	return ch, err
}

func (s *Service) runtime(c model.Channel) (outbound.ChannelRuntimeConfig, error) {
	cfg := outbound.ChannelRuntimeConfig{ProjectID: c.ProjectID, ChannelID: c.ID, Code: c.Code, Mode: c.Mode, Public: c.PublicConfig, Secrets: map[string]string{}}
	if c.EncryptedSecrets != "" {
		plain, err := crypto.Decrypt(c.EncryptedSecrets, s.secret)
		if err != nil {
			return cfg, err
		}
		if err := json.Unmarshal([]byte(plain), &cfg.Secrets); err != nil {
			return cfg, err
		}
	}
	if c.Driver == "mock" {
		if releaseRuntime() || strings.TrimSpace(s.secret) == "" {
			return cfg, paymentenums.Err(paymentenums.Unavailable)
		}
		cfg.Secrets[mockdriver.SigningKeyName] = s.mockSigningKey(c)
	}
	return cfg, nil
}

// SaveChannel 校验通道配置，与审计记录原子提交。
func (s *Service) SaveChannel(ctx context.Context, in *paymentdto.ChannelWriteReq) error {
	if in == nil || in.ProjectID == "" || in.Code == "" || in.Title == "" || in.FeeRateBPS < 0 || in.FeeRateBPS > 10000 || in.FeeFixedCents < 0 || in.MinAmount < 0 || in.MaxAmount < 0 || (in.MaxAmount > 0 && in.MaxAmount < in.MinAmount) {
		return paymentenums.Err(paymentenums.Invalid)
	}
	if len(in.FieldKey) != len(in.FieldValue) {
		return paymentenums.Err(paymentenums.Invalid)
	}
	if len(in.FieldKey) > 0 {
		in.Values = make(map[string]string, len(in.FieldKey))
		for i, key := range in.FieldKey {
			in.Values[key] = in.FieldValue[i]
		}
	}
	if in.CurrencyList != "" {
		in.Currencies = strings.FieldsFunc(strings.ToUpper(in.CurrencyList), func(r rune) bool { return r == ',' || r == ' ' })
		for _, code := range in.Currencies {
			if !outbound.KnownCurrency(code) {
				return paymentenums.Err(paymentenums.Invalid)
			}
		}
	}
	if _, err := uuid.Parse(in.ProjectID); err != nil || strings.ContainsFunc(in.Code, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') }) {
		return paymentenums.Err(paymentenums.Invalid)
	}
	if strings.EqualFold(in.Driver, "mock") && releaseRuntime() {
		return paymentenums.Err(paymentenums.Unavailable)
	}
	g := s.gateways[in.Driver]
	if g == nil {
		return paymentenums.Err(paymentenums.Invalid)
	}
	if err := s.store.Transaction(ctx, in.ProjectID, func(tx *gorm.DB) error {
		old, err := s.store.ChannelTx(tx, in.ProjectID, in.Code, true)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if old.ID != "" && old.Driver != in.Driver {
			return paymentenums.Err(paymentenums.Conflict)
		}
		cfg, err := s.runtime(old)
		if err != nil {
			return err
		}
		public := map[string]any{}
		changed := false
		endpointChanged := false
		for _, field := range g.Spec().Fields {
			value := strings.TrimSpace(in.Values[field.Key])
			if field.Secret {
				if strings.TrimSpace(s.secret) == "" {
					return paymentenums.Err(paymentenums.Unavailable)
				}
				if value != "" && value != "********" {
					cfg.Secrets[field.Key] = value
					changed = true
				}
				continue
			}
			if value == "" {
				value = field.Default
			}
			public[field.Key] = value
			if isEndpointConfigKey(field.Key) {
				oldVal, _ := old.PublicConfig[field.Key].(string)
				if strings.TrimSpace(oldVal) != "" && !strings.EqualFold(strings.TrimSpace(oldVal), value) {
					endpointChanged = true
				}
			}
		}
		// 修改外部网关端点地址时禁止静默沿用旧密文凭据，防止把已有签名密钥外发到新主机。
		if endpointChanged && old.EncryptedSecrets != "" && !changed {
			return paymentenums.Err(paymentenums.Invalid)
		}
		if in.Enabled {
			if err := g.ValidateConfig(public, cfg.Secrets); err != nil {
				return paymentenums.Err(paymentenums.Invalid)
			}
		}
		cipher := old.EncryptedSecrets
		if changed {
			raw, err := json.Marshal(cfg.Secrets)
			if err != nil {
				return err
			}
			cipher, err = crypto.Encrypt(string(raw), s.secret)
			if err != nil {
				return err
			}
		}
		now := time.Now()
		row := model.Channel{ID: old.ID, ProjectID: in.ProjectID, Code: in.Code, Driver: in.Driver, Title: in.Title, Description: in.Description, IconURL: in.IconURL, Enabled: in.Enabled, Mode: in.Mode, Sort: in.Sort, SupportedCurrencies: in.Currencies, MinAmount: in.MinAmount, MaxAmount: in.MaxAmount, FeeRateBPS: in.FeeRateBPS, FeeFixedCents: in.FeeFixedCents, PublicConfig: public, EncryptedSecrets: cipher, CreateTime: old.CreateTime, UpdateTime: now}
		if row.ID == "" {
			row.ID, row.CreateTime = uuid.NewString(), now
		}
		if row.Mode == "" || in.Driver == "mock" {
			row.Mode = "sandbox"
		}
		if row.SupportedCurrencies == nil {
			row.SupportedCurrencies = []string{}
		}
		if err := s.store.SaveChannelTx(tx, &row); err != nil {
			return err
		}
		return s.store.AppendSettingAuditTx(tx, &model.SettingAuditLog{ID: uuid.NewString(), ProjectID: in.ProjectID, Module: "payment", SettingKey: "channel:" + in.Code, NewValue: "updated", OperatorID: in.OperatorID, OperatorName: in.OperatorName, CreateTime: now})
	}); err != nil {
		return err
	}
	s.invalidateChannelCache(in.ProjectID, in.Code)
	return nil
}

func available(c model.Channel, currency string, amount int64) bool {
	if !c.Enabled || amount < c.MinAmount || (c.MaxAmount != 0 && amount > c.MaxAmount) {
		return false
	}
	if len(c.SupportedCurrencies) == 0 {
		return true
	}
	for _, code := range c.SupportedCurrencies {
		if strings.EqualFold(currency, code) {
			return true
		}
	}
	return false
}

// CheckoutChannels 在访客身份与所属站点已确认时，附带足以支付当前报价的本人礼品卡。
func (s *Service) CheckoutChannels(ctx context.Context, q *paymentdto.AvailableQuery, site string, user uint64, cards giftcardcontract.Reader) ([]paymentdto.AvailableChannel, error) {
	channels, err := s.ListAvailableChannels(ctx, q)
	if err != nil || !q.GiftCard || cards == nil || site == "" || user == 0 {
		return channels, err
	}
	choices, err := cards.Choices(ctx, q.ProjectID, site, user, q.Currency, q.AmountMinor)
	if err != nil {
		return nil, err
	}
	for _, item := range choices {
		channels = append(channels, paymentdto.AvailableChannel{Code: giftcardcontract.MethodPrefix + item.ID, Driver: "giftcard", Title: item.Name, ActionMode: paymentdto.ActionNone})
	}
	return channels, nil
}

// ListAvailableChannels 按工程、币种和订单金额筛选可选通道。
func (s *Service) ListAvailableChannels(ctx context.Context, q *paymentdto.AvailableQuery) ([]paymentdto.AvailableChannel, error) {
	if q == nil || q.ProjectID == "" || q.AmountMinor < 0 || !outbound.KnownCurrency(q.Currency) {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	rows, err := s.store.Channels(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}
	result := make([]paymentdto.AvailableChannel, 0, len(rows))
	for _, c := range rows {
		g := s.gateways[c.Driver]
		if g == nil || !available(c, q.Currency, q.AmountMinor) || !countryAllowed(c, q.Country) {
			continue
		}
		ch := paymentdto.AvailableChannel{Code: c.Code, Driver: c.Driver, Title: c.Title, Description: c.Description, IconURL: c.IconURL, ActionMode: g.Spec().ActionMode}
		if c.Driver == "mock" {
			if flow, _ := c.PublicConfig["flow"].(string); flow == "instant" {
				ch.ActionMode = paymentdto.ActionNone
			}
		}
		if iframe, ok := g.(outbound.IframeGateway); ok && ch.ActionMode == "iframe_sdk" {
			cfg, err := s.runtime(c)
			if err != nil {
				continue
			}
			action, err := iframe.Iframe(ctx, cfg)
			if err != nil || action == nil || outbound.ValidateAction(c.Driver, *action) != nil {
				continue
			}
			ch.IframeJSURL, ch.ClientToken, ch.SDKParams = action.ScriptURL, action.ClientToken, action.SDKParams
		}
		result = append(result, ch)
	}
	return result, nil
}

func isEndpointConfigKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	return strings.Contains(k, "url") || strings.Contains(k, "endpoint") || strings.Contains(k, "host")
}

func countryAllowed(channel model.Channel, country string) bool {
	if channel.Driver != "cod" {
		return true
	}
	allowed, _ := channel.PublicConfig["allowed_countries"].(string)
	if allowed == "" {
		return true
	}
	for _, code := range strings.FieldsFunc(allowed, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		if strings.EqualFold(code, country) {
			return true
		}
	}
	return false
}
