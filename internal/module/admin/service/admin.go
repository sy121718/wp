package adminservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/pkg/pagination"
	"go_wp/pkg/risk"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"go_wp/internal/module/admin/dto"
	"go_wp/internal/module/admin/enums"
	"go_wp/internal/module/admin/model"
	"go_wp/pkg/auth"
	"go_wp/pkg/captcha"
	"go_wp/pkg/casbin"
	"go_wp/pkg/crypto"
	"go_wp/pkg/database"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

// AdminActive 判断管理员账号是否仍存在且处于启用状态（禁用/封禁/已删除一律视为不可用）。
func (s *Service) AdminActive(ctx context.Context, id uint64) (bool, error) {
	if id == 0 {
		return false, nil
	}
	row, err := s.am.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	return row != nil && row.Status == adminmodel.AdminStatusActive, nil
}

// AdminsByIDs 按主键批量读取管理员轻量投影，优先返回非空姓名，其次回落登录账号名。
func (s *Service) AdminsByIDs(ctx context.Context, ids []uint64) (map[uint64]admindto.AdminBasic, error) {
	if len(ids) == 0 {
		return map[uint64]admindto.AdminBasic{}, nil
	}
	rows, err := s.am.ByIDsBasic(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]admindto.AdminBasic, len(rows))
	for _, r := range rows {
		display := strings.TrimSpace(r.Username)
		if r.Name != nil && strings.TrimSpace(*r.Name) != "" {
			display = strings.TrimSpace(*r.Name)
		}
		out[r.ID] = admindto.AdminBasic{
			ID:          r.ID,
			Username:    r.Username,
			DisplayName: display,
		}
	}
	return out, nil
}

// ListActiveAdminsBasic 返回全部启用中的管理员轻量投影列表（按 ID 升序，供 IM 绑定选择器使用）。
func (s *Service) ListActiveAdminsBasic(ctx context.Context) ([]admindto.AdminBasic, error) {
	rows, err := s.am.ListAllActiveBasic(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]admindto.AdminBasic, 0, len(rows))
	for _, r := range rows {
		display := strings.TrimSpace(r.Username)
		if r.Name != nil && strings.TrimSpace(*r.Name) != "" {
			display = strings.TrimSpace(*r.Name)
		}
		out = append(out, admindto.AdminBasic{
			ID:          r.ID,
			Username:    r.Username,
			DisplayName: display,
		})
	}
	return out, nil
}

func (s *Service) AdminList(ctx context.Context, req *admindto.AdminListReq) (*admindto.AdminListResp, error) {
	// 排序白名单是业务判断：不合法的字段/方向必须给出业务错误，不能悄悄退回默认排序。
	sortField, sortOrder, err := normalizeAdminSort(req.SortField, req.SortOrder)
	if err != nil {
		return nil, err
	}

	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, 10, 100)
	filter := adminmodel.AdminListFilter{
		Email:     strings.TrimSpace(req.Email),
		Name:      strings.TrimSpace(req.Name),
		Status:    req.Status,
		SortField: sortField,
		SortOrder: sortOrder,
	}
	list, total, err := s.am.ListPage(ctx, filter, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	paging := pagination.NewPage(total, page, limit)

	items := make([]admindto.AdminItem, len(list))
	for i, entity := range list {
		items[i] = admindto.AdminItem{
			ID:         entity.ID,
			Username:   entity.Username,
			Name:       entity.Name,
			Avatar:     entity.Avatar,
			Email:      entity.Email,
			Phone:      entity.Phone,
			Status:     entity.Status,
			CreateTime: utils.NewJSONTimePtr(entity.CreateTime),
		}
	}

	return &admindto.AdminListResp{
		Rows:        items,
		Pagination:  paging,
		FilterName:  filter.Name,
		FilterEmail: filter.Email,
	}, nil
}

