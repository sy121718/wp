package userservice

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/crypto"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

const customerDefaultPageSize = 20

// CreateCustomer 由运营在后台直接建站内客户账号：
//
//	· 邮箱必填且唯一，用户名缺省从邮箱本地部分派生（重名自动追加序号）；
//	· 密码留空则由服务端生成一次性口令，明文只出现在本次回执里；
//	· 后台建的账号直接置为已激活（不发激活邮件 —— 运营当场要把口令转交给客户）。
func (s *Service) CreateCustomer(ctx context.Context, req *userdto.CustomerCreateReq) (*userdto.CustomerCreateResp, error) {
	if req == nil {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		return nil, userenums.Err(userenums.ErrEmailRequired)
	}
	if !isValidBareEmail(email) {
		return nil, userenums.Err(userenums.ErrEmailInvalid)
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		username = customerUsernameFromEmail(email)
	}
	if len([]rune(username)) < 3 {
		return nil, userenums.Err(userenums.ErrUsernameTooShort)
	}
	if len([]rune(username)) > 32 {
		return nil, userenums.Err(userenums.ErrUsernameTooLong)
	}

	password := req.Password
	generated := false
	if password == "" {
		generated = true
		raw, err := randomCustomerPassword()
		if err != nil {
			return nil, err
		}
		password = raw
	} else if len(password) < minPasswordLen {
		return nil, userenums.Err(userenums.ErrPasswordTooShort)
	} else if len(password) > maxBcryptPasswordBytes {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}

	dispName := strings.TrimSpace(req.DisplayName)
	if len([]rune(dispName)) > maxDisplayNameRunes {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}

	unique, err := s.uniqueCustomerUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	username = unique

	exists, err := s.m.CountByExistence(ctx, username, email, 0)
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, userenums.Err(userenums.ErrEmailTaken)
	}

	hashed, err := crypto.HashPasswordContext(ctx, password, bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	e := &usermodel.UserEntity{
		Username:        username,
		Email:           email,
		Password:        string(hashed),
		Status:          usermodel.UserStatusActive,
		EmailVerifiedAt: &now,
		RegisteredAt:    &now,
	}
	if dispName != "" {
		nick := truncateRunes(dispName, maxNicknameRunes)
		disp := dispName
		e.DisplayName, e.Nickname = &disp, &nick
	}
	if meta := customerMetadata(req.Phone, req.Remark); meta != nil {
		e.Metadata = meta
	}
	if err := s.m.Create(ctx, e); err != nil {
		return nil, err
	}
	return &userdto.CustomerCreateResp{
		CustomerID: e.ID, Username: username, Email: email,
		Password: password, Generated: generated,
	}, nil
}

// customerUsernameFromEmail 从邮箱本地部分派生候选用户名，只保留字母数字与 . _ -。
func customerUsernameFromEmail(email string) string {
	local := email
	if at := strings.Index(email, "@"); at > 0 {
		local = email[:at]
	}
	var b strings.Builder
	for _, r := range local {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.', r == '_', r == '-':
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len([]rune(out)) < 3 {
		out = "cust" + out
	}
	if len([]rune(out)) > 32 {
		out = string([]rune(out)[:32])
	}
	return out
}

// uniqueCustomerUsername 在重名时追加 -2、-3…（上限 50 次，仍冲突则交给唯一约束拒绝）。
func (s *Service) uniqueCustomerUsername(ctx context.Context, base string) (string, error) {
	for i := 0; i <= 50; i++ {
		candidate := base
		if i > 0 {
			candidate = base + "-" + strconv.Itoa(i+1)
		}
		if _, err := s.m.GetByUsername(ctx, candidate); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return candidate, nil
			}
			return "", err
		}
	}
	return "", userenums.Err(userenums.ErrUsernameTaken)
}

// randomCustomerPassword 生成 16 位口令（大小写字母 + 数字），满足最少 8 位策略。
func randomCustomerPassword() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	var b strings.Builder
	for i := 0; i < 16; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String(), nil
}

// customerMetadata 把手机号与备注放进 users.metadata（表上没有独立列）。
// 两者都为空时返回 nil —— 不写一个空对象上去。
func customerMetadata(phone, remark string) usermodel.JSONMap {
	meta := usermodel.JSONMap{}
	if phone = strings.TrimSpace(phone); phone != "" {
		meta["phone"] = phone
	}
	if remark = strings.TrimSpace(remark); remark != "" {
		meta["remark"] = remark
	}
	if len(meta) == 0 {
		return nil
	}
	return meta
}

