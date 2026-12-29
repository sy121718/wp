package userservice

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	mailcontract "go_wp/internal/module/mail/contract"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/crypto"
	"go_wp/pkg/logger"
	"go_wp/pkg/risk"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/utils"
)

const birthdayLayout = "2006-01-02"

const (
	minPageSize = 1
	maxPageSize = 200
)

const displayTimeLayout = "2006-01-02 15:04"

func formatTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return "—"
	}
	return t.Format(displayTimeLayout)
}

var allowedProfileVisibility = map[string]struct{}{
	"public":  {},
	"members": {},
	"private": {},
}

func (s *Service) GetAccount(ctx context.Context, userID uint64) (res *userdto.AccountResp, err error) {
	if userID == 0 {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	u, gerr := s.m.GetByID(ctx, userID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, userenums.Err(userenums.ErrUserNotFound)
		}
		return nil, gerr
	}

	res = &userdto.AccountResp{
		UserID:            u.ID,
		Username:          u.Username,
		Email:             u.Email,
		EmailVerified:     u.EmailVerifiedAt != nil,
		DisplayName:       deref(u.DisplayName),
		Avatar:            upload.StorageURL(deref(u.Avatar)),
		Status:            u.Status,
		RegisteredAt:      utils.NewJSONTimePtr(u.RegisteredAt),
		LastLoginTime:     utils.NewJSONTimePtr(u.LastLoginTime),
		LastLoginIP:       deref(u.LastLoginIP),
		LastLoginLocation: deref(u.LastLoginLocation),
	}
	if u.Nickname != nil {
		res.Nickname = *u.Nickname
	}

	if s.pm != nil {
		p, perr := s.pm.GetByUserID(ctx, userID)
		if perr != nil {
			return nil, perr
		}
		if p != nil {
			res.ProfileLocale = deref(p.Locale)
			res.ProfileTimezone = deref(p.Timezone)
			res.FirstName = deref(p.FirstName)
			res.LastName = deref(p.LastName)
			res.Gender = p.Gender
			if p.Birthday != nil {
				res.Birthday = p.Birthday.Format(birthdayLayout)
			}
			res.Bio = deref(p.Bio)
			res.Website = deref(p.Website)
			res.Country = deref(p.Country)
			res.Province = deref(p.Province)
			res.City = deref(p.City)
			res.Address = deref(p.Address)
			res.Postcode = deref(p.Postcode)
			res.Phone = deref(p.Phone)
			res.Company = deref(p.Company)
		}
	}
	if s.prefm != nil {
		pref, xerr := s.prefm.GetByUserID(ctx, userID)
		if xerr != nil {
			return nil, xerr
		}
		if pref != nil {
			res.Theme = deref(pref.Theme)
			res.Locale = deref(pref.Locale)
			res.Timezone = deref(pref.Timezone)
			res.PageSize = pref.PageSize
			res.EmailNotify = pref.EmailNotify
			res.SmsNotify = pref.SmsNotify
			res.ProfileVisibility = pref.ProfileVisibility
			res.ShowOnline = pref.ShowOnline
		} else {

			res.PageSize = 20
			res.EmailNotify = true
			res.ShowOnline = true
			res.ProfileVisibility = "public"
		}
	}
	return res, nil
}

const (
	maxEmailLen            = 100
	maxNicknameRunes       = 60
	maxDisplayNameRunes    = 250
	maxBcryptPasswordBytes = 72
)

func isValidBareEmail(raw string) bool {
	if raw == "" || len(raw) > maxEmailLen || strings.ContainsAny(raw, " \t\r\n<>") {
		return false
	}
	addr, err := mail.ParseAddress(raw)
	return err == nil && addr.Address == raw && addr.Name == ""
}

func exceedsRunes(s string, max int) bool {
	return len([]rune(strings.TrimSpace(s))) > max
}