// ListAssignableAdmins 返回用于任务/工单分配候选的轻量管理员列表（单次投影查询）。
func (s *Service) ListAssignableAdmins(ctx context.Context) ([]adminmodel.AdminBasicRow, error) {
	return s.am.ListBasicAll(ctx)
}

// normalizeAdminSort 把请求里的排序字段/方向归一成白名单内的值。
func normalizeAdminSort(sortField, sortOrder string) (field, dir string, err error) {
	if sortField == "" || sortOrder == "" {
		return "", "", nil
	}
	field = strings.ToLower(strings.TrimSpace(sortField))
	dir = strings.ToUpper(strings.TrimSpace(sortOrder))
	if dir != "ASC" && dir != "DESC" {
		return "", "", adminenums.Err(adminenums.ErrSortDirectionInvalid)
	}
	switch field {
	case "id", "username", "name", "email", "phone", "status", "create_time", "last_login_time":
		return field, dir, nil
	default:
		return "", "", adminenums.Err(adminenums.ErrSortFieldInvalid)
	}
}

func (s *Service) AdminCreate(ctx context.Context, req *admindto.AdminCreateReq) (res *admindto.AdminCreateResp, err error) {
	if emailExists, err := s.am.FieldExists(ctx, "email", req.Email); err != nil {
		return nil, err
	} else if emailExists {
		return nil, adminenums.Err(adminenums.ErrEmailExists)
	}
	if nameExists, err := s.am.FieldExists(ctx, "username", req.Username); err != nil {
		return nil, err
	} else if nameExists {
		return nil, adminenums.Err(adminenums.ErrUsernameExists)
	}

	hashed, err := crypto.HashPasswordContext(ctx, req.Password, bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// 显示名有填就用填的，留空才退回用户名：两者混用会让列表和授权记录对不上人。
	displayName := strings.TrimSpace(req.Name)
	if displayName == "" {
		displayName = req.Username
	}
	entity := &adminmodel.AdminEntity{
		Username: req.Username,
		Password: string(hashed),
		Email:    &req.Email,
		Status:   adminmodel.AdminStatusActive,
		Name:     &displayName,
	}
	if remark := strings.TrimSpace(req.Remark); remark != "" {
		entity.Remark = &remark
	}

	if req.Phone != "" {
		if phoneExists, err := s.am.FieldExists(ctx, "phone", req.Phone); err != nil {
			return nil, err
		} else if phoneExists {
			return nil, adminenums.Err(adminenums.ErrPhoneExists)
		}
		entity.Phone = &req.Phone
	}
	if req.Avatar != "" {
		entity.Avatar = &req.Avatar
	}

	// 预检与插入之间还有窗口，库里的唯一约束才是最后一道：
	// 撞了就把约束名翻成业务 key，别让 SQLSTATE 原文流到出口。
	// 角色绑定与创建同事务：否则「建了人但角色没绑上」会留下一个什么也点不动的账号。
	var reloadTaskID int64
	if err := s.am.Transaction(ctx, func(tx *gorm.DB) error {
		if terr := s.am.CreateTx(ctx, tx, entity); terr != nil {
			if mapped, ok := adminUniqueViolationKey(terr); ok {
				return mapped
			}
			return terr
		}
		var terr error
		reloadTaskID, terr = s.bindRolesForNewAdminTx(ctx, tx, entity, req.RoleCodes, req.OperatorID)
		return terr
	}); err != nil {
		return nil, err
	}
	res = &admindto.AdminCreateResp{
		ID:       entity.ID,
		Username: entity.Username,
	}

	s.FlushSideEffect(ctx, reloadTaskID)
	return
}

// bindRolesForNewAdminTx 给刚建好的账号绑定角色：锁序与 AdminRoleSave 一致
// （先按角色 code 升序锁角色行，再校验敏感目标），绑定写在本事务里。
func (s *Service) bindRolesForNewAdminTx(ctx context.Context, tx *gorm.DB, entity *adminmodel.AdminEntity, roleCodes []string, operatorID uint64) (int64, error) {
	codes := uniqueStrings(roleCodes)
	if len(codes) == 0 {
		return 0, nil
	}
	locked, err := s.rm.LockByCodesTx(ctx, tx, codes)
	if err != nil {
		return 0, err
	}
	if len(locked) != len(codes) {
		return 0, adminenums.Err(adminenums.ErrRoleNotFound)
	}
	roleSuper, err := s.roleHasSuperAdminPermission(ctx, codes)
	if err != nil {
		return 0, err
	}
	if err = s.requireSuperAdminForSensitiveTarget(ctx, operatorID, roleSuper); err != nil {
		return 0, err
	}
	changed, err := casbin.ReplaceUserRoleBindingsTx(ctx, tx, strconv.FormatUint(entity.ID, 10), codes)
	if err != nil {
		return 0, err
	}
	if !changed {
		return 0, nil
	}
	return s.appendPolicyReloadTx(ctx, tx)
}

func (s *Service) AdminDetail(ctx context.Context, req *admindto.AdminDetailReq) (res *admindto.AdminDetailResp, err error) {
	entity, err := s.am.DetailByID(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, adminenums.Err(adminenums.ErrAdminNotFound)
	}

	res = &admindto.AdminDetailResp{
		ID:                entity.ID,
		Username:          entity.Username,
		Name:              stringOrEmpty(entity.Name),
		Avatar:            stringOrEmpty(entity.Avatar),
		Email:             stringOrEmpty(entity.Email),
		Phone:             stringOrEmpty(entity.Phone),
		Status:            entity.Status,
		IsAdmin:           entity.IsAdmin,
		RegisterIP:        stringOrEmpty(entity.RegisterIP),
		RegisterLocation:  stringOrEmpty(entity.RegisterLocation),
		LastLoginIP:       stringOrEmpty(entity.LastLoginIP),
		LastLoginLocation: stringOrEmpty(entity.LastLoginLocation),
		LastLoginTime:     utils.NewJSONTimePtr(entity.LastLoginTime),
		CreateBy:          entity.CreateBy,
		CreateTime:        utils.NewJSONTimePtr(entity.CreateTime),
		Remark:            stringOrEmpty(entity.Remark),
		Roles:             []any{},
		Menus:             []any{},
	}
	return
}

func (s *Service) AdminEdit(ctx context.Context, req *admindto.AdminEditReq) (res *admindto.AdminEditResp, err error) {
	displayName := strings.TrimSpace(req.Name)
	if displayName == "" {
		displayName = req.Username
	}
	email := strings.TrimSpace(req.Email)
	phone := strings.TrimSpace(req.Phone)
	entity := &adminmodel.AdminEntity{
		Username: req.Username,
		Name:     &displayName,
	}
	if email != "" {
		entity.Email = &email
	}
	if phone != "" {
		entity.Phone = &phone
	}
	// 备注按表单原值写：清空输入框就是把备注清掉（旧代码只在非空时写，导致清不掉）。
	remark := strings.TrimSpace(req.Remark)
	entity.Remark = &remark

	var taskID int64
	err = s.am.Transaction(ctx, func(tx *gorm.DB) error {
		// 存在性、重名预检、更新都在同一个事务里：
		// 先锁住这一行，再判断重名，最后落库；否则两个并发编辑会各自通过预检。
		locked, err := s.am.LockByIDsTx(ctx, tx, []uint64{req.Id})
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return adminenums.Err(adminenums.ErrAdminNotFound)
		}
		targetSuper, serr := s.IsSuperAdmin(ctx, req.Id)
		if serr != nil {
			return serr
		}
		if serr := s.requireSuperAdminForSensitiveTarget(ctx, req.OperatorID, targetSuper); serr != nil {
			return serr
		}

		if email != "" {
			if emailExists, err := s.am.FieldExistsTxExcept(ctx, tx, "email", email, req.Id); err != nil {
				return err
			} else if emailExists {
				return adminenums.Err(adminenums.ErrEmailExists)
			}
		}
		if nameExists, err := s.am.FieldExistsTxExcept(ctx, tx, "username", req.Username, req.Id); err != nil {
			return err
		} else if nameExists {
			return adminenums.Err(adminenums.ErrUsernameExists)
		}
		if phone != "" {
			if phoneExists, err := s.am.FieldExistsTxExcept(ctx, tx, "phone", phone, req.Id); err != nil {
				return err
			} else if phoneExists {
				return adminenums.Err(adminenums.ErrPhoneExists)
			}
		}

		if err := s.am.UpdateEditableByIDTx(ctx, tx, req.Id, entity); err != nil {
			if mapped, ok := adminUniqueViolationKey(err); ok {
				return mapped
			}
			return err
		}

		// 会话吊销是跨库副作用，删不掉就回滚不了：登记成持久任务，提交后立即尝试，
		// 失败也留在表里可重放，而不是只写一行日志就丢掉。
		taskID, err = s.appendRevokeSessionTx(ctx, tx, req.Id)
		return err
	})
	if err != nil {
		return nil, err
	}

	s.FlushSideEffect(ctx, taskID)

	res = &admindto.AdminEditResp{
		ID: req.Id,
	}
	return
}

