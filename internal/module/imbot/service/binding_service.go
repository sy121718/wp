package imbotservice

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	"go_wp/pkg/cache"
	"go_wp/pkg/clock"
	"go_wp/pkg/im"
	"go_wp/pkg/utils"
)

const (
	bindCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	bindCodeLength   = 6
	bindCodeTTL      = 5 * time.Minute
	bindCodePrefix   = "imbot:bindcode:"
)

type bindCodeEntry struct {
	AdminUserID uint64
	ExpiresAt   time.Time
}

// IssueBindCode 为当前登录管理员生成 5 分钟有效的一次性 6 位 IM 绑定码。
func (s *Service) IssueBindCode(ctx context.Context, adminUserID uint64) (*imbotdto.BindCodeResp, error) {
	if s == nil || adminUserID == 0 {
		return nil, imbotenums.Err(imbotenums.ErrImBadParam)
	}
	code, err := generateReadableCode(bindCodeLength)
	if err != nil {
		return nil, err
	}
	if err := s.saveBindCode(ctx, code, adminUserID); err != nil {
		return nil, err
	}
	return &imbotdto.BindCodeResp{
		Code:         code,
		Command:      "/bind " + code,
		ExpiresInSec: int(bindCodeTTL.Seconds()),
	}, nil
}

