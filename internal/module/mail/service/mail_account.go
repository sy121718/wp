package mailservice

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"

	"go_wp/pkg/crypto"
	"go_wp/pkg/i18n"
	"go_wp/pkg/mailer"
	mailprovider "go_wp/pkg/mailer/provider"
	"go_wp/pkg/pagination"
	"go_wp/pkg/seo"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
)

func (s *Service) CreateAccount(ctx context.Context, req *maildto.SaveAccountReq) (res *maildto.AccountItem, err error) {
	if req == nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if err = validateAccountReq(req, true); err != nil {
		return nil, err
	}
	if strings.EqualFold(normalizeProvider(req.Provider), "smtp") {
		if _, terr := mailprovider.CheckSMTPTarget(ctx, req.Host, req.Port, s.smtpAllowedHosts, s.smtpLookupIP); terr != nil {
			return nil, mailenums.Err(mailenums.ErrInvalidParam)
		}
	}
	cipher, err := s.encryptPassword(req.Password)
	if err != nil {
		return nil, err
	}
	purpose := normalizePurpose(req.Purpose)
	e := &mailmodel.MailAccountEntity{
		Name:           strings.TrimSpace(req.Name),
		Purpose:        purpose,
		FromEmail:      strings.TrimSpace(req.FromEmail),
		Provider:       normalizeProvider(req.Provider),
		Encryption:     normalizeEncryption(req.Encryption),
		Status:         mailmodel.AccountStatusEnabled,
		RatePerHour:    req.RatePerHour,
		DailyLimit:     req.DailyLimit,
		BounceBreakPct: req.BounceBreakPct,
		DomainGapSec:   req.DomainGapSec,
		PasswordCipher: &cipher,
	}
	if v := strings.TrimSpace(req.FromName); v != "" {
		e.FromName = &v
	}
	if v := strings.TrimSpace(req.ReplyTo); v != "" {
		e.ReplyTo = &v
	}
	if v := strings.TrimSpace(req.Host); v != "" {
		e.Host = &v
	}
	if req.Port > 0 {
		p := req.Port
		e.Port = &p
	}
	if v := strings.TrimSpace(req.Username); v != "" {
		e.Username = &v
	}

	if cfg, cerr := s.providerConfigOf(req); cerr != nil {
		return nil, cerr
	} else if cfg != nil {
		cipher, eerr := s.encryptConfig(cfg)
		if eerr != nil {
			return nil, eerr
		}
		if cipher != "" {
			e.ConfigCipher = &cipher
		}
	}
	if tok, terr := NewWebhookToken(); terr == nil {
		e.WebhookToken = &tok
	}
	e.IsDefault = true
	created, err := s.m.TryCreateDefaultAccount(ctx, e)
	if err != nil {
		return nil, err
	}
	if !created {
		e.IsDefault = false
		if err = s.m.CreateAccount(ctx, e); err != nil {
			return nil, err
		}
	}
	s.invalidateDefaultAccounts()
	return s.accountItemWithConfig(e), nil
}