// adminUniqueViolationKey 把库里的唯一约束冲突翻成对应的业务 key。
//
// 只有 sys_admin 上真实存在的唯一约束才映射得出来 ── 当前仅 uk_sys_admin_username；
// email / phone 只有普通索引，重复只能靠事务内的预检发现，不要在这里假装能兜住。
func adminUniqueViolationKey(err error) (error, bool) {
	if !database.IsUniqueViolation(err) {
		return nil, false
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "uk_sys_admin_username"):
		return adminenums.Err(adminenums.ErrUsernameExists), true
	default:
		return nil, false
	}
}

func (s *Service) IsSuperAdmin(ctx context.Context, userID uint64) (bool, error) {
	if userID == 0 {
		return false, nil
	}
	entity, err := s.am.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}
	if entity == nil {
		return false, nil
	}
	return entity.IsSuperAdmin(), nil
}

func (s *Service) roleHasSuperAdminPermission(ctx context.Context, roleCodes []string) (bool, error) {
	if len(roleCodes) == 0 {
		return false, nil
	}
	all, err := s.mm.EnabledPermissions(ctx)
	if err != nil {
		return false, err
	}
	if len(all) == 0 {
		return false, nil
	}

	codes := make(map[string]struct{})
	for _, rc := range roleCodes {
		perms, err := casbin.GetRolePermissions(rc)
		if err != nil {
			return false, err
		}
		for _, p := range perms {
			codes[p[2]] = struct{}{}
		}
	}
	for _, p := range all {
		if _, ok := codes[p.PermissionCode]; !ok {
			return false, nil
		}
	}
	return true, nil
}