// ConsumeBindCodeAndBind 核销一次性绑定码并将外部 IM 账号绑定到对应后台管理员。
func (s *Service) ConsumeBindCodeAndBind(ctx context.Context, botID, externalUserID, externalName, code string) (uint64, error) {
	if s == nil || s.bindings == nil {
		return 0, imbotenums.Err(imbotenums.ErrImBadParam)
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	botID = strings.TrimSpace(botID)
	externalUserID = strings.TrimSpace(externalUserID)
	if code == "" || botID == "" || externalUserID == "" {
		return 0, imbotenums.Err(imbotenums.ErrImBindBad)
	}
	adminID, ok := s.popBindCode(ctx, code)
	if !ok || adminID == 0 {
		return 0, imbotenums.Err(imbotenums.ErrImBindBad)
	}
	if s.adminStates != nil {
		active, err := s.adminStates.AdminActive(ctx, adminID)
		if err != nil || !active {
			return 0, imbotenums.Err(imbotenums.ErrImBindBad)
		}
	}
	now := clock.Now(ctx)
	err := s.bindings.Upsert(ctx, &imbotmodel.AdminBindingEntity{
		BotID:          botID,
		ExternalUserID: externalUserID,
		ExternalName:   strings.TrimSpace(externalName),
		AdminUserID:    adminID,
		AllowWrite:     true,
		Status:         imbotenums.StatusEnabled,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		return 0, err
	}
	return adminID, nil
}

// ListBindings 查询管理员 IM 绑定关系；超管看全部，普通管理员只看本人。
func (s *Service) ListBindings(ctx context.Context, adminUserID uint64, isSuper bool) ([]imbotdto.AdminBindingResp, error) {
	if s == nil || s.bindings == nil {
		return nil, nil
	}
	var rows []*imbotmodel.AdminBindingEntity
	var err error
	if isSuper {
		rows, err = s.bindings.List(ctx)
	} else {
		rows, err = s.bindings.ListByAdmin(ctx, adminUserID)
	}
	if err != nil {
		return nil, err
	}

	bots, err := s.bots.List(ctx)
	if err != nil {
		return nil, err
	}
	botMap := make(map[string]*imbotmodel.BotEntity, len(bots))
	for _, b := range bots {
		botMap[b.ID] = b
	}

	adminIDs := make([]uint64, 0, len(rows))
	for _, r := range rows {
		adminIDs = append(adminIDs, r.AdminUserID)
	}
	adminNames := make(map[uint64]string, len(rows))
	if s.admins != nil && len(adminIDs) > 0 {
		basics, err := s.admins.AdminsByIDs(ctx, adminIDs)
		if err != nil {
			return nil, err
		}
		for id, b := range basics {
			name := strings.TrimSpace(b.DisplayName)
			if name == "" {
				name = strings.TrimSpace(b.Username)
			}
			adminNames[id] = name
		}
	}

	out := make([]imbotdto.AdminBindingResp, 0, len(rows))
	for _, r := range rows {
		var botName, botPlat string
		if b := botMap[r.BotID]; b != nil {
			botName = b.Name
			botPlat = b.Platform
		}
		adminName := adminNames[r.AdminUserID]
		if adminName == "" {
			adminName = fmt.Sprintf("#%d", r.AdminUserID)
		}
		out = append(out, imbotdto.AdminBindingResp{
			CanUnbind:      isSuper || r.AdminUserID == adminUserID,
			ID:             r.ID,
			BotID:          r.BotID,
			BotName:        botName,
			BotPlatform:    botPlat,
			ExternalUserID: r.ExternalUserID,
			ExternalName:   r.ExternalName,
			AdminUserID:    r.AdminUserID,
			AdminName:      adminName,
			AllowWrite:     r.AllowWrite,
			Status:         r.Status,
			CreateTime:     utils.NewJSONTime(r.CreatedAt),
			CreatedAt:      r.CreatedAt,
		})
	}
	return out, nil
}

// DeleteBinding 解除一条 IM 绑定关系；非超管只能解绑自己的绑定。
func (s *Service) DeleteBinding(ctx context.Context, operatorID uint64, isSuper bool, id int64) error {
	if s == nil || s.bindings == nil || id <= 0 {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	row, err := s.bindings.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return err
	}
	if !isSuper && row.AdminUserID != operatorID {
		return imbotenums.Err(imbotenums.ErrImBindDeny)
	}
	n, err := s.bindings.DeleteByID(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return imbotenums.Err(imbotenums.ErrImNotFound)
	}
	return nil
}

func (s *Service) saveBindCode(ctx context.Context, code string, adminUserID uint64) error {
	if cli, err := cache.GetRedis(); err == nil && cli != nil {
		return cli.Set(ctx, bindCodePrefix+code, strconv.FormatUint(adminUserID, 10), bindCodeTTL).Err()
	}
	now := clock.Now(ctx)
	s.bindMu.Lock()
	for k, v := range s.bindCodes {
		if !v.ExpiresAt.After(now) {
			delete(s.bindCodes, k)
		}
	}
	s.bindCodes[code] = bindCodeEntry{
		AdminUserID: adminUserID,
		ExpiresAt:   now.Add(bindCodeTTL),
	}
	s.bindMu.Unlock()
	return nil
}

func (s *Service) popBindCode(ctx context.Context, code string) (uint64, bool) {
	if cli, err := cache.GetRedis(); err == nil && cli != nil {
		val, gerr := cli.GetDel(ctx, bindCodePrefix+code).Result()
		if gerr != nil {
			return 0, false
		}
		id, perr := strconv.ParseUint(strings.TrimSpace(val), 10, 64)
		return id, perr == nil && id > 0
	}
	now := clock.Now(ctx)
	s.bindMu.Lock()
	entry, ok := s.bindCodes[code]
	if ok {
		delete(s.bindCodes, code)
	}
	s.bindMu.Unlock()
	if !ok || !entry.ExpiresAt.After(now) {
		return 0, false
	}
	return entry.AdminUserID, true
}

func generateReadableCode(length int) (string, error) {
	var b strings.Builder
	b.Grow(length)
	max := big.NewInt(int64(len(bindCodeAlphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(bindCodeAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// ListAdminBindings 返回全部管理员 IM 绑定关系，供 BridgePort 使用。
func (s *Service) ListAdminBindings(ctx context.Context) ([]imbotdto.AdminBindingResp, error) {
	return s.ListBindings(ctx, 0, true)
}

// FindBindingByExternal 按机器人与外部 IM 用户 ID 查找启用中的管理员绑定。
func (s *Service) FindBindingByExternal(ctx context.Context, botID, externalUserID string) (*imbotdto.AdminBindingResp, error) {
	if s == nil || s.bindings == nil {
		return nil, nil
	}
	row, err := s.bindings.GetByExternal(ctx, botID, externalUserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if s.adminStates != nil {
		active, aerr := s.adminStates.AdminActive(ctx, row.AdminUserID)
		if aerr != nil || !active {
			return nil, nil
		}
	}
	return &imbotdto.AdminBindingResp{
		ID:             row.ID,
		BotID:          row.BotID,
		ExternalUserID: row.ExternalUserID,
		ExternalName:   row.ExternalName,
		AdminUserID:    row.AdminUserID,
		AllowWrite:     row.AllowWrite,
		Status:         row.Status,
		CreateTime:     utils.NewJSONTime(row.CreatedAt),
		CreatedAt:      row.CreatedAt,
	}, nil
}

// SendDirectViaBinding 通过指定机器人与外部 IM 用户 ID 发送私聊消息并返回平台消息 ID。
func (s *Service) SendDirectViaBinding(ctx context.Context, botID, externalUserID, text string) (string, error) {
	if s == nil || strings.TrimSpace(botID) == "" || strings.TrimSpace(externalUserID) == "" || strings.TrimSpace(text) == "" {
		return "", imbotenums.Err(imbotenums.ErrImBadParam)
	}
	res, err := s.sendMessageWithBot(ctx, botID, im.OutboundMessage{
		TargetType: im.TargetUser,
		TargetID:   strings.TrimSpace(externalUserID),
		Markdown:   text,
		Text:       text,
	})
	if err != nil {
		return "", err
	}
	return res.MessageID, nil
}

// SendDirectToAdmin 向指定管理员已绑定的在线私聊渠道发送消息。
func (s *Service) SendDirectToAdmin(ctx context.Context, adminUserID uint64, text string) (botID, externalUserID, msgID string, err error) {
	if s == nil || s.bindings == nil || adminUserID == 0 || strings.TrimSpace(text) == "" {
		return "", "", "", imbotenums.Err(imbotenums.ErrImBadParam)
	}
	rows, err := s.bindings.ListByAdmin(ctx, adminUserID)
	if err != nil {
		return "", "", "", err
	}
	if len(rows) == 0 {
		return "", "", "", imbotenums.Err(imbotenums.ErrImNotFound)
	}
	var fallback *imbotmodel.AdminBindingEntity
	for _, r := range rows {
		if r.Status != imbotenums.StatusEnabled {
			continue
		}
		if fallback == nil {
			fallback = r
		}
		s.rtMu.RLock()
		mb := s.managed[r.BotID]
		s.rtMu.RUnlock()
		if mb != nil && mb.driver != nil && mb.driver.Status().State == im.StateConnected {
			fallback = r
			break
		}
	}
	if fallback == nil {
		return "", "", "", imbotenums.Err(imbotenums.ErrImNotFound)
	}
	msgID, err = s.SendDirectViaBinding(ctx, fallback.BotID, fallback.ExternalUserID, text)
	if err != nil {
		return "", "", "", err
	}
	return fallback.BotID, fallback.ExternalUserID, msgID, nil
}

func (s *Service) pickBindingForAdmin(ctx context.Context, adminUserID uint64) (*imbotmodel.AdminBindingEntity, error) {
	if s == nil || s.bindings == nil || adminUserID == 0 {
		return nil, imbotenums.Err(imbotenums.ErrImBadParam)
	}
	rows, err := s.bindings.ListByAdmin(ctx, adminUserID)
	if err != nil {
		return nil, err
	}
	var fallback *imbotmodel.AdminBindingEntity
	for _, r := range rows {
		if r.Status != imbotenums.StatusEnabled {
			continue
		}
		if fallback == nil {
			fallback = r
		}
		s.rtMu.RLock()
		mb := s.managed[r.BotID]
		s.rtMu.RUnlock()
		if mb != nil && mb.driver != nil && mb.driver.Status().State == im.StateConnected {
			return r, nil
		}
	}
	if fallback == nil {
		return nil, imbotenums.Err(imbotenums.ErrImNotFound)
	}
	return fallback, nil
}

// OpenDedicatedRoom 为访客会话创建「一客一专属群」（如飞书），不支持建群的平台返回 supported=false。
func (s *Service) OpenDedicatedRoom(ctx context.Context, adminUserID uint64, roomName, description string) (botID, externalUserID, chatID string, supported bool, err error) {
	b, err := s.pickBindingForAdmin(ctx, adminUserID)
	if err != nil {
		return "", "", "", false, err
	}
	drv, err := s.activeOrBuiltDriver(ctx, b.BotID)
	if err != nil {
		return "", "", "", false, err
	}
	rm, ok := drv.(im.RoomManager)
	if !ok {
		return "", "", "", false, nil
	}
	chatID, err = rm.CreateRoom(ctx, roomName, description, []string{b.ExternalUserID})
	if err != nil {
		return "", "", "", true, err
	}
	return b.BotID, b.ExternalUserID, chatID, true, nil
}

// SendToRoom 向指定的专属接待群发送文本/Markdown 消息。
func (s *Service) SendToRoom(ctx context.Context, botID, chatID, text string) (string, error) {
	if s == nil || strings.TrimSpace(botID) == "" || strings.TrimSpace(chatID) == "" || strings.TrimSpace(text) == "" {
		return "", imbotenums.Err(imbotenums.ErrImBadParam)
	}
	res, err := s.sendMessageWithBot(ctx, botID, im.OutboundMessage{
		TargetType: im.TargetChat,
		TargetID:   strings.TrimSpace(chatID),
		Markdown:   text,
		Text:       text,
	})
	if err != nil {
		return "", err
	}
	return res.MessageID, nil
}

// CloseDedicatedRoom 在结单或交回 AI 时自动解散访客专属群。
func (s *Service) CloseDedicatedRoom(ctx context.Context, botID, chatID string) error {
	if s == nil || strings.TrimSpace(botID) == "" || strings.TrimSpace(chatID) == "" {
		return nil
	}
	drv, err := s.activeOrBuiltDriver(ctx, botID)
	if err != nil {
		return err
	}
	rm, ok := drv.(im.RoomManager)
	if !ok {
		return nil
	}
	return rm.DissolveRoom(ctx, strings.TrimSpace(chatID))
}

// InspectBotCapabilities 调用平台能力体检接口并返回权限明细报告。
func (s *Service) InspectBotCapabilities(ctx context.Context, botID string) (*im.CapabilityReport, error) {
	drv, err := s.activeOrBuiltDriver(ctx, strings.TrimSpace(botID))
	if err != nil {
		return nil, err
	}
	inspector, ok := drv.(im.PlatformInspector)
	if !ok {
		return &im.CapabilityReport{AppID: botID}, nil
	}
	return inspector.InspectCapabilities(ctx)
}

// ListBotDirectoryUsers 从支持通讯录的 IM 平台实时拉取可见成员列表。
func (s *Service) ListBotDirectoryUsers(ctx context.Context, botID string) ([]im.ExternalUser, error) {
	drv, err := s.activeOrBuiltDriver(ctx, strings.TrimSpace(botID))
	if err != nil {
		return nil, err
	}
	inspector, ok := drv.(im.PlatformInspector)
	if !ok {
		return nil, nil
	}
	return inspector.ListDirectoryUsers(ctx, 100)
}

// DirectBindAdmin 管理员在后台从飞书通讯录选中员工并直接完成绑定。
// 非超管仅允许自助绑定本人账号，且禁止劫持他人（含超管）已绑定的外部 IM 账号或自行把只读委托升为写委托。
func (s *Service) DirectBindAdmin(ctx context.Context, operatorID uint64, isSuper bool, req *imbotdto.DirectBindReq) error {
	if s == nil || s.bindings == nil || req == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	if err := req.Validate(); err != nil {
		return err
	}
	if operatorID == 0 || (!isSuper && req.AdminUserID != operatorID) {
		return imbotenums.Err(imbotenums.ErrImBindDeny)
	}
	if s.bots != nil {
		if _, err := s.bots.Get(ctx, req.BotID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return imbotenums.Err(imbotenums.ErrImNotFound)
			}
			return err
		}
	}
	if s.adminStates != nil {
		active, err := s.adminStates.AdminActive(ctx, req.AdminUserID)
		if err != nil || !active {
			return imbotenums.Err(imbotenums.ErrImBindBad)
		}
	}
	extName := req.ExternalName
	if extName == "" {
		if users, uerr := s.ListBotDirectoryUsers(ctx, req.BotID); uerr == nil {
			for _, u := range users {
				if u.OpenID == req.ExternalUserID && u.Name != "" {
					extName = u.Name
					break
				}
			}
		}
	}
	allowWrite := true
	if req.AllowWrite != nil {
		allowWrite = *req.AllowWrite
	}
	now := clock.Now(ctx)
	return s.bindings.InTx(ctx, func(tx *gorm.DB) error {
		existing, gerr := s.bindings.GetByExternalAnyTx(ctx, tx, req.BotID, req.ExternalUserID)
		if gerr != nil && !errors.Is(gerr, gorm.ErrRecordNotFound) {
			return gerr
		}
		if existing != nil && !isSuper {
			// 禁止非超管覆写他人（含超管）既有的外部 IM 绑定（无论启用或停用）。
			if existing.AdminUserID != operatorID {
				return imbotenums.Err(imbotenums.ErrImBindDeny)
			}
			// 禁止非超管自行将只读委托升级为可写委托。
			if !existing.AllowWrite && allowWrite {
				return imbotenums.Err(imbotenums.ErrImBindDeny)
			}
		}
		return s.bindings.UpsertTx(ctx, tx, &imbotmodel.AdminBindingEntity{
			BotID:          req.BotID,
			ExternalUserID: req.ExternalUserID,
			ExternalName:   extName,
			AdminUserID:    req.AdminUserID,
			AllowWrite:     allowWrite,
			Status:         imbotenums.StatusEnabled,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	})
}