func (s *Service) UpdateAccount(ctx context.Context, req *maildto.SaveAccountReq) (res *maildto.AccountItem, err error) {
	if req == nil || req.ID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if err = validateAccountReq(req, false); err != nil {
		return nil, err
	}
	existing, err := s.m.GetAccount(ctx, req.ID)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrAccountNotFound)
	}
	effectiveHost := strings.TrimSpace(req.Host)
	if effectiveHost == "" && existing.Host != nil {
		effectiveHost = strings.TrimSpace(*existing.Host)
	}
	effectivePort := req.Port
	if effectivePort == 0 && existing.Port != nil {
		effectivePort = *existing.Port
	}
	if strings.EqualFold(normalizeProvider(req.Provider), "smtp") {
		if effectiveHost == "" || effectivePort <= 0 {
			return nil, mailenums.Err(mailenums.ErrInvalidParam)
		}
		// 变更 SMTP Host/Port 时禁止静默沿用旧密码密文，防止将旧口令外发至攻击者控制服务器。
		oldHost := ""
		if existing.Host != nil {
			oldHost = strings.TrimSpace(*existing.Host)
		}
		oldPort := 0
		if existing.Port != nil {
			oldPort = *existing.Port
		}
		hasStoredPwd := existing.PasswordCipher != nil && strings.TrimSpace(*existing.PasswordCipher) != ""
		if hasStoredPwd && strings.TrimSpace(req.Password) == "" &&
			(!strings.EqualFold(effectiveHost, oldHost) || effectivePort != oldPort) {
			return nil, mailenums.Err(mailenums.ErrInvalidParam)
		}
		if _, terr := mailprovider.CheckSMTPTarget(ctx, effectiveHost, effectivePort, s.smtpAllowedHosts, s.smtpLookupIP); terr != nil {
			return nil, mailenums.Err(mailenums.ErrInvalidParam)
		}
	}
	fields := map[string]any{
		"name":             strings.TrimSpace(req.Name),
		"from_email":       strings.TrimSpace(req.FromEmail),
		"provider":         normalizeProvider(req.Provider),
		"encryption":       normalizeEncryption(req.Encryption),
		"rate_per_hour":    req.RatePerHour,
		"daily_limit":      req.DailyLimit,
		"bounce_break_pct": req.BounceBreakPct,
		"domain_gap_sec":   req.DomainGapSec,
		"from_name":        nullable(req.FromName),
		"reply_to":         nullable(req.ReplyTo),
		"host":             nullable(req.Host),
		"username":         nullable(req.Username),
		"update_time":      time.Now(),
	}
	if strings.TrimSpace(req.Purpose) != "" {
		fields["purpose"] = normalizePurpose(req.Purpose)
	}
	if strings.EqualFold(normalizeProvider(req.Provider), "smtp") {
		fields["host"] = effectiveHost
		fields["port"] = effectivePort
	} else if req.Port > 0 {
		fields["port"] = req.Port
	}
	if strings.TrimSpace(req.Password) != "" {
		cipher, cerr := s.encryptPassword(req.Password)
		if cerr != nil {
			return nil, cerr
		}
		fields["password_cipher"] = cipher
	}
	cfg, merr := s.mergeProviderConfig(ctx, req)
	if merr != nil {
		return nil, merr
	}
	if cfg != nil {
		cipher, cerr := s.encryptConfig(cfg)
		if cerr != nil {
			return nil, cerr
		}
		if cipher != "" {
			fields["config_cipher"] = cipher
		}
	}
	if err = s.m.UpdateAccountFields(ctx, req.ID, fields); err != nil {
		return nil, err
	}
	s.invalidateDefaultAccounts()
	e, err := s.m.GetAccount(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return s.accountItemWithConfig(e), nil
}

// GetAccount 与列表共用脱敏投影，只读取和解密指定账号。
func (s *Service) GetAccount(ctx context.Context, id uint64) (*maildto.AccountItem, error) {
	e, err := s.m.GetAccount(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, mailenums.Err(mailenums.ErrAccountNotFound)
	}
	if err != nil {
		return nil, err
	}
	return s.accountItemWithConfig(e), nil
}

func (s *Service) ListAccounts(ctx context.Context, purpose string) (res []*maildto.AccountItem, err error) {
	list, err := s.m.ListAccounts(ctx, purpose, false)
	if err != nil {
		return nil, err
	}
	res = make([]*maildto.AccountItem, 0, len(list))
	for _, e := range list {
		res = append(res, s.accountItemWithConfig(e))
	}
	return res, nil
}

func (s *Service) ListAccountsPage(ctx context.Context, purpose string, page, limit int) (res []*maildto.AccountItem, pg pagination.Page, err error) {
	total, err := s.m.CountAccounts(ctx, purpose, false)
	if err != nil {
		return nil, pg, err
	}
	pg = pagination.NewPage(total, page, limit)
	list, err := s.m.ListAccountsPage(ctx, purpose, false, pagination.PageOffset(pg.Page, pg.Limit), pg.Limit)
	if err != nil {
		return nil, pg, err
	}
	res = make([]*maildto.AccountItem, 0, len(list))
	for _, e := range list {
		res = append(res, s.accountItemWithConfig(e))
	}
	return res, pg, nil
}

func (s *Service) DeleteAccount(ctx context.Context, id uint64) (err error) {
	_, err = s.DeleteAccounts(ctx, &maildto.DeleteIDsReq{IDs: []uint64{id}})
	return err
}