func (s *Service) codesCoverAllEnabled(ctx context.Context, codes []string) (bool, error) {
	all, err := s.mm.EnabledPermissions(ctx)
	if err != nil {
		return false, err
	}
	if len(all) == 0 {
		return false, nil
	}
	set := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		set[c] = struct{}{}
	}
	for _, p := range all {
		if _, ok := set[p.PermissionCode]; !ok {
			return false, nil
		}
	}
	return true, nil
}

func (s *Service) requireSuperAdminForSensitiveTarget(ctx context.Context, operatorID uint64, targetSensitive bool) error {
	if !targetSensitive {
		return nil
	}
	opSuper, err := s.IsSuperAdmin(ctx, operatorID)
	if err != nil {
		return err
	}
	if !opSuper {
		return adminenums.Err(adminenums.ErrSuperAdminOnly)
	}
	return nil
}

func (s *Service) AdminLogin(ctx context.Context, req *admindto.AdminLoginReq, clientIP string) (*admindto.AdminLoginResp, error) {

	if err := risk.Check(ctx, risk.AdminLogin, risk.Subject{Account: strings.TrimSpace(req.Username)}); err != nil {
		return nil, err
	}
	// 自适应升级发生在核销图形题之前，用户手动完成挑战后可继续使用原题。
	if s.login.Adaptive && req.ChallengeToken == "" && risk.ChallengeRequiredFor(ctx, risk.AdminLogin) {
		return nil, adminenums.Err(adminenums.ErrStepUp)
	}
	var captchaSvc = captcha.Get()

	valid, err := captchaSvc.VerifyImage(ctx, req.CaptchaID, req.Captcha)
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, adminenums.Err(adminenums.ErrCaptchaExpired)
	}

	if s.login.Human != nil && (!s.login.Adaptive || req.ChallengeToken != "") {
		if err := s.login.Human.Verify(ctx, req.ChallengeToken, clientIP); err != nil {
			return nil, err
		}
	}
	entity, err := s.am.FindByLoginName(ctx, req.Username)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		logger.Scene("admin").With("username", req.Username).With("reason", "用户不存在").Warn("登录失败")
		return nil, adminenums.Err(adminenums.ErrBadCredentials)
	}

	if entity.IsLocked() {
		logger.Scene("admin").With("username", req.Username).With("reason", "账号已锁定").Warn("登录失败")
		return nil, adminenums.AccountLocked(time.Until(*entity.LockedUntilTime).Round(time.Minute))
	}

	if !entity.IsActive() {
		logger.Scene("admin").With("username", req.Username).With("reason", "账号已禁用").Warn("登录失败")
		return nil, adminenums.Err(adminenums.ErrAccountDisabled)
	}

	if err := crypto.ComparePasswordContext(ctx, []byte(entity.Password), []byte(req.Password)); err != nil {
		if ctx != nil && ctx.Err() != nil && !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return nil, err
		}
		logger.Scene("admin").With("username", req.Username).With("reason", "密码错误").Warn("登录失败")
		if ferr := s.am.IncrementLoginFailure(ctx, entity.ID, loginFailureLockThreshold, loginFailureLockDuration); ferr != nil {
			logger.Scene("admin").Error(ferr, "记录登录失败状态失败")
		}
		return nil, adminenums.Err(adminenums.ErrBadCredentials)
	}

	if s.login.OTP != nil {
		if err := s.login.OTP.Verify(ctx, entity.ID, req.OTP); err != nil {
			return nil, err
		}
	}
	if err := s.am.ResetLoginFailure(ctx, entity.ID); err != nil {
		return nil, err
	}
	if err := s.am.TouchLastLogin(ctx, entity.ID, time.Now(), clientIP); err != nil {
		return nil, err
	}

	sessionID, err := auth.NewSessionID()
	if err != nil {
		return nil, fmt.Errorf("生成会话 ID 失败: %w", err)
	}

	name := ""
	if entity.Name != nil {
		name = *entity.Name
	}
	avatar := ""
	if entity.Avatar != nil {
		avatar = *entity.Avatar
	}
	email := ""
	if entity.Email != nil {
		email = *entity.Email
	}
	phone := ""
	if entity.Phone != nil {
		phone = *entity.Phone
	}

	if err := auth.SaveUserSession(ctx, &auth.UserSession{
		ID:        entity.ID,
		SessionID: sessionID,
		Username:  entity.Username,
		Name:      name,
		Avatar:    avatar,
		Email:     email,
		Phone:     phone,
		Status:    entity.Status,
		IsAdmin:   entity.IsAdmin,
	}, auth.SessionTTLFor(req.RememberMe)); err != nil {
		return nil, fmt.Errorf("写入用户会话失败: %w", err)
	}

	if err := auth.RefreshOnline(ctx, entity.ID, 0); err != nil {
		return nil, fmt.Errorf("刷新在线状态失败: %w", err)
	}

	logger.Scene("admin").With("username", entity.Username).Info("登录成功")
	return &admindto.AdminLoginResp{
		UserID:     entity.ID,
		Username:   entity.Username,
		SessionID:  sessionID,
		IssuedAt:   time.Now().Unix(),
		RememberMe: req.RememberMe,
	}, nil
}