func validateProfileFields(req *userdto.UpdateProfileReq) error {
	if req.Gender < 0 || req.Gender > 2 {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	if exceedsRunes(req.FirstName, 60) ||
		exceedsRunes(req.LastName, 60) ||
		exceedsRunes(req.Website, 255) ||
		exceedsRunes(req.Locale, 16) ||
		exceedsRunes(req.Timezone, 64) ||
		exceedsRunes(req.Country, 64) ||
		exceedsRunes(req.Province, 64) ||
		exceedsRunes(req.City, 64) ||
		exceedsRunes(req.Address, 255) ||
		exceedsRunes(req.Postcode, 20) ||
		exceedsRunes(req.Phone, 20) ||
		exceedsRunes(req.Company, 100) {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	return nil
}

func (s *Service) UpdateProfile(ctx context.Context, req *userdto.UpdateProfileReq) (err error) {
	if req == nil || req.UserID == 0 {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	nickname := strings.TrimSpace(req.Nickname)
	if nickname != "" {
		if n := len([]rune(nickname)); n > maxNicknameRunes {
			return userenums.Err(userenums.ErrUsernameTooLong)
		}
	}
	if err = validateProfileFields(req); err != nil {
		return err
	}

	var birthday *time.Time
	if b := strings.TrimSpace(req.Birthday); b != "" {
		t, perr := time.Parse(birthdayLayout, b)
		if perr != nil {
			return userenums.Err(userenums.ErrInvalidParam)
		}
		birthday = &t
	}

	now := time.Now()

	profile := &usermodel.UserProfileEntity{
		UserID:     req.UserID,
		FirstName:  optString(req.FirstName),
		LastName:   optString(req.LastName),
		Gender:     req.Gender,
		Birthday:   birthday,
		Bio:        optString(req.Bio),
		Website:    optString(req.Website),
		Locale:     optString(req.Locale),
		Timezone:   optString(req.Timezone),
		Country:    optString(req.Country),
		Province:   optString(req.Province),
		City:       optString(req.City),
		Address:    optString(req.Address),
		Postcode:   optString(req.Postcode),
		Phone:      optString(req.Phone),
		Company:    optString(req.Company),
		UpdateTime: &now,
	}
	fields := map[string]any{
		"nickname":    optString(nickname),
		"update_time": now,
	}

	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.PatchTx(ctx, tx, req.UserID, fields); uerr != nil {
			return uerr
		}
		if s.pm == nil {
			return nil
		}
		return s.pm.UpsertTx(ctx, tx, profile)
	})
}

func (s *Service) UpdatePreference(ctx context.Context, req *userdto.UpdatePreferenceReq) (err error) {
	if req == nil || req.UserID == 0 {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	if req.PageSize < minPageSize || req.PageSize > maxPageSize {
		return userenums.Err(userenums.ErrPageSizeInvalid)
	}
	if exceedsRunes(req.Theme, 64) || exceedsRunes(req.Locale, 16) || exceedsRunes(req.Timezone, 64) {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	vis := strings.TrimSpace(req.ProfileVisibility)
	if vis == "" {
		vis = "public"
	}
	if _, ok := allowedProfileVisibility[vis]; !ok {
		return userenums.Err(userenums.ErrProfileVisibilityInvalid)
	}
	if s.prefm == nil {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	now := time.Now()
	return s.prefm.Upsert(ctx, &usermodel.UserPreferenceEntity{
		UserID:            req.UserID,
		Theme:             optString(req.Theme),
		Locale:            optString(req.Locale),
		Timezone:          optString(req.Timezone),
		PageSize:          req.PageSize,
		EmailNotify:       req.EmailNotify,
		SmsNotify:         req.SmsNotify,
		ProfileVisibility: vis,
		ShowOnline:        req.ShowOnline,
		UpdateTime:        &now,
	})
}

func (s *Service) ChangePassword(ctx context.Context, req *userdto.ChangePasswordReq) (err error) {
	if req == nil || req.UserID == 0 {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	if len(req.NewPassword) < minPasswordLen {
		return userenums.Err(userenums.ErrPasswordTooShort)
	}
	if len(req.NewPassword) > maxBcryptPasswordBytes {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	if len(req.OldPassword) > maxBcryptPasswordBytes {
		return userenums.Err(userenums.ErrOldPasswordWrong)
	}
	u, gerr := s.m.GetByID(ctx, req.UserID)
	if gerr != nil {
		return userenums.Err(userenums.ErrUserNotFound)
	}
	if strings.TrimSpace(u.Password) == "" {

		return userenums.Err(userenums.ErrPasswordLoginUnavailable)
	}
	if cerr := crypto.ComparePasswordContext(ctx, []byte(u.Password), []byte(req.OldPassword)); cerr != nil {
		if errors.Is(cerr, context.Canceled) || errors.Is(cerr, context.DeadlineExceeded) {
			return cerr
		}
		return userenums.Err(userenums.ErrOldPasswordWrong)
	}
	if req.OldPassword == req.NewPassword {
		return userenums.Err(userenums.ErrNewPasswordSame)
	}
	// bcrypt 放在事务外执行，避免持行锁做慢哈希。
	hashed, herr := crypto.HashPasswordContext(ctx, req.NewPassword, bcrypt.DefaultCost)
	if herr != nil {
		return herr
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		rows, lerr := s.m.LockByIDsTx(ctx, tx, []uint64{req.UserID})
		if lerr != nil {
			return lerr
		}
		if len(rows) != 1 {
			return userenums.Err(userenums.ErrUserNotFound)
		}
		if rows[0].Password != u.Password {
			return userenums.Err(userenums.ErrOldPasswordWrong)
		}
		if uerr := s.m.PatchTx(ctx, tx, req.UserID, map[string]any{
			"password":    string(hashed),
			"update_time": time.Now(),
		}); uerr != nil {
			return uerr
		}
		// 事务提交前撤销会话：Redis 失败时回滚新口令，保持数据库与既有会话一致。
		return s.RevokeAllSessions(ctx, req.UserID)
	})
}

const passwordResetTemplate = "password_reset"

func (s *Service) RequestPasswordReset(ctx context.Context, req *userdto.PasswordResetReqRequest) (err error) {
	if req == nil || strings.TrimSpace(req.Email) == "" {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	email := strings.TrimSpace(req.Email)
	e, ferr := s.m.GetByEmail(ctx, email)
	if ferr != nil || e.Status != usermodel.UserStatusActive {

		return nil
	}

	plainKey, hashKey, kerr := newActivationKey()
	if kerr != nil {
		return kerr
	}
	expires := time.Now().Add(activationTTL)
	if uerr := s.m.PatchTx(ctx, s.m.DB(ctx), e.ID, map[string]any{
		"activation_key":        hashKey,
		"activation_expires_at": expires,
		"update_time":           time.Now(),
	}); uerr != nil {
		return uerr
	}
	if s.mail == nil {
		return nil
	}
	_, sendErr := s.mail.SendTransactional(ctx, &mailcontract.SendInput{
		TemplateKey: passwordResetTemplate,
		Locale:      req.Locale,
		To:          e.Email,
		Vars: map[string]any{
			"name":           displayName(e),
			"code":           plainKey,
			"expire_minutes": int(activationTTL / time.Minute),
		},
	})

	if sendErr != nil {
		logger.Scene("user").With("userId", e.ID).Error(sendErr, "发送密码重置邮件失败")
	}
	return nil
}

func (s *Service) ResetPassword(ctx context.Context, req *userdto.ResetPasswordReq) (err error) {
	if req == nil || strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.Key) == "" {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	if len(req.NewPassword) < minPasswordLen {
		return userenums.Err(userenums.ErrPasswordTooShort)
	}
	if len(req.NewPassword) > maxBcryptPasswordBytes {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	email := strings.TrimSpace(req.Email)
	expectedKeyHash := crypto.Sha256(strings.ToUpper(strings.TrimSpace(req.Key)))

	// bcrypt 放在事务外执行，避免持行锁做慢哈希。
	hashed, herr := crypto.HashPasswordContext(ctx, req.NewPassword, bcrypt.DefaultCost)
	if herr != nil {
		return herr
	}

	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, ferr := s.m.GetByEmailForUpdateTx(ctx, tx, email)
		if ferr != nil {
			return userenums.Err(userenums.ErrActivationInvalid)
		}
		if e.ActivationKey == nil || *e.ActivationKey != expectedKeyHash {
			return userenums.Err(userenums.ErrActivationInvalid)
		}
		now := time.Now()
		if e.ActivationExpiresAt != nil && now.After(*e.ActivationExpiresAt) {
			return userenums.Err(userenums.ErrActivationInvalid)
		}
		if e.Status != usermodel.UserStatusActive {
			return userenums.Err(userenums.ErrActivationInvalid)
		}
		if uerr := s.m.PatchTx(ctx, tx, e.ID, map[string]any{
			"password":              string(hashed),
			"activation_key":        nil,
			"activation_expires_at": nil,
			"login_failure_count":   0,
			"locked_until_time":     nil,
			"update_time":           now,
		}); uerr != nil {
			return uerr
		}
		// 在事务提交前吊销全部既有会话：会话存储故障时回滚数据库改密与验证码消费，允许原请求安全重试。
		// 与 Login 的行锁串行化：旧密码并发登录要么先落会话被此处吊销，要么后读到新密码哈希被拒绝。
		if rerr := s.RevokeAllSessions(ctx, e.ID); rerr != nil {
			return rerr
		}
		return nil
	})
}

const (
	// 随机高熵访客初始密码（22 位字母数字 ≈ 129 bit 熵），配合 bcrypt.MinCost 避免结账事务内 CPU 阻塞。
	guestAccountPasswordLen = 22

	guestUsernameMaxLen = 24

	guestAccountTemplate = "guest_account"
)

var _ usercontract.GuestAccountProvisioner = (*Service)(nil)

func (s *Service) LookupGuestAccount(ctx context.Context, email string) (userID uint64, found bool, err error) {
	addr := strings.TrimSpace(email)
	if addr == "" {
		return 0, false, nil
	}
	e, gerr := s.m.GetByEmail(ctx, addr)
	if gerr != nil && !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return 0, false, gerr
	}
	if gerr == nil && e != nil && e.ID != 0 {
		return e.ID, true, nil
	}
	return 0, false, nil
}

func (s *Service) EnsureGuestAccount(ctx context.Context, in *usercontract.GuestAccountInput) (res *usercontract.GuestAccountResult, err error) {
	res, err = s.ensureGuestAccountOn(ctx, nil, in)
	if err != nil {
		return nil, err
	}

	if res.PendingMail != nil {
		res.PasswordMailed = s.sendGuestAccountMailOf(ctx, res.PendingMail)
		res.PendingMail = nil
	}
	return res, nil
}

func (s *Service) EnsureGuestAccountTx(ctx context.Context, tx *gorm.DB, in *usercontract.GuestAccountInput) (res *usercontract.GuestAccountResult, err error) {
	return s.ensureGuestAccountOn(ctx, tx, in)
}

func (s *Service) SendGuestAccountMail(ctx context.Context, mail *usercontract.GuestAccountMail) error {
	if mail == nil {
		return nil
	}
	if s.sendGuestAccountMailOf(ctx, mail) {
		return nil
	}
	return errors.New("初始密码邮件未受理")
}

func (s *Service) ensureGuestAccountOn(ctx context.Context, tx *gorm.DB, in *usercontract.GuestAccountInput) (res *usercontract.GuestAccountResult, err error) {
	if in == nil {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	email := strings.TrimSpace(in.Email)
	if email == "" {
		return nil, userenums.Err(userenums.ErrEmailRequired)
	}
	if !strings.Contains(email, "@") || len(email) < 3 {
		return nil, userenums.Err(userenums.ErrEmailInvalid)
	}

	existing, gerr := s.findUserByEmail(ctx, tx, email)
	if gerr != nil && !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, gerr
	}
	if gerr == nil && existing != nil && existing.ID != 0 {
		return &usercontract.GuestAccountResult{
			UserID: existing.ID, Username: existing.Username, Created: false,
		}, nil
	}

	password, perr := newGuestPassword()
	if perr != nil {
		return nil, perr
	}
	// 仅随机高熵访客密码使用 MinCost（2^129 不可暴力破解），消除下单事务内的 ~60ms CPU 阻塞；
	// 用户自设密码路径仍保持 bcrypt.DefaultCost。
	hashed, herr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if herr != nil {
		return nil, herr
	}
	now := time.Now()
	e := &usermodel.UserEntity{
		Username: s.uniqueGuestUsernameOn(ctx, tx, email),
		Email:    email,
		Password: string(hashed),

		Status:       usermodel.UserStatusActive,
		RegisteredAt: &now,
	}
	if name := strings.TrimSpace(in.Name); name != "" {
		nick := truncateRunes(name, 60)
		disp := truncateRunes(name, 250)
		e.Nickname = &nick
		e.DisplayName = &disp
	}
	if ip := strings.TrimSpace(in.RegisterIP); ip != "" {
		e.RegisterIP = &ip
	}
	if tx != nil {
		if spErr := tx.SavePoint("sp_guest_user").Error; spErr != nil {
			return nil, spErr
		}
	}
	if err = s.createUser(ctx, tx, e); err != nil {
		if tx != nil {
			if rbErr := tx.RollbackTo("sp_guest_user").Error; rbErr != nil {
				joined := errors.Join(err, rbErr)
				logger.Scene("user").Error(joined, "回滚访客创建保存点失败")
				return nil, joined
			}
		}
		if again, aerr := s.findUserByEmail(ctx, tx, email); aerr == nil && again != nil && again.ID != 0 {
			return &usercontract.GuestAccountResult{
				UserID: again.ID, Username: again.Username, Created: false,
			}, nil
		}
		return nil, err
	}
	if perr := s.saveGuestProfile(ctx, tx, e.ID, in, now); perr != nil {
		if tx != nil {
			if rbErr := tx.RollbackTo("sp_guest_user").Error; rbErr != nil {
				joined := errors.Join(perr, rbErr)
				logger.Scene("user").Error(joined, "回滚访客资料保存点失败")
				return nil, joined
			}
		}
		return nil, perr
	}

	return &usercontract.GuestAccountResult{
		UserID: e.ID, Username: e.Username, Created: true,

		PendingMail: &usercontract.GuestAccountMail{
			Email: email, Name: displayName(e), Username: e.Username,
			Password: password, Locale: in.Locale, SiteName: strings.TrimSpace(in.SiteName),
		},
	}, nil
}

func (s *Service) saveGuestProfile(ctx context.Context, tx *gorm.DB, userID uint64, in *usercontract.GuestAccountInput, now time.Time) error {
	if s.pm == nil || in == nil || userID == 0 {
		return nil
	}
	firstName, lastName := splitGuestName(in.Name)
	address := joinBillingAddress(in.District, in.Address)
	profile := &usermodel.UserProfileEntity{
		UserID:     userID,
		FirstName:  optTruncatedString(firstName, 60),
		LastName:   optTruncatedString(lastName, 60),
		Locale:     optTruncatedString(in.Locale, 16),
		Country:    optTruncatedString(in.Country, 64),
		Province:   optTruncatedString(in.Province, 64),
		City:       optTruncatedString(in.City, 64),
		Address:    optTruncatedString(address, 255),
		Postcode:   optTruncatedString(in.Postcode, 20),
		Phone:      optTruncatedString(in.Phone, 20),
		UpdateTime: &now,
	}
	if profile.FirstName == nil && profile.LastName == nil && profile.Locale == nil &&
		profile.Country == nil && profile.Province == nil && profile.City == nil &&
		profile.Address == nil && profile.Postcode == nil && profile.Phone == nil {
		return nil
	}
	if tx != nil {
		return s.pm.UpsertTx(ctx, tx, profile)
	}
	return s.pm.Upsert(ctx, profile)
}

func splitGuestName(raw string) (first, last string) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", ""
	}
	if i := strings.IndexAny(v, " \t"); i > 0 {
		return strings.TrimSpace(v[:i]), strings.TrimSpace(v[i+1:])
	}
	return v, ""
}

func joinBillingAddress(district, address string) string {
	d := strings.TrimSpace(district)
	a := strings.TrimSpace(address)
	if d == "" {
		return a
	}
	if a == "" {
		return d
	}
	if strings.Contains(a, d) {
		return a
	}
	return d + " " + a
}

func truncateRunes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func optTruncatedString(raw string, max int) *string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil
	}
	v = truncateRunes(v, max)
	return &v
}

