package adminservice

import (
	"context"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/auth"
	"go_wp/pkg/crypto"
	"go_wp/pkg/logger"
)

// AdminProfileForPage 读取“我的资料”页的本人数据。
// 不从会话缓存取：资料保存后要立即看到新值，缓存由 UpdateAdminProfile 负责刷新。
func (s *Service) AdminProfileForPage(ctx context.Context, userID uint64) (*admindto.AdminProfileResp, error) {
	if userID == 0 {
		return nil, adminenums.Err(adminenums.ErrAdminNotFound)
	}
	entity, err := s.am.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, adminenums.Err(adminenums.ErrAdminNotFound)
	}
	return &admindto.AdminProfileResp{
		ID:       entity.ID,
		Username: entity.Username,
		Name:     stringOrEmpty(entity.Name),
		Avatar:   stringOrEmpty(entity.Avatar),
		Email:    stringOrEmpty(entity.Email),
		Phone:    stringOrEmpty(entity.Phone),
		Status:   entity.Status,
		Remark:   stringOrEmpty(entity.Remark),
		Menus:    []any{},
	}, nil
}

// UpdateAdminProfile 只更新当前登录人的姓名、邮箱、手机与头像。
// 账号、角色、状态与密码不开放给自助页；邮箱/手机非空时做同值排除后的唯一性预检。
func (s *Service) UpdateAdminProfile(ctx context.Context, userID uint64, req *admindto.AdminProfileUpdateReq) error {
	if userID == 0 || req == nil {
		return adminenums.Err(adminenums.ErrAdminNotFound)
	}

	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(req.Email)
	phone := strings.TrimSpace(req.Phone)
	avatar := strings.TrimSpace(req.Avatar)
	entity := &adminmodel.AdminEntity{
		Name:   &name,
		Email:  &email,
		Phone:  &phone,
		Avatar: &avatar,
	}

	if err := s.am.Transaction(ctx, func(tx *gorm.DB) error {
		locked, err := s.am.LockByIDsTx(ctx, tx, []uint64{userID})
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return adminenums.Err(adminenums.ErrAdminNotFound)
		}

		if email != "" {
			exists, err := s.am.FieldExistsTxExcept(ctx, tx, "email", email, userID)
			if err != nil {
				return err
			}
			if exists {
				return adminenums.Err(adminenums.ErrEmailExists)
			}
		}
		if phone != "" {
			exists, err := s.am.FieldExistsTxExcept(ctx, tx, "phone", phone, userID)
			if err != nil {
				return err
			}
			if exists {
				return adminenums.Err(adminenums.ErrPhoneExists)
			}
		}
		return s.am.UpdateByIDTx(ctx, tx, userID, entity)
	}); err != nil {
		return err
	}

	s.refreshProfileSession(ctx, userID, name, email, phone, avatar)
	return nil
}

// GetHomeTabPref 读取管理员个人首页双标签偏好（缺省跟随系统）。
func (s *Service) GetHomeTabPref(ctx context.Context, userID uint64) (admincontract.HomePref, error) {
	out := admincontract.HomePref{Pref: "system", LastByScope: map[string]string{}}
	if s == nil || s.am == nil || userID == 0 {
		return out, nil
	}
	ent, err := s.am.GetByID(ctx, userID)
	if err != nil || ent == nil || ent.Metadata == nil {
		return out, err
	}
	if p, ok := ent.Metadata["home_tab_pref"].(string); ok {
		switch strings.TrimSpace(p) {
		case "system", "overview", "ai", "last":
			out.Pref = strings.TrimSpace(p)
		}
	}
	if raw, ok := ent.Metadata["last_home_tab"].(map[string]any); ok {
		for k, v := range raw {
			if vs, ok := v.(string); ok && (vs == "overview" || vs == "ai") {
				out.LastByScope[k] = vs
			}
		}
	}
	return out, nil
}