func (s *Service) AdminLogout(ctx context.Context, userID uint64) (err error) {
	return auth.DeleteUserSession(ctx, userID)
}

func (s *Service) AdminProfile(ctx context.Context, userID uint64) (*admindto.AdminProfileResp, error) {

	session, err := auth.GetUserSession(ctx, userID)
	if err == nil && session != nil {
		return &admindto.AdminProfileResp{
			ID:       session.ID,
			Username: session.Username,
			Name:     session.Name,
			Avatar:   session.Avatar,
			Email:    session.Email,
			Phone:    session.Phone,
			Status:   session.Status,
		}, nil
	}

	entity, err := s.am.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, adminenums.Err(adminenums.ErrUserNotFound)
	}

	name := ""
	if entity.Name != nil {
		name = *entity.Name
	}
	avatar := ""
	if entity.Avatar != nil {
		avatar = *entity.Avatar
	}
	email := ""
	if entity.Email != nil {
		email = *entity.Email
	}
	phone := ""
	if entity.Phone != nil {
		phone = *entity.Phone
	}

	if err := auth.RefreshUserSession(ctx, &auth.UserSession{
		ID:       entity.ID,
		Username: entity.Username,
		Name:     name,
		Avatar:   avatar,
		Email:    email,
		Phone:    phone,
		Status:   entity.Status,
		IsAdmin:  entity.IsAdmin,
	}); err != nil {
		return nil, fmt.Errorf("写入用户会话失败: %w", err)
	}

	return &admindto.AdminProfileResp{
		ID:       entity.ID,
		Username: entity.Username,
		Name:     name,
		Avatar:   avatar,
		Email:    email,
		Phone:    phone,
		Status:   entity.Status,
	}, nil
}