func (s *Service) findUserByEmail(ctx context.Context, tx *gorm.DB, email string) (*usermodel.UserEntity, error) {
	if tx != nil {
		return s.m.GetByEmailTx(ctx, tx, email)
	}
	return s.m.GetByEmail(ctx, email)
}

func (s *Service) createUser(ctx context.Context, tx *gorm.DB, e *usermodel.UserEntity) error {
	if tx != nil {
		return s.m.CreateTx(ctx, tx, e)
	}
	return s.m.Create(ctx, e)
}

func (s *Service) sendGuestAccountMailOf(ctx context.Context, mail *usercontract.GuestAccountMail) bool {
	if s.mail == nil || mail == nil {
		return false
	}
	to := strings.TrimSpace(mail.Email)
	if to == "" || strings.TrimSpace(mail.Password) == "" {
		return false
	}
	name := strings.TrimSpace(mail.Name)
	if name == "" {
		name = mail.Username
	}
	siteName := strings.TrimSpace(mail.SiteName)
	if siteName == "" {
		siteName = s.siteName
	}
	_, err := s.mail.SendTransactional(ctx, &mailcontract.SendInput{
		TemplateKey: guestAccountTemplate,
		Locale:      mail.Locale,
		To:          to,
		Vars: map[string]any{
			"name":      name,
			"username":  mail.Username,
			"password":  mail.Password,
			"site_name": siteName,
		},
	})
	return err == nil
}

