package adminservice

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"go_wp/internal/module/admin/dto"
	"go_wp/internal/module/admin/enums"
	"go_wp/internal/module/admin/model"
	"go_wp/pkg/casbin"

	"go_wp/pkg/pagination"
)

var pureNumericPattern = regexp.MustCompile(`^[0-9]+$`)

func (s *Service) RoleList(ctx context.Context, req *admindto.RoleListReq) (res *admindto.RoleListResp, err error) {
	total, entities, err := s.rm.ListAll(ctx, req.GetPage(), req.GetLimit(), req.Keyword)
	if err != nil {
		return nil, err
	}

	list := make([]admindto.RoleItem, 0, len(entities))
	for _, e := range entities {
		list = append(list, roleEntityToItem(e))
	}
	return &admindto.RoleListResp{Pagination: pagination.NewPage(total, req.GetPage(), req.GetLimit()), Total: total, List: list}, nil
}

// RoleChoices 保留停用项和已不存在的绑定，以免编辑时静默丢失。
func (s *Service) RoleChoices(ctx context.Context, bound []admindto.AdminRoleListItem) ([]admindto.AdminRoleChoice, error) {
	roles, err := s.rm.ListBasicAll(ctx, false)
	if err != nil {
		return nil, err
	}
	selected := make(map[string]bool, len(bound))
	for _, item := range bound {
		selected[item.RoleCode] = true
	}
	rows := make([]admindto.AdminRoleChoice, 0, len(roles))
	for _, r := range roles {
		rows = append(rows, admindto.AdminRoleChoice{Code: r.RoleCode, Name: r.RoleName, Status: r.Status, Checked: selected[r.RoleCode]})
		delete(selected, r.RoleCode)
	}
	for _, item := range bound {
		if selected[item.RoleCode] {
			rows = append(rows, admindto.AdminRoleChoice{Code: item.RoleCode, Checked: true, Missing: true})
			delete(selected, item.RoleCode)
		}
	}
	return rows, nil
}

// ListAssignableRoles 返回启用中的轻量角色列表，供可分配主体目录单次读取。
func (s *Service) ListAssignableRoles(ctx context.Context) ([]adminmodel.RoleEntity, error) {
	return s.rm.ListBasicAll(ctx, true)
}

func (s *Service) RoleDetail(ctx context.Context, req *admindto.RoleDetailReq) (res *admindto.RoleDetailResp, err error) {
	entity, err := s.rm.GetByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, adminenums.Err(adminenums.ErrRoleNotFound)
	}
	return roleEntityToDetailResp(entity), nil
}

func (s *Service) RoleCreate(ctx context.Context, req *admindto.RoleCreateReq) error {
	defer func() { s.invalidateMenuCache() }()
	if pureNumericPattern.MatchString(req.RoleCode) {
		return adminenums.Err(adminenums.ErrRoleCodeNumeric)
	}

	existing, err := s.rm.GetByCode(ctx, req.RoleCode)
	if err != nil {
		return err
	}
	if existing != nil {
		return adminenums.Err(adminenums.ErrRoleCodeExists)
	}

	entity := &adminmodel.RoleEntity{
		RoleCode:  req.RoleCode,
		RoleName:  req.RoleName,
		SortOrder: req.SortOrder,
	}

	if req.Status != nil {
		entity.Status = *req.Status
	} else {
		entity.Status = adminmodel.RoleStatusEnabled
	}
	if req.Remark != "" {
		entity.Remark = &req.Remark
	}

	var reloadTaskID int64
	err = s.rm.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.rm.CreateTx(ctx, tx, entity); err != nil {
			return err
		}

		if entity.Status != adminmodel.RoleStatusEnabled {
			return nil
		}
		changed, err := casbin.ActivateRoleTx(ctx, tx, entity.RoleCode)
		if err != nil {
			return fmt.Errorf("角色已建但启用标记写入失败，本次创建已整体回滚: %w", err)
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
		return err
	}
	s.FlushSideEffect(ctx, reloadTaskID)

	s.reloadDataRuleSnapshotAfterWrite("角色新建")
	return nil
}