const (
	loginFailureLockThreshold = 5
	loginFailureLockDuration  = 30 * time.Minute
)

func (s *Service) DevLogin(ctx context.Context, username string) (*admindto.AdminLoginResp, error) {
	if s.login.OTP != nil || s.login.Human != nil {
		return nil, adminenums.Err(adminenums.MsgUnauthorized)
	}
	entity, err := s.am.FirstActiveSuperAdmin(ctx, username)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, errors.New("没有可用的超管账号（is_admin=1）")
	}
	if !entity.IsActive() {
		return nil, adminenums.Err(adminenums.ErrAccountDisabled)
	}

	sessionID, err := auth.NewSessionID()
	if err != nil {
		return nil, fmt.Errorf("生成会话 ID 失败: %w", err)
	}
	name, avatar, email, phone := "", "", "", ""
	if entity.Name != nil {
		name = *entity.Name
	}
	if entity.Avatar != nil {
		avatar = *entity.Avatar
	}
	if entity.Email != nil {
		email = *entity.Email
	}
	if entity.Phone != nil {
		phone = *entity.Phone
	}
	if err := auth.SaveUserSession(ctx, &auth.UserSession{
		ID:        entity.ID,
		SessionID: sessionID,
		Username:  entity.Username,
		Name:      name,
		Avatar:    avatar,
		Email:     email,
		Phone:     phone,
		Status:    entity.Status,
		IsAdmin:   entity.IsAdmin,
	}, auth.SessionTTLFor(false)); err != nil {
		return nil, fmt.Errorf("写入用户会话失败: %w", err)
	}
	if err := auth.RefreshOnline(ctx, entity.ID, 0); err != nil {
		return nil, fmt.Errorf("刷新在线状态失败: %w", err)
	}
	return &admindto.AdminLoginResp{
		UserID:    entity.ID,
		Username:  entity.Username,
		SessionID: sessionID,
		IssuedAt:  time.Now().Unix(),
	}, nil
}