func (s *Service) uniqueGuestUsernameOn(ctx context.Context, tx *gorm.DB, email string) string {
	base := sanitizeUsername(strings.SplitN(email, "@", 2)[0])
	if base == "" {
		base = "user"
	}
	if len(base) > guestUsernameMaxLen {
		base = base[:guestUsernameMaxLen]
	}
	if !s.usernameTaken(ctx, tx, base) {
		return base
	}
	for i := 0; i < 6; i++ {
		suffix, rerr := randomGuestToken(4)
		if rerr != nil {
			break
		}
		candidate := base + "_" + suffix
		if !s.usernameTaken(ctx, tx, candidate) {
			return candidate
		}
	}

	return fmt.Sprintf("%s_%d", base, time.Now().UnixNano()%1000000)
}

func (s *Service) usernameTaken(ctx context.Context, tx *gorm.DB, username string) bool {
	var err error
	if tx != nil {
		_, err = s.m.GetByUsernameTx(ctx, tx, username)
	} else {
		_, err = s.m.GetByUsername(ctx, username)
	}
	return err == nil
}

func sanitizeUsername(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func newGuestPassword() (string, error) {
	return randomGuestToken(guestAccountPasswordLen)
}

func randomGuestToken(n int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out), nil
}

const (
	activationKeyLen = 8

	activationTTL = 30 * time.Minute

	minPasswordLen = 8

	registerVerifyTemplate = "register_verify"

	welcomeTemplate = "welcome"
)