// DeleteAccounts 整批原子删除发信账号：任一条不存在则整批拒绝，逐条原因进 data.items。
func (s *Service) DeleteAccounts(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error) {
	if req == nil || len(req.IDs) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	ids, ok := dedupIDs(req.IDs)
	if !ok || len(ids) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		rows, lerr := s.m.AccountsByIDsTx(ctx, tx, ids)
		if lerr != nil {
			return lerr
		}
		if missing := missingIDs(ids, rows, func(a *mailmodel.MailAccountEntity) uint64 { return a.ID }); len(missing) > 0 {
			return rejectBatch(len(ids), blockedIDs(missing, mailenums.ErrAccountNotFound))
		}
		var derr error
		deleted, derr = s.m.DeleteAccountsByIDsTx(ctx, tx, ids)
		if derr != nil {
			return derr
		}
		if deleted != int64(len(ids)) {
			return rejectBatch(len(ids), blockedIDs(ids, mailenums.ErrAccountNotFound))
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidateDefaultAccounts()
	return deleted, nil
}

func (s *Service) SetDefaultAccount(ctx context.Context, id uint64) (err error) {
	e, err := s.m.GetAccount(ctx, id)
	if err != nil {
		return mailenums.Err(mailenums.ErrAccountNotFound)
	}
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if cerr := s.m.ClearDefaultAccounts(ctx, tx, e.Purpose); cerr != nil {
			return cerr
		}
		return s.m.MarkAccountDefaultTx(ctx, tx, id)
	}); err != nil {
		return err
	}
	s.invalidateDefaultAccounts()
	return nil
}