func (s *Service) ListCustomers(ctx context.Context, req *userdto.CustomerListReq) (res *userdto.CustomerListResp, err error) {
	if req == nil {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	if req.RegisteredFrom != nil && req.RegisteredTo != nil && req.RegisteredFrom.Time().After(req.RegisteredTo.Time()) {

		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	limit, offset := pagination.NormalizeLimitOffset(req.Limit, req.Offset, customerDefaultPageSize, usercontract.CustomerMaxPageSize)
	if req.Page > 0 {
		offset = pagination.PageOffset(req.Page, limit)
	}

	now := time.Now()
	filter := usermodel.UserFilter{
		Keyword:        req.Keyword,
		Status:         req.Status,
		EmailVerified:  customerEmailVerifiedFilter(req.EmailVerified),
		RegisteredFrom: req.RegisteredFrom.TimePtr(),
		RegisteredTo:   req.RegisteredTo.TimePtr(),
		LockedOnly:     req.LockedOnly,

		UserIDs: req.UserIDs,
		Now:     now,
		Offset:  offset,
		Limit:   limit,
	}
	list, total, lerr := s.m.List(ctx, filter)
	if lerr != nil {
		return nil, lerr
	}
	page := req.Page
	if page > 0 {
		if effective := pagination.ClampPage(page, limit, total); effective != page {
			page = effective
			if total > 0 {
				filter.Offset = pagination.PageOffset(page, limit)
				if list, total, lerr = s.m.List(ctx, filter); lerr != nil {
					return nil, lerr
				}
			}
		}
	}
	counters, cerr := s.m.CountCustomers(ctx, now)
	if cerr != nil {
		return nil, cerr
	}
	res = &userdto.CustomerListResp{Pagination: pagination.NewPage(total, page, limit),
		List:  make([]*userdto.CustomerResp, 0, len(list)),
		Total: total,
		Counters: userdto.CustomerCounters{
			Total:      counters.Total,
			Active:     counters.Active,
			Disabled:   counters.Disabled,
			Pending:    counters.Pending,
			Locked:     counters.Locked,
			Verified:   counters.Verified,
			Unverified: counters.Unverified,
		},
	}
	if req.Page > 0 {
		res.Page, res.Limit = page, limit
	}
	for _, e := range list {
		res.List = append(res.List, toCustomerResp(e, now))
	}
	return res, nil
}

func (s *Service) GetCustomer(ctx context.Context, customerID uint64) (res *userdto.CustomerResp, err error) {
	if customerID == 0 {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	e, gerr := s.m.GetByID(ctx, customerID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, userenums.Err(userenums.ErrUserNotFound)
		}
		return nil, gerr
	}
	if e == nil {
		return nil, userenums.Err(userenums.ErrUserNotFound)
	}
	return toCustomerResp(e, time.Now()), nil
}

func (s *Service) SetCustomerStatus(ctx context.Context, req *userdto.CustomerStatusReq) (res *userdto.CustomerStatusResp, err error) {
	if req == nil || req.CustomerID == 0 {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	switch req.Status {
	case usermodel.UserStatusActive, usermodel.UserStatusDisabled:
	default:
		return nil, userenums.Err(userenums.ErrCustomerStatusInvalid)
	}
	e, gerr := s.m.GetByID(ctx, req.CustomerID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, userenums.Err(userenums.ErrUserNotFound)
		}
		return nil, gerr
	}
	if e == nil {
		return nil, userenums.Err(userenums.ErrUserNotFound)
	}
	// 待激活账号尚未完成邮箱验证，禁止后台直接改状态绕过验证并遗留有效激活码。
	if e.Status == usermodel.UserStatusPending {
		return nil, facing.WithStatus(userenums.Err(userenums.ErrCustomerStatusInvalid), http.StatusConflict)
	}
	if e.Status != req.Status {
		if err = s.m.SetStatus(ctx, req.CustomerID, req.Status); err != nil {
			return nil, err
		}

		if req.Status == usermodel.UserStatusDisabled {

			if rerr := s.RevokeAllSessions(ctx, req.CustomerID); rerr != nil {
				logger.Scene("user").With("user_id", req.CustomerID).Error(rerr,
					"停用账号后撤销会话失败（状态已更新，需人工清理残留会话）")
			}
		}
	}

	// 「这次启用还是停用」是业务结论，由 service 判定。
	msgKey := userenums.MsgCustomerDisabled
	if req.Status == userenums.StatusActive {
		msgKey = userenums.MsgCustomerEnabled
	}
	return &userdto.CustomerStatusResp{
		CustomerID: req.CustomerID,
		Status:     req.Status,
		MsgKey:     msgKey,
	}, nil
}

func (s *Service) UnlockCustomer(ctx context.Context, req *userdto.CustomerUnlockReq) (res *userdto.CustomerUnlockResp, err error) {
	if req == nil || req.CustomerID == 0 {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	e, gerr := s.m.GetByID(ctx, req.CustomerID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, userenums.Err(userenums.ErrUserNotFound)
		}
		return nil, gerr
	}
	if e == nil {
		return nil, userenums.Err(userenums.ErrUserNotFound)
	}
	now := time.Now()
	locked := e.LockedUntilTime != nil && e.LockedUntilTime.After(now)
	cleared := e.LoginFailureCount > 0
	res = &userdto.CustomerUnlockResp{CustomerID: req.CustomerID, Unlocked: locked, Cleared: cleared}
	// 「这次到底做了什么」是业务结论，由 service 判定；控制器只负责出口。
	res.MsgKey = userenums.MsgCustomerNotLocked
	if cleared {
		res.MsgKey = userenums.MsgCustomerFailuresCleared
	}
	if locked {
		res.MsgKey = userenums.MsgCustomerUnlocked
	}
	if !locked && !cleared {

		return res, nil
	}
	if err = s.m.ResetLoginFailure(ctx, req.CustomerID); err != nil {
		return nil, err
	}
	return res, nil
}

func customerEmailVerifiedFilter(v int) int {
	switch v {
	case userdto.EmailVerifiedYes:
		return usermodel.EmailVerifiedOnly
	case userdto.EmailVerifiedNo:
		return usermodel.EmailVerifiedNone
	default:
		return usermodel.EmailVerifiedAny
	}
}

func toCustomerResp(e *usermodel.UserEntity, now time.Time) *userdto.CustomerResp {
	r := &userdto.CustomerResp{
		ID:                e.ID,
		Username:          e.Username,
		Email:             e.Email,
		Nickname:          deref(e.Nickname),
		DisplayName:       deref(e.DisplayName),
		Avatar:            deref(e.Avatar),
		Status:            e.Status,
		EmailVerified:     e.EmailVerifiedAt != nil,
		RegisteredAt:      utils.NewJSONTimePtr(e.RegisteredAt),
		RegisteredAtText:  formatTime(e.RegisteredAt),
		RegisterIP:        deref(e.RegisterIP),
		RegisterLocation:  deref(e.RegisterLocation),
		LastLoginTime:     utils.NewJSONTimePtr(e.LastLoginTime),
		LastLoginTimeText: formatTime(e.LastLoginTime),
		LastLoginIP:       deref(e.LastLoginIP),
		LastLoginLocation: deref(e.LastLoginLocation),
		LoginFailureCount: e.LoginFailureCount,
	}
	switch e.Status {
	case userenums.StatusActive:
		r.Actionable, r.NextStatus = true, userenums.StatusDisabled
	case userenums.StatusDisabled:
		r.Actionable, r.NextStatus = true, userenums.StatusActive
	}
	if e.LockedUntilTime != nil && e.LockedUntilTime.After(now) {
		r.Locked = true
		r.LockedUntilTime = utils.NewJSONTimePtr(e.LockedUntilTime)
		r.LockedUntilText = formatTime(e.LockedUntilTime)
	}
	r.CanUnlock = r.Locked
	r.CanClearFailures = r.Locked || e.LoginFailureCount > 0
	return r
}

// BulkSetCustomerStatus 在一个事务里批量改账号状态：任一失败整批回滚。
//
// 会话撤销是事务外的副作用，只在事务提交成功后执行；回滚不会留下半批状态。
func (s *Service) BulkSetCustomerStatus(ctx context.Context, req *userdto.CustomerBulkStatusReq) (err error) {
	if req == nil || len(req.IDs) == 0 || req.Status == nil {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	status := *req.Status
	switch status {
	case usermodel.UserStatusActive, usermodel.UserStatusDisabled:
	default:
		return userenums.Err(userenums.ErrCustomerStatusInvalid)
	}
	ids := utils.MergePositive(uint64(0), req.IDs)
	disabled := make([]uint64, 0)
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		locked, missing, lerr := s.lockCustomersTx(ctx, tx, ids)
		if lerr != nil {
			return lerr
		}
		if len(missing) > 0 {
			return newCustomerBatchError(ids, missing)
		}
		for i := range locked {
			if locked[i].Status == usermodel.UserStatusPending {
				return facing.WithStatus(userenums.Err(userenums.ErrCustomerStatusInvalid), http.StatusConflict)
			}
		}
		toUpdate := make([]uint64, 0, len(locked))
		for i := range locked {
			if locked[i].Status == status {
				continue
			}
			toUpdate = append(toUpdate, locked[i].ID)
		}
		if len(toUpdate) > 0 {
			if uerr := s.m.UpdateFieldsByIDsTx(ctx, tx, toUpdate, map[string]any{"status": status}); uerr != nil {
				return uerr
			}
			if status == usermodel.UserStatusDisabled {
				disabled = append(disabled, toUpdate...)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, id := range disabled {
		if rerr := s.RevokeAllSessions(ctx, id); rerr != nil {
			logger.Scene("user").With("user_id", id).Error(rerr,
				"停用账号后撤销会话失败（状态已更新，需人工清理残留会话）")
		}
	}
	return nil
}

// BulkUnlockCustomers 在一个事务里批量解除锁定并清零失败计数。
func (s *Service) BulkUnlockCustomers(ctx context.Context, req *userdto.CustomerBulkUnlockReq) error {
	if req == nil || len(req.IDs) == 0 {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	ids := utils.MergePositive(uint64(0), req.IDs)
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		_, missing, lerr := s.lockCustomersTx(ctx, tx, ids)
		if lerr != nil {
			return lerr
		}
		if len(missing) > 0 {
			return newCustomerBatchError(ids, missing)
		}
		return s.m.UpdateFieldsByIDsTx(ctx, tx, ids, map[string]any{
			"login_failure_count": 0,
			"locked_until_time":   nil,
			"last_failure_time":   nil,
		})
	})
}

// lockCustomersTx 在调用方事务内按 id 升序锁定这批账号，返回锁定行与缺失 id。
//
// 锁序固定，避免两个批量以相反顺序取行锁形成死锁；缺失不在这里直接报错，
// 由调用方汇总成整批拒绝事实（逐条 id 进 data.items）。
func (s *Service) lockCustomersTx(ctx context.Context, tx *gorm.DB, ids []uint64) ([]usermodel.UserEntity, []uint64, error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}
	ordered := append([]uint64(nil), ids...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	rows, err := s.m.LockByIDsTx(ctx, tx, ordered)
	if err != nil {
		return nil, nil, err
	}
	found := make(map[uint64]bool, len(rows))
	for i := range rows {
		found[rows[i].ID] = true
	}
	missing := make([]uint64, 0)
	for _, id := range ordered {
		if !found[id] {
			missing = append(missing, id)
		}
	}
	return rows, missing, nil
}

// customerBatchError 是一次客户批量写被整体拒绝的事实：
// 主消息只给一句，逐条 id 与原因走共享失败出口的 data.items。
type customerBatchError struct {
	items []facing.BlockedItem
}

func (e *customerBatchError) Error() string { return userenums.ErrUserNotFound }

func (e *customerBatchError) Facing() (string, string) { return userenums.ErrUserNotFound, "" }

func (e *customerBatchError) HTTPStatus() int { return http.StatusNotFound }

func (e *customerBatchError) BlockedItems() []facing.BlockedItem { return e.items }

// newCustomerBatchError 把缺失 id 收成结构化拒绝明细。
func newCustomerBatchError(requested []uint64, missing []uint64) error {
	items := make([]facing.BlockedItem, 0, len(missing))
	for _, id := range missing {
		items = append(items, facing.BlockedItem{
			ID: strconv.FormatUint(id, 10), ReasonKey: userenums.ErrUserNotFound,
		})
	}
	if len(requested) == 1 && len(items) == 1 {
		return userenums.Err(userenums.ErrUserNotFound)
	}
	return &customerBatchError{items: items}
}