func (s *Service) RoleUpdate(ctx context.Context, req *admindto.RoleUpdateReq) error {
	defer func() { s.invalidateMenuCache() }()
	var reloadTaskID int64
	err := s.rm.Transaction(ctx, func(tx *gorm.DB) error {
		entity, err := s.rm.LockByIDTx(ctx, tx, req.ID)
		if err != nil {
			return err
		}
		if entity == nil {
			return adminenums.Err(adminenums.ErrRoleNotFound)
		}

		oldStatus := entity.Status
		entity.RoleName = req.RoleName
		entity.Status = req.Status
		entity.SortOrder = req.SortOrder
		if req.Remark != "" {
			entity.Remark = &req.Remark
		} else {
			entity.Remark = nil
		}

		if err = s.rm.UpdateTx(ctx, tx, entity); err != nil {
			return err
		}

		if oldStatus == entity.Status {
			return nil
		}
		changed := false
		if entity.Status == adminmodel.RoleStatusEnabled {
			changed, err = casbin.ActivateRoleTx(ctx, tx, entity.RoleCode)
		} else {
			changed, err = casbin.DeactivateRoleTx(ctx, tx, entity.RoleCode)
		}
		if err != nil {
			return fmt.Errorf("角色状态已改但启用标记同步失败，本次修改已整体回滚: %w", err)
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
		return err
	}
	s.FlushSideEffect(ctx, reloadTaskID)

	s.reloadDataRuleSnapshotAfterWrite("角色更新")
	return nil
}

func (s *Service) GetRoleCodesByUserID(ctx context.Context, userID uint64) ([]string, error) {
	codes, err := casbin.GetRoleCodesByUserID(strconv.FormatUint(userID, 10))
	if err != nil || len(codes) == 0 {
		return codes, err
	}

	roles, err := s.listEnabledRolesCached(ctx)
	if err != nil {
		return nil, err
	}
	enabled := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		enabled[role.RoleCode] = struct{}{}
	}

	activeCodes := make([]string, 0, len(enabled))
	for _, code := range codes {
		if _, ok := enabled[code]; ok {
			activeCodes = append(activeCodes, code)
		}
	}
	return activeCodes, nil
}

func roleEntityToItem(e adminmodel.RoleEntity) admindto.RoleItem {
	return admindto.RoleItem{
		ID:        e.ID,
		RoleCode:  e.RoleCode,
		RoleName:  e.RoleName,
		Status:    e.Status,
		IsSystem:  e.IsSystem,
		SortOrder: e.SortOrder,
		Remark:    roleRemark(e.Remark),
	}
}

func roleEntityToDetailResp(e *adminmodel.RoleEntity) *admindto.RoleDetailResp {
	return &admindto.RoleDetailResp{
		ID:        e.ID,
		RoleCode:  e.RoleCode,
		RoleName:  e.RoleName,
		Status:    e.Status,
		IsSystem:  e.IsSystem,
		SortOrder: e.SortOrder,
		Remark:    roleRemark(e.Remark),
	}
}

func roleRemark(remark *string) string {
	if remark != nil {
		return *remark
	}
	return ""
}

func (s *Service) RoleMenuList(ctx context.Context, req *admindto.RoleMenuListReq) (res *admindto.RoleMenuListResp, err error) {
	role, err := s.rm.GetByID(ctx, req.RoleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, adminenums.Err(adminenums.ErrRoleNotFound)
	}

	permissions, err := casbin.GetRolePermissions(role.RoleCode)
	if err != nil {
		return nil, err
	}

	codes := make([]string, 0, len(permissions))
	for _, p := range permissions {
		codes = append(codes, p[2])
	}

	menuIDs, err := s.mm.ListMenuIDsByPermissionCodes(ctx, codes)
	if err != nil {
		return nil, err
	}

	return &admindto.RoleMenuListResp{MenuIDs: menuIDs}, nil
}

func (s *Service) RoleMenuSave(ctx context.Context, req *admindto.RoleMenuSaveReq) (res *admindto.RoleMenuSaveResp, err error) {
	// 授予与事务内的写同事务：先锁角色行与这次要授予的菜单/权限点行，再落 p 策略。
	//
	// 锁序与删除端一致（都按主键 id 升序）：删除端锁同一批行，两个写端才在同一处排队，
	// 「读到没人引用 → 授予提交 → 删掉」这条 READ COMMITTED 反例才挡得住。
	var reloadTaskID int64

	err = s.rm.Transaction(ctx, func(tx *gorm.DB) error {
		role, err := s.rm.LockByIDTx(ctx, tx, req.RoleID)
		if err != nil {
			return err
		}
		if role == nil {
			return adminenums.Err(adminenums.ErrRoleNotFound)
		}

		policies, codes, err := s.resourcePoliciesTx(ctx, tx, req.MenuIDs)
		if err != nil {
			return err
		}
		willBeSuper, err := s.codesCoverAllEnabled(ctx, codes)
		if err != nil {
			return err
		}
		roleSuper, err := s.roleHasSuperAdminPermission(ctx, []string{role.RoleCode})
		if err != nil {
			return err
		}
		if err = s.requireSuperAdminForSensitiveTarget(ctx, req.OperatorID, willBeSuper || roleSuper); err != nil {
			return err
		}

		changed, err := casbin.ReplaceRolePermissionsTx(ctx, tx, role.RoleCode, policies)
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
	return &admindto.RoleMenuSaveResp{RoleID: req.RoleID}, nil
}

func (s *Service) RoleUserList(ctx context.Context, req *admindto.RoleUserListReq) (res *admindto.RoleUserListResp, err error) {
	role, err := s.rm.GetByID(ctx, req.RoleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, adminenums.Err(adminenums.ErrRoleNotFound)
	}

	userIDStrs, err := casbin.GetUserIDsByRoleCode(role.RoleCode)
	if err != nil {
		return nil, err
	}

	userIDs := make([]uint64, 0, len(userIDStrs))
	for _, s := range userIDStrs {
		id, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			continue
		}
		userIDs = append(userIDs, id)
	}

	total := int64(len(userIDs))
	start := (req.GetPage() - 1) * req.GetLimit()
	end := start + req.GetLimit()
	if start > int(total) {
		start = int(total)
	}
	if end > int(total) {
		end = int(total)
	}
	pageIDs := userIDs[start:end]

	rows, err := s.am.ListByIDs(ctx, pageIDs)
	byID := make(map[uint64]adminmodel.AdminEntity, len(rows))
	if err == nil {
		for _, r := range rows {
			byID[r.ID] = r
		}
	}
	list := make([]admindto.RoleUserItem, 0, len(pageIDs))
	for _, id := range pageIDs {
		if r, ok := byID[id]; ok {
			name, email := "", ""
			if r.Name != nil {
				name = *r.Name
			}
			if r.Email != nil {
				email = *r.Email
			}
			list = append(list, admindto.RoleUserItem{
				ID:       id,
				Username: r.Username,
				Name:     name,
				Email:    email,
				Status:   r.Status,
			})
			continue
		}
		list = append(list, admindto.RoleUserItem{ID: id})
	}

	return &admindto.RoleUserListResp{Total: total, List: list}, nil
}

// RoleUserSave 保存角色成员。
//
// 事务内先锁角色行、再按 id 升序锁成员行：成员分配与成员删除/改归属放在同一批行上排队，
// 否则「分配时读到成员还在 → 另一边把人删掉 → 分配把悬挂绑定写进策略」挡不住。
func (s *Service) RoleUserSave(ctx context.Context, req *admindto.RoleUserSaveReq) (res *admindto.RoleUserSaveResp, err error) {
	ids := uniqueIDs(req.UserIDs)
	var reloadTaskID int64

	err = s.rm.Transaction(ctx, func(tx *gorm.DB) error {
		role, err := s.rm.LockByIDTx(ctx, tx, req.RoleID)
		if err != nil {
			return err
		}
		if role == nil {
			return adminenums.Err(adminenums.ErrRoleNotFound)
		}

		var locked []adminmodel.AdminEntity
		if len(ids) > 0 {
			locked, err = s.am.LockByIDsTx(ctx, tx, ids)
			if err != nil {
				return err
			}
			if len(locked) != len(ids) {
				return adminenums.Err(adminenums.ErrAdminNotFound)
			}
		}

		roleSuper, err := s.roleHasSuperAdminPermission(ctx, []string{role.RoleCode})
		if err != nil {
			return err
		}
		targetSuper := false
		for _, entity := range locked {
			if entity.IsSuperAdmin() {
				targetSuper = true
				break
			}
		}
		if err = s.requireSuperAdminForSensitiveTarget(ctx, req.OperatorID, roleSuper || targetSuper); err != nil {
			return err
		}

		userIDStrs := make([]string, 0, len(ids))
		for _, id := range ids {
			userIDStrs = append(userIDStrs, strconv.FormatUint(id, 10))
		}

		// 成员绑定写本事务：非 Tx 版本走 enforcer 自己的连接，
		// 那是另一条连接上的脏写 —— 本事务回滚时它不会跟着回滚。
		changed, err := casbin.ReplaceRoleUsersTx(ctx, tx, role.RoleCode, userIDStrs)
		if err != nil {
			return fmt.Errorf("保存角色用户失败: %w", err)
		}
		if changed {
			// 内存 enforcer 提交后才会与实际一致：落成任务，提交后立刻试一次。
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
	return &admindto.RoleUserSaveResp{RoleID: req.RoleID}, nil
}

func (s *Service) RolePermissionTree(ctx context.Context, roleID uint64) (res *admindto.RolePermissionTreeResp, err error) {
	role, err := s.rm.GetByID(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, adminenums.Err(adminenums.ErrRoleNotFound)
	}

	all, err := s.mm.ListAll(ctx)
	if err != nil {
		return nil, err
	}

	permissions, err := casbin.GetRolePermissions(role.RoleCode)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(permissions))
	for _, p := range permissions {
		codes = append(codes, p[2])
	}

	ids, err := s.mm.ListMenuIDsByPermissionCodes(ctx, codes)
	if err != nil {
		return nil, err
	}
	checked := ids

	return &admindto.RolePermissionTreeResp{
		RoleID:   role.ID,
		RoleCode: role.RoleCode,
		RoleName: role.RoleName,
		MenuIDs:  checked,
		Tree:     buildPermissionTree(all, checked),
	}, nil
}

func (s *Service) ListEnabledPermissions(ctx context.Context) ([]admindto.PermBrief, error) {
	entities, err := s.mm.EnabledPermissions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]admindto.PermBrief, 0, len(entities))
	for _, e := range entities {
		out = append(out, admindto.PermBrief{
			PermissionCode: e.PermissionCode,
			PermissionName: e.PermissionName,
			APIPath:        e.APIPath,
			APIMethod:      e.APIMethod,
			Status:         e.Status,
		})
	}
	return out, nil
}

func (s *Service) ListByCodes(ctx context.Context, codes []string) ([]admindto.PermBrief, error) {
	entities, err := s.mm.ListByCodes(ctx, codes)
	if err != nil {
		return nil, err
	}

	result := make([]admindto.PermBrief, 0, len(entities))
	for _, e := range entities {
		result = append(result, admindto.PermBrief{
			PermissionCode: e.PermissionCode,
			PermissionName: e.PermissionName,
			APIPath:        e.APIPath,
			APIMethod:      e.APIMethod,
			Status:         e.Status,
		})
	}
	return result, nil
}

// ListByPathMethod 返回 api_path/api_method 命中的目录项（含被停用的）。
// 供启动核对检查「页面/写入口复用的鉴权对象是否确有对应策略行」。
func (s *Service) ListByPathMethod(ctx context.Context, path, method string) ([]admindto.PermBrief, error) {
	entities, err := s.mm.ListByPathMethod(ctx, path, method)
	if err != nil {
		return nil, err
	}
	result := make([]admindto.PermBrief, 0, len(entities))
	for _, e := range entities {
		result = append(result, admindto.PermBrief{
			PermissionCode: e.PermissionCode,
			PermissionName: e.PermissionName,
			APIPath:        e.APIPath,
			APIMethod:      e.APIMethod,
			Status:         e.Status,
		})
	}
	return result, nil
}

func (s *Service) ExistsEnabledCode(ctx context.Context, code string) (bool, error) {
	return s.mm.ExistsEnabledCode(ctx, code)
}

// listEnabledRolesCached 把启用角色快照并入统一缓存（角色启停变化时随菜单缓存一起失效）。
func (s *Service) listEnabledRolesCached(ctx context.Context) ([]adminmodel.RoleEntity, error) {
	if s.roleCache == nil {
		return s.rm.ListBasicAll(ctx, true)
	}
	return s.roleCache.Remember(ctx, "enabled", func(loadCtx context.Context) ([]adminmodel.RoleEntity, error) {
		rows, err := s.rm.ListBasicAll(loadCtx, true)
		if err != nil {
			return nil, err
		}
		if rows == nil {
			return []adminmodel.RoleEntity{}, nil
		}
		return rows, nil
	})
}

// ActiveAdminIDsByRoleCode 按角色码查询当前处于启用状态的管理员 ID 列表（升序去重）。
func (s *Service) ActiveAdminIDsByRoleCode(ctx context.Context, roleCode string) ([]uint64, error) {
	roleCode = strings.TrimSpace(roleCode)
	if roleCode == "" || s == nil || s.rm == nil || s.am == nil {
		return nil, nil
	}
	role, err := s.rm.GetByCode(ctx, roleCode)
	if err != nil {
		return nil, err
	}
	if role == nil || role.Status != adminmodel.RoleStatusEnabled {
		return nil, nil
	}
	rawIDs, err := casbin.GetUserIDsByRoleCode(role.RoleCode)
	if err != nil {
		return nil, err
	}
	if len(rawIDs) == 0 {
		return nil, nil
	}
	seen := make(map[uint64]struct{}, len(rawIDs))
	ids := make([]uint64, 0, len(rawIDs))
	for _, raw := range rawIDs {
		id, perr := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
		if perr != nil || id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return s.am.FilterActiveIDs(ctx, ids)
}

// resourcePoliciesTx 只授予显式勾选的资源。目录和父页面只表达层级，不能隐式扩大授权。
func (s *Service) resourcePoliciesTx(ctx context.Context, tx *gorm.DB, ids []uint64) ([][3]string, []string, error) {
	ids = uniqueIDs(ids)
	rows, err := s.mm.LockByIDsTx(ctx, tx, ids)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) != len(ids) {
		return nil, nil, adminenums.Err(adminenums.ErrMenuNotFound)
	}
	var policies [][3]string
	var codes []string
	for _, r := range rows {
		if r.Type != adminmodel.MenuTypeMenu || r.PermissionCode == nil || r.Status != adminmodel.MenuStatusEnabled || r.APIPath == "" || r.APIMethod == "" {
			return nil, nil, adminenums.Err(adminenums.ErrPermissionNotFound)
		}
		policies = append(policies, [3]string{r.APIPath, r.APIMethod, *r.PermissionCode})
		codes = append(codes, *r.PermissionCode)
	}
	return policies, codes, nil
}