func (s *Service) AdminRoleList(ctx context.Context, req *admindto.AdminRoleListReq) (res *admindto.AdminRoleListResp, err error) {
	if err := s.requireVisibleAdmin(ctx, req.UserID); err != nil {
		return nil, err
	}
	roleCodes, err := casbin.GetAssignedRoleCodesByUserID(strconv.FormatUint(req.UserID, 10))
	if err != nil {
		return nil, err
	}

	var list []admindto.AdminRoleListItem
	for _, code := range roleCodes {
		list = append(list, admindto.AdminRoleListItem{RoleCode: code})
	}

	return &admindto.AdminRoleListResp{List: list}, nil
}

// AdminRoleSave 保存某个管理员的角色集合。
//
// 与 RoleUserSave 是同一张绑定表的两侧，必须用同一套锁与同一套事务写：
// 先按角色 id 升序锁角色行，再锁被改的人，绑定写在本事务里。
// 只锁人会让「两个入口同时改同一个角色」互相看不见；只写 enforcer 连接会让
// 本事务回滚后绑定还留着。
func (s *Service) AdminRoleSave(ctx context.Context, req *admindto.AdminRoleSaveReq) (res *admindto.AdminRoleSaveResp, err error) {
	var reloadTaskID int64

	err = s.am.Transaction(ctx, func(tx *gorm.DB) error {

		codes := uniqueStrings(req.RoleCodes)
		if len(codes) > 0 {
			locked, err := s.rm.LockByCodesTx(ctx, tx, codes)
			if err != nil {
				return err
			}
			if len(locked) != len(codes) {
				return adminenums.Err(adminenums.ErrRoleNotFound)
			}
		}
		lockedAdmins, err := s.am.LockByIDsTx(ctx, tx, []uint64{req.UserID})
		if err != nil {
			return err
		}
		if len(lockedAdmins) != 1 {
			return adminenums.Err(adminenums.ErrAdminNotFound)
		}

		targetSuper := lockedAdmins[0].IsSuperAdmin()
		roleSuper, err := s.roleHasSuperAdminPermission(ctx, codes)
		if err != nil {
			return err
		}
		if err = s.requireSuperAdminForSensitiveTarget(ctx, req.OperatorID, targetSuper || roleSuper); err != nil {
			return err
		}

		userIDStr := strconv.FormatUint(req.UserID, 10)
		changed, err := casbin.ReplaceUserRoleBindingsTx(ctx, tx, userIDStr, codes)
		if err != nil {
			return err
		}
		if changed {
			reloadTaskID, err = s.appendPolicyReloadTx(ctx, tx)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.FlushSideEffect(ctx, reloadTaskID)
	return &admindto.AdminRoleSaveResp{UserID: req.UserID}, nil
}

func (s *Service) AdminMenuList(ctx context.Context, req *admindto.AdminMenuListReq) (res *admindto.AdminMenuListResp, err error) {
	if err := s.requireVisibleAdmin(ctx, req.UserID); err != nil {
		return nil, err
	}
	userIDStr := strconv.FormatUint(req.UserID, 10)

	directPerms, err := casbin.GetUserDirectPermissions(userIDStr)
	if err != nil {
		return nil, err
	}

	directCodes := make([]string, 0, len(directPerms))
	for _, p := range directPerms {
		directCodes = append(directCodes, p[2])
	}

	var directMenuIDs []uint64
	if len(directCodes) > 0 {
		directMenuIDs, err = s.mm.ListMenuIDsByPermissionCodes(ctx, directCodes)
		if err != nil {
			return nil, err
		}
	}

	roleCodes, err := s.GetRoleCodesByUserID(ctx, req.UserID)
	if err != nil {
		return nil, err
	}

	effectiveCodes := make(map[string]struct{})
	for _, c := range directCodes {
		effectiveCodes[c] = struct{}{}
	}
	for _, rc := range roleCodes {
		rolePerms, err := casbin.GetRolePermissions(rc)
		if err != nil {
			return nil, err
		}
		for _, p := range rolePerms {
			effectiveCodes[p[2]] = struct{}{}
		}
	}

	var effectiveMenuIDs []uint64
	if len(effectiveCodes) > 0 {
		uniqueCodes := make([]string, 0, len(effectiveCodes))
		for c := range effectiveCodes {
			uniqueCodes = append(uniqueCodes, c)
		}
		effectiveMenuIDs, err = s.mm.ListMenuIDsByPermissionCodes(ctx, uniqueCodes)
		if err != nil {
			return nil, err
		}
	}

	return &admindto.AdminMenuListResp{
		DirectMenuIDs:    directMenuIDs,
		EffectiveMenuIDs: effectiveMenuIDs,
	}, nil
}

func (s *Service) AdminMenuSave(ctx context.Context, req *admindto.AdminMenuSaveReq) (res *admindto.AdminMenuSaveResp, err error) {
	var changed bool
	var reloadTaskID int64

	err = s.mm.Transaction(ctx, func(tx *gorm.DB) error {
		policies, codes, err := s.resourcePoliciesTx(ctx, tx, req.MenuIDs)
		if err != nil {
			return err
		}
		willBeSuper, err := s.codesCoverAllEnabled(ctx, codes)
		if err != nil {
			return err
		}
		lockedAdmins, err := s.am.LockByIDsTx(ctx, tx, []uint64{req.UserID})
		if err != nil {
			return err
		}
		if len(lockedAdmins) != 1 {
			return adminenums.Err(adminenums.ErrAdminNotFound)
		}

		targetSuper := lockedAdmins[0].IsSuperAdmin()
		if err = s.requireSuperAdminForSensitiveTarget(ctx, req.OperatorID, willBeSuper || targetSuper); err != nil {
			return err
		}

		userIDStr := strconv.FormatUint(req.UserID, 10)
		changed, err = casbin.ReplaceUserPermissionsTx(ctx, tx, userIDStr, policies)
		if err != nil {
			return err
		}
		if changed {
			// 重载作用在进程内 enforcer 副本上，回滚不了：落成任务，
			// 提交后立刻试一次，失败交给 worker，绝不在已提交后报整体失败。
			reloadTaskID, err = s.appendPolicyReloadTx(ctx, tx)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.FlushSideEffect(ctx, reloadTaskID)
	return &admindto.AdminMenuSaveResp{UserID: req.UserID}, nil
}

func (s *Service) collectEffectiveCodes(ctx context.Context, userID uint64) (roleCodes, codes []string, err error) {
	userIDStr := strconv.FormatUint(userID, 10)

	roleCodes, err = s.GetRoleCodesByUserID(ctx, userID)
	if err != nil {
		return nil, nil, err
	}

	effectiveCodes := make(map[string]struct{})

	directPerms, err := casbin.GetUserDirectPermissions(userIDStr)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range directPerms {
		effectiveCodes[p[2]] = struct{}{}
	}

	for _, rc := range roleCodes {
		rolePerms, err := casbin.GetRolePermissions(rc)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range rolePerms {
			effectiveCodes[p[2]] = struct{}{}
		}
	}

	codes = make([]string, 0, len(effectiveCodes))
	for c := range effectiveCodes {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	if roleCodes == nil {
		roleCodes = []string{}
	}
	return roleCodes, codes, nil
}

func (s *Service) EffectivePermissionCodes(ctx context.Context, userID uint64) ([]string, error) {
	_, codes, err := s.collectEffectiveCodes(ctx, userID)
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// stringOrEmpty 把可空列读成空串 —— 对外 JSON 只给字符串事实，不把 nil 指针交给上层。
func stringOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func (s *Service) requireVisibleAdmin(ctx context.Context, id uint64) error {
	target, err := s.am.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if target == nil {
		return adminenums.Err(adminenums.ErrAdminNotFound)
	}
	return nil
}