func (s *Service) TestSend(ctx context.Context, req *maildto.TestSendReq) (res *maildto.TestSendResp, err error) {
	if req == nil || req.AccountID == 0 || strings.TrimSpace(req.ToEmail) == "" {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	sender, account, err := s.senderFor(ctx, req.AccountID)
	if err != nil {
		return nil, err
	}
	to := strings.TrimSpace(req.ToEmail)
	now := time.Now()

	message := &mailer.Message{To: []mailer.Address{{Email: to}}}
	if err := renderTestMail(s.renderer, message, req.Lang); err != nil {
		return nil, err
	}
	_, sendErr := sender.Send(ctx, message)
	res = &maildto.TestSendResp{To: to}
	if sendErr != nil {
		kind, msg := describeSendError(sendErr)
		res.OK = false
		res.ErrorKind = kind
		res.Error = msg
		_ = s.m.UpdateAccountFields(ctx, account.ID, map[string]any{
			"last_check_at":    now,
			"last_check_error": msg,
			"update_time":      now,
		})
		return res, nil
	}
	res.OK = true
	_ = s.m.UpdateAccountFields(ctx, account.ID, map[string]any{
		"last_check_at":    now,
		"last_check_error": nil,
		"update_time":      now,
	})
	return res, nil
}

// renderTestMail 渲染同一封测试邮件的三个 MIME 部分。
func renderTestMail(renderer MailRenderer, message *mailer.Message, lang string) error {
	if renderer == nil {
		return errors.New("邮件渲染端口未接线")
	}
	if strings.TrimSpace(lang) == "" {
		lang = i18n.GetDefaultLang()
	}
	parts := []struct {
		part string
		dest *string
	}{
		{"subject", &message.Subject},
		{"text", &message.Text},
		{"html", &message.HTML},
	}
	for _, part := range parts {
		content, err := renderer.TestMessage(lang, part.part)
		if err != nil {
			return err
		}
		*part.dest = content
	}
	return nil
}

func (s *Service) senderFor(ctx context.Context, accountID uint64) (sender mailer.Sender, account *mailmodel.MailAccountEntity, err error) {
	account, err = s.getAccountCached(ctx, accountID)
	if err != nil {
		return nil, nil, mailenums.Err(mailenums.ErrAccountNotFound)
	}
	if account.Status != mailmodel.AccountStatusEnabled {
		return nil, nil, mailenums.Err(mailenums.ErrAccountDisabled)
	}
	if strings.TrimSpace(account.FromEmail) == "" {
		return nil, nil, mailenums.Err(mailenums.ErrAccountIncomplete)
	}
	providerName := strings.ToLower(strings.TrimSpace(account.Provider))

	from := mailer.Address{Email: strings.TrimSpace(account.FromEmail)}
	if account.FromName != nil {
		from.Name = strings.TrimSpace(*account.FromName)
	}
	cfg := mailer.Config{
		Provider:   providerName,
		Encryption: account.Encryption,
		From:       from,
	}
	switch providerName {
	case "ses":
		// API 投递商：凭据来自加密的 config_cipher，不需要 SMTP 主机端口。
		_, pc := s.decryptConfigSecret(account)
		if pc == nil {
			return nil, nil, mailenums.Err(mailenums.ErrAccountIncomplete)
		}
		cfg.Region = strings.TrimSpace(pc.Region)
		cfg.AccessKey = strings.TrimSpace(pc.AccessKey)
		cfg.SecretKey = strings.TrimSpace(pc.SecretKey)
		cfg.Endpoint = strings.TrimSpace(pc.EndpointURL)
	default:
		if account.Host == nil || account.Port == nil {
			return nil, nil, mailenums.Err(mailenums.ErrAccountIncomplete)
		}
		password := ""
		if account.PasswordCipher != nil && *account.PasswordCipher != "" {
			plain, derr := crypto.Decrypt(*account.PasswordCipher, s.cipherSecret)
			if derr != nil {
				return nil, nil, mailenums.Err(mailenums.ErrCipherUnavailable)
			}
			password = plain
		}
		cfg.Host = strings.TrimSpace(*account.Host)
		cfg.Port = *account.Port
		cfg.AllowedHosts = s.smtpAllowedHosts
		cfg.LookupIP = s.smtpLookupIP
		if account.Username != nil {
			cfg.Username = strings.TrimSpace(*account.Username)
		}
		cfg.Password = password
	}

	sender, err = mailer.NewSender(cfg)
	if err != nil {
		return nil, nil, err
	}
	return sender, account, nil
}

func (s *Service) encryptPassword(plain string) (string, error) {
	if strings.TrimSpace(s.cipherSecret) == "" {
		return "", mailenums.Err(mailenums.ErrCipherSecretMissing)
	}
	return crypto.Encrypt(plain, s.cipherSecret)
}

func describeSendError(err error) (kind string, msg string) {
	e := mailer.AsError("smtp", err)
	if e == nil {
		return "", ""
	}
	msg = e.Message
	if e.Err != nil && msg == "" {
		msg = e.Err.Error()
	}
	return string(e.Kind), msg
}

// accountItemOf 只交非敏感事实；SES 区域与「是否已配置凭据」需解密 config，由 Service 包装补。
func accountItemOf(e *mailmodel.MailAccountEntity) *maildto.AccountItem {
	item := &maildto.AccountItem{
		ID:             e.ID,
		Name:           e.Name,
		Purpose:        e.Purpose,
		IsDefault:      e.IsDefault,
		CanSetDefault:  !e.IsDefault,
		FromEmail:      e.FromEmail,
		Provider:       e.Provider,
		Encryption:     e.Encryption,
		RatePerHour:    e.RatePerHour,
		DailyLimit:     e.DailyLimit,
		BounceBreakPct: e.BounceBreakPct,
		DomainGapSec:   e.DomainGapSec,
		Status:         e.Status,

		HasPassword: e.PasswordCipher != nil && *e.PasswordCipher != "",
		// API 投递商（SES）不用 SMTP 主机端口；只有 smtp 才按 Host/Port 判不完整。
		Incomplete: strings.ToLower(strings.TrimSpace(e.Provider)) != "ses" && (e.Host == nil || e.Port == nil),
	}
	if e.PauseReason != nil {
		item.PauseReason = *e.PauseReason
		item.CanResume = canResumeAccount(e)
	}
	if e.WebhookToken != nil && strings.TrimSpace(*e.WebhookToken) != "" {
		item.WebhookURL = seo.SiteBaseURL() + "/webhooks/mail/" + *e.WebhookToken
	}
	if e.FromName != nil {
		item.FromName = *e.FromName
	}
	if e.ReplyTo != nil {
		item.ReplyTo = *e.ReplyTo
	}
	if e.Host != nil {
		item.Host = *e.Host
	}
	if e.Port != nil {
		item.Port = *e.Port
	}
	if e.Username != nil {
		item.Username = *e.Username
	}
	if e.LastCheckAt != nil {
		item.LastCheckAt = e.LastCheckAt.Format(time.RFC3339)
	}
	if e.LastCheckError != nil {
		item.LastCheckError = *e.LastCheckError
	}
	return item
}

// accountItemWithConfig 在基础事实之上解密 config，补齐 SES 区域与「已配置」标识。
func (s *Service) accountItemWithConfig(e *mailmodel.MailAccountEntity) *maildto.AccountItem {
	item := accountItemOf(e)
	if _, cfg := s.decryptConfigSecret(e); cfg != nil {
		item.SESRegion = cfg.Region
		item.SNSTopicARN = cfg.SNSTopicARN
		item.HasConfig = strings.TrimSpace(cfg.AccessKey) != "" || strings.TrimSpace(cfg.WebhookKey) != ""
		if strings.ToLower(strings.TrimSpace(e.Provider)) == "ses" {
			// SES 账号完整 = 有区域 + 有 AccessKey（凭据解密得到）。
			item.Incomplete = strings.TrimSpace(cfg.Region) == "" || strings.TrimSpace(cfg.AccessKey) == ""
		}
	} else if strings.ToLower(strings.TrimSpace(e.Provider)) == "ses" {
		item.Incomplete = true
	}
	return item
}

func validateAccountReq(req *maildto.SaveAccountReq, creating bool) error {
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.FromEmail) == "" {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	// API 投递商（SES）不用 SMTP 主机端口；SMTP 新建时必须给主机与合法端口。
	// 出站策略边界：此处仅校验主机/端口格式与范围，不盲目拦截合法内网企业中继（如 RFC1918/回环地址）；
	// 生产环境的公网/内网出站目标授权须由部署层网络策略或管理员维护的中继白名单统一约束。
	if strings.EqualFold(normalizeProvider(req.Provider), "smtp") {
		if creating && strings.TrimSpace(req.Host) == "" {
			return mailenums.Err(mailenums.ErrAccountIncomplete)
		}
		if err := validateSMTPHost(req.Host); err != nil {
			return err
		}
		if creating {
			if req.Port < 1 || req.Port > 65535 {
				return mailenums.Err(mailenums.ErrInvalidParam)
			}
		} else if req.Port < 0 || req.Port > 65535 {
			return mailenums.Err(mailenums.ErrInvalidParam)
		}
	}
	return nil
}

// validateSMTPHost 做最小主机安全校验：拒空控制字符/空白/协议前缀/路径与认证分隔符。
func validateSMTPHost(raw string) error {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return mailenums.Err(mailenums.ErrInvalidParam)
		}
	}
	host := strings.TrimSpace(raw)
	if host == "" {
		return nil
	}
	if strings.Contains(host, "://") {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	for _, r := range host {
		if unicode.IsSpace(r) {
			return mailenums.Err(mailenums.ErrInvalidParam)
		}
	}
	if strings.ContainsAny(host, "/\\?#@") {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	// 仅允许合法 IPv6 字面量带冒号，其他 host:port 形态统一拒绝（端口须经 Port 字段传入）。
	ipCandidate := host
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		ipCandidate = host[1 : len(host)-1]
	}
	if strings.Contains(host, ":") && net.ParseIP(ipCandidate) == nil {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	return nil
}

func normalizePurpose(p string) string {
	if strings.TrimSpace(p) == mailmodel.AccountPurposeMarketing {
		return mailmodel.AccountPurposeMarketing
	}
	return mailmodel.AccountPurposeTransactional
}

func normalizeProvider(p string) string {
	if v := strings.TrimSpace(p); v != "" {
		return v
	}
	return "smtp"
}

func normalizeEncryption(e string) string {
	switch strings.TrimSpace(e) {
	case mailer.EncryptionNone:
		return mailer.EncryptionNone
	case mailer.EncryptionSSL:
		return mailer.EncryptionSSL
	default:
		return mailer.EncryptionStartTLS
	}
}

func nullable(v string) any {
	if s := strings.TrimSpace(v); s != "" {
		return s
	}
	return nil
}

func canResumeAccount(e *mailmodel.MailAccountEntity) bool {
	return e.Status == mailmodel.AccountStatusPaused && e.PauseReason != nil && strings.TrimSpace(*e.PauseReason) != ""
}

// ResumeAccount 人工恢复被风控暂停的账号（清空暂停原因、状态置启用）。
func (s *Service) ResumeAccount(ctx context.Context, id uint64) error {
	if id == 0 {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	account, err := s.m.GetAccount(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return mailenums.Err(mailenums.ErrAccountNotFound)
	}
	if err != nil {
		return err
	}
	if !canResumeAccount(account) {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	changed, err := s.m.ResumeAccount(ctx, id, time.Now())
	if err != nil {
		return err
	}
	if !changed {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	s.invalidateDefaultAccounts()
	return nil
}

func ListPageNumber(raw string) int {
	page, _ := pagination.ParsePageParams(raw, "")
	return page
}