func (s *Service) Register(ctx context.Context, req *userdto.RegisterReq) (res *userdto.RegisterResp, err error) {
	if req == nil {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	username := strings.TrimSpace(req.Username)
	email := strings.TrimSpace(req.Email)
	if err = validateRegister(username, email, req.Password); err != nil {
		return nil, err
	}
	if exceedsRunes(req.Nickname, maxNicknameRunes) {
		return nil, userenums.Err(userenums.ErrUsernameTooLong)
	}

	if err := s.checkVisitorAuth(ctx, risk.Register, risk.Subject{Project: req.ProjectID, Site: req.SiteID, Session: req.GuestKey, Account: email}, req.Host, req.RegisterIP, req.ChallengeToken); err != nil {
		return nil, err
	}
	exists, err := s.m.CountByExistence(ctx, username, email, 0)
	if err != nil {
		return nil, err
	}
	if exists > 0 {

		if _, eerr := s.m.GetByUsername(ctx, username); eerr == nil {
			return nil, userenums.Err(userenums.ErrUsernameTaken)
		}
		return nil, userenums.Err(userenums.ErrEmailTaken)
	}

	plainKey, hashKey, err := newActivationKey()
	if err != nil {
		return nil, err
	}
	hashed, err := crypto.HashPasswordContext(ctx, req.Password, bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	expires := now.Add(activationTTL)
	e := &usermodel.UserEntity{
		Username:            username,
		Email:               email,
		Password:            string(hashed),
		Status:              usermodel.UserStatusPending,
		ActivationKey:       &hashKey,
		ActivationExpiresAt: &expires,
		RegisteredAt:        &now,
	}
	if nick := strings.TrimSpace(req.Nickname); nick != "" {
		e.Nickname = &nick
	}
	if ip := strings.TrimSpace(req.RegisterIP); ip != "" {
		e.RegisterIP = &ip
	}
	if loc := strings.TrimSpace(req.RegisterLocation); loc != "" {
		e.RegisterLocation = &loc
	}
	if err = s.m.Create(ctx, e); err != nil {
		return nil, err
	}

	res = &userdto.RegisterResp{
		UserID: e.ID, Username: username, Email: email, Status: e.Status,
	}

	// 注册已落库；邮件端口故障只影响回执的投递事实，不回滚注册。
	res.MailQueued, _ = s.sendVerifyMail(ctx, email, username, req.Nickname, plainKey, req.Locale)
	return res, nil
}

func (s *Service) ActivateEmail(ctx context.Context, req *userdto.ActivateEmailReq) (res *userdto.ActivateResp, err error) {
	if req == nil || strings.TrimSpace(req.Key) == "" {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	key := strings.ToUpper(strings.TrimSpace(req.Key))
	e, err := s.m.GetByActivationKey(ctx, crypto.Sha256(key))
	if err != nil {
		return nil, userenums.Err(userenums.ErrActivationInvalid)
	}
	if e.Status != usermodel.UserStatusPending {
		return nil, userenums.Err(userenums.ErrActivationInvalid)
	}
	if e.ActivationExpiresAt != nil && time.Now().After(*e.ActivationExpiresAt) {
		return nil, userenums.Err(userenums.ErrActivationInvalid)
	}
	now := time.Now()
	if uerr := s.m.PatchTx(ctx, s.m.DB(ctx), e.ID, map[string]any{
		"status":            usermodel.UserStatusActive,
		"email_verified_at": now,

		"activation_key":        nil,
		"activation_expires_at": nil,
		"update_time":           now,
	}); uerr != nil {
		return nil, uerr
	}

	s.sendWelcomeMail(ctx, e.Email, displayName(e), req.Locale)
	return &userdto.ActivateResp{UserID: e.ID, Username: e.Username}, nil
}

func (s *Service) ResendActivation(ctx context.Context, req *userdto.ResendActivationReq) (err error) {
	if req == nil || strings.TrimSpace(req.Email) == "" {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	e, err := s.m.GetByEmail(ctx, strings.TrimSpace(req.Email))
	if err != nil {
		return userenums.Err(userenums.ErrUserNotFound)
	}
	if e.Status != usermodel.UserStatusPending {

		return userenums.Err(userenums.ErrActivationInvalid)
	}
	plainKey, hashKey, err := newActivationKey()
	if err != nil {
		return err
	}
	expires := time.Now().Add(activationTTL)
	if uerr := s.m.PatchTx(ctx, s.m.DB(ctx), e.ID, map[string]any{
		"activation_key":        hashKey,
		"activation_expires_at": expires,
		"update_time":           time.Now(),
	}); uerr != nil {
		return uerr
	}
	// 重发只报告端口是否可用，不披露地址受抑制与否。
	_, err = s.sendVerifyMail(ctx, e.Email, e.Username, displayName(e), plainKey, req.Locale)
	return err
}

func (s *Service) sendVerifyMail(ctx context.Context, email, username, nickname, code, locale string) (bool, error) {
	if s.mail == nil {
		return false, userenums.Err(userenums.ErrMailUnavailable)
	}
	outcome, err := s.mail.SendTransactional(ctx, &mailcontract.SendInput{
		TemplateKey: registerVerifyTemplate,
		Locale:      locale,
		To:          email,
		Vars: map[string]any{
			"name":           utils.FirstNonEmpty(nickname, username),
			"code":           code,
			"expire_minutes": int(activationTTL / time.Minute),
		},
	})
	if err != nil || outcome == nil {
		if err != nil {
			logger.Scene("user").Error(err, "发送验证邮件失败")
		} else {
			logger.Scene("user").Warn("发送验证邮件未返回回执")
		}
		return false, userenums.Err(userenums.ErrMailUnavailable)
	}
	return outcome.Queued && !outcome.Suppressed, nil
}

func (s *Service) sendWelcomeMail(ctx context.Context, email, name, locale string) {
	if s.mail == nil {
		return
	}
	if _, err := s.mail.SendTransactional(ctx, &mailcontract.SendInput{
		TemplateKey: welcomeTemplate,
		Locale:      locale,
		To:          email,
		Vars:        map[string]any{"name": name, "site_name": s.siteName},
	}); err != nil {
		logger.Scene("user").With("err", err).Warn("发送欢迎邮件失败")
	}
}

func newActivationKey() (plain, hash string, err error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, activationKeyLen)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	b := make([]byte, activationKeyLen)
	for i := range buf {
		b[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	plain = string(b)
	return plain, crypto.Sha256(plain), nil
}

func validateRegister(username, email, password string) error {
	if username == "" {
		return userenums.Err(userenums.ErrUsernameRequired)
	}
	if len([]rune(username)) < 3 {
		return userenums.Err(userenums.ErrUsernameTooShort)
	}
	if len([]rune(username)) > 32 {
		return userenums.Err(userenums.ErrUsernameTooLong)
	}
	if email == "" {
		return userenums.Err(userenums.ErrEmailRequired)
	}
	if !isValidBareEmail(email) {
		return userenums.Err(userenums.ErrEmailInvalid)
	}
	if len(password) < minPasswordLen {
		return userenums.Err(userenums.ErrPasswordTooShort)
	}
	if len(password) > maxBcryptPasswordBytes {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	return nil
}

func displayName(e *usermodel.UserEntity) string {
	if e.Nickname != nil && strings.TrimSpace(*e.Nickname) != "" {
		return strings.TrimSpace(*e.Nickname)
	}
	return e.Username
}