// SaveHomeTabPref 在事务内更新个人首页默认偏好或当前 (project,site) 范围的上次选择（H02/H03）。
func (s *Service) SaveHomeTabPref(ctx context.Context, userID uint64, pref, projectID, siteID, lastTab string) error {
	if s == nil || s.am == nil || userID == 0 {
		return adminenums.Err(adminenums.ErrAdminNotFound)
	}
	pref = strings.TrimSpace(pref)
	lastTab = strings.TrimSpace(lastTab)
	if pref != "" {
		switch pref {
		case "system", "overview", "ai", "last":
		default:
			return adminenums.BadRequest()
		}
	}
	if lastTab != "" && lastTab != "overview" && lastTab != "ai" {
		return adminenums.BadRequest()
	}
	scopeKey := strings.TrimSpace(projectID) + ":" + strings.TrimSpace(siteID)
	return s.am.Transaction(ctx, func(tx *gorm.DB) error {
		locked, err := s.am.LockByIDsTx(ctx, tx, []uint64{userID})
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return adminenums.Err(adminenums.ErrAdminNotFound)
		}
		meta := adminmodel.JSONMap{}
		for k, v := range locked[0].Metadata {
			meta[k] = v
		}
		if pref != "" {
			meta["home_tab_pref"] = pref
		}
		if lastTab != "" {
			lastMap := map[string]any{}
			if existing, ok := meta["last_home_tab"].(map[string]any); ok {
				for k, v := range existing {
					lastMap[k] = v
				}
			}
			lastMap[scopeKey] = lastTab
			meta["last_home_tab"] = lastMap
		}
		return s.am.UpdateMetadataTx(tx, userID, meta)
	})
}

// UpdateAdminPassword 校验旧密码后更新当前登录人的密码。
// 只接受本人操作：userID 来自会话，不接受客户端指定的目标账号。
func (s *Service) UpdateAdminPassword(ctx context.Context, userID uint64, req *admindto.AdminPasswordUpdateReq) error {
	if userID == 0 || req == nil {
		return adminenums.Err(adminenums.ErrAdminNotFound)
	}
	if len([]byte(req.NewPassword)) > 72 {
		return adminenums.BadRequest()
	}
	if req.NewPassword != req.ConfirmPassword {
		return adminenums.Err(adminenums.ErrPasswordMismatch)
	}

	return s.am.Transaction(ctx, func(tx *gorm.DB) error {
		locked, err := s.am.LockByIDsTx(ctx, tx, []uint64{userID})
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return adminenums.Err(adminenums.ErrAdminNotFound)
		}
		// 旧密码先校验，随后才判新旧相同：不把「新密码是否等于旧密码」变成探测手段。
		if err := crypto.ComparePasswordContext(ctx, []byte(locked[0].Password), []byte(req.OldPassword)); err != nil {
			if ctx != nil && ctx.Err() != nil && !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
				return err
			}
			return adminenums.Err(adminenums.ErrOldPasswordWrong)
		}
		if req.NewPassword == req.OldPassword {
			return adminenums.Err(adminenums.ErrPasswordSame)
		}
		hashed, err := crypto.HashPasswordContext(ctx, req.NewPassword, bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		return s.am.UpdatePasswordTx(ctx, tx, userID, string(hashed))
	})
}

// refreshProfileSession 把新的资料写回登录会话缓存。
// 会话刷新是提交后的附属动作：失败不回滚资料，也不把内部原因交给页面。
func (s *Service) refreshProfileSession(ctx context.Context, userID uint64, name, email, phone, avatar string) {
	session, err := auth.GetUserSession(ctx, userID)
	if err != nil {
		logger.Scene("admin").With("userId", userID).Warn("读取管理员会话失败，资料已保存但会话未刷新")
		return
	}
	if session == nil {
		return
	}
	session.Name = name
	session.Email = email
	session.Phone = phone
	session.Avatar = avatar
	if err := auth.RefreshUserSession(ctx, session); err != nil {
		logger.Scene("admin").With("userId", userID).Error(err, "刷新管理员会话资料失败")
	}
}
