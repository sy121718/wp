package mailservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/captcha"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/seo"
)

// SaveList 新建或编辑订阅列表。
func (s *Service) SaveList(ctx context.Context, req *maildto.SaveListReq) (*maildto.ListItem, error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	now := time.Now()
	desc := nullable(req.Description)
	if req.ID > 0 {
		if _, err := s.m.GetList(ctx, req.ID); err != nil {
			return nil, mailenums.Err(mailenums.ErrListNotFound)
		}
		// 更新是唯一写；包事务保持与创建一致的边界（回读在事务外）。
		if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			return s.m.UpdateListFieldsTx(ctx, tx, req.ID, map[string]any{
				"name": strings.TrimSpace(req.Name), "description": desc,
				"double_opt_in": req.DoubleOptIn, "is_public": req.IsPublic, "update_time": now,
			})
		}); err != nil {
			return nil, err
		}
	} else {
		e := &mailmodel.MailListEntity{
			Name: strings.TrimSpace(req.Name), Description: strPtr(strings.TrimSpace(req.Description)),
			DoubleOptIn: req.DoubleOptIn, IsPublic: req.IsPublic,
		}
		if req.Description == "" {
			e.Description = nil
		}
		if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			return s.m.CreateListTx(ctx, tx, e)
		}); err != nil {
			return nil, err
		}
		req.ID = e.ID
	}
	e, err := s.m.GetList(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return listItemOf(e), nil
}

// ListLists 列订阅列表。
func (s *Service) ListLists(ctx context.Context, publicOnly bool) ([]*maildto.ListItem, error) {
	list, err := s.m.ListLists(ctx, publicOnly)
	if err != nil {
		return nil, err
	}
	out := make([]*maildto.ListItem, 0, len(list))
	for _, e := range list {
		out = append(out, listItemOf(e))
	}
	return out, nil
}

// DeleteList 删除列表及其订阅关系。
func (s *Service) DeleteList(ctx context.Context, id uint64) error {
	if _, err := s.m.GetList(ctx, id); err != nil {
		return mailenums.Err(mailenums.ErrListNotFound)
	}
	return s.m.DeleteList(ctx, id)
}

// ContactListMemberships 返回联系人所在公共列表及订阅状态。
func (s *Service) ContactListMemberships(ctx context.Context, contactID uint64) ([]maildto.ListMemberItem, error) {
	rows, err := s.m.MemberListsOfContact(ctx, contactID)
	if err != nil {
		return nil, err
	}
	out := make([]maildto.ListMemberItem, 0, len(rows))
	for _, r := range rows {
		desc := ""
		if r.Description != nil {
			desc = *r.Description
		}
		out = append(out, maildto.ListMemberItem{
			ListID: r.ListID, Name: r.Name, Description: desc, Status: r.Status,
		})
	}
	return out, nil
}

// Subscribe 处理公共订阅：double opt-in 时为 pending 并发确认邮件，否则直接 active。
// 公共表单必须带有效验证码（与登录同一套 pkg/captcha），验证码一次性消费。
func (s *Service) Subscribe(ctx context.Context, req *maildto.SubscribeReq) (*maildto.SubscribeResp, error) {
	if req == nil || strings.TrimSpace(req.Email) == "" {
		return nil, mailenums.Err(mailenums.ErrEmailRequired)
	}
	if !captcha.Get().Verify(strings.TrimSpace(req.CaptchaID), strings.TrimSpace(req.Captcha), true) {
		return nil, mailenums.Err(mailenums.ErrCaptchaInvalid)
	}
	email := strings.TrimSpace(req.Email)
	if !strings.Contains(email, "@") {
		return nil, mailenums.Err(mailenums.ErrEmailInvalid)
	}
	list, err := s.m.GetList(ctx, req.ListID)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrListNotFound)
	}
	// 公共订阅表单只能订阅公开列表；非公开列表的加入走后台导入/定向渠道。
	if !list.IsPublic {
		return nil, mailenums.Err(mailenums.ErrListNotFound)
	}
	contact, cerr := s.ensureContactForSubscribe(ctx, email, req.ConsentIP, !list.DoubleOptIn)
	if cerr != nil {
		return nil, cerr
	}
	now := time.Now()
	status := mailmodel.ListMemberStatusActive
	if list.DoubleOptIn {
		status = mailmodel.ListMemberStatusPending
	}
	if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.UpsertListMemberTx(ctx, tx, &mailmodel.MailListMemberEntity{
			ListID: list.ID, ContactID: contact.ID, Status: status,
			SubscribedAt: &now, ConsentSource: strPtr("form"), ConsentIP: strPtr(req.ConsentIP),
		})
	}); uerr != nil {
		return nil, uerr
	}
	if list.DoubleOptIn {
		// 发送确认邮件（事务类，带签名确认链接）；失败不阻断订阅记录，但要留痕。
		if serr := s.sendOptInConfirmation(ctx, contact, list); serr != nil {
			logger.Scene("mail").With("contact_id", contact.ID).With("list_id", list.ID).
				Error(serr, "double opt-in 确认邮件发送失败（订阅记录已保留）")
		}
		return &maildto.SubscribeResp{Status: status}, nil
	}
	return &maildto.SubscribeResp{Status: status}, nil
}

// ensureContactForSubscribe 保证订阅人存在；double opt-in 未确认前联系人保持 pending（不置 subscribed）。
func (s *Service) ensureContactForSubscribe(ctx context.Context, email, ip string, confirmed bool) (*mailmodel.MailContactEntity, error) {
	contact, err := s.m.GetContactByEmail(ctx, email)
	if err == nil {
		return contact, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	status := mailmodel.ContactStatusPending
	if confirmed {
		status = mailmodel.ContactStatusSubscribed
	}
	e := &mailmodel.MailContactEntity{
		Email: email, Source: mailmodel.ContactSourceSubscribe,
		Status: status, ConsentSource: strPtr("form"),
	}
	now := time.Now()
	e.SubscribedAt = &now
	if cerr := s.m.CreateContact(ctx, e); cerr != nil {
		// 并发订阅同一地址：唯一约束冲突时重新读取。
		again, gerr := s.m.GetContactByEmail(ctx, email)
		if gerr == nil {
			return again, nil
		}
		return nil, cerr
	}
	return e, nil
}

// ConfirmDoubleOptIn 校验确认 token 并把 pending 订阅置为 active。
func (s *Service) ConfirmDoubleOptIn(ctx context.Context, token string) (string, error) {
	p, err := s.ParseTrackToken(token)
	if err != nil {
		return "", err
	}
	// 确认 token 的载荷：contactID 在 ContactID 位，listID 在 CampaignID 位；用途必须是 optin。
	contactID, listID := p.ContactID, p.CampaignID
	if contactID == 0 || listID == 0 {
		return "", errors.New("确认链接缺少联系人信息")
	}
	if err := assertTrackPurpose(p, maildto.TrackPurposeOptIn); err != nil {
		return "", err
	}
	contact, gerr := s.m.GetContact(ctx, contactID)
	if gerr != nil {
		return "", mailenums.Err(mailenums.ErrContactNotFound)
	}
	now := time.Now()
	if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.m.UpdateListMemberStatusTx(ctx, tx, listID, contactID,
			mailmodel.ListMemberStatusActive, now); err != nil {
			return err
		}
		return s.m.UpdateContactFieldsTx(ctx, tx, contactID, map[string]any{
			"status": mailmodel.ContactStatusSubscribed, "subscribed_at": now, "update_time": now,
		})
	}); uerr != nil {
		return "", uerr
	}
	// 注意：列表与分群是两张表、各自 id 序列，不能把 listID 当 segmentID 触发；
	// 分群加入由 ScanSegmentJoins 按条件树水位扫描负责。
	return contact.Email, nil
}

// PreferenceCenter 按偏好中心 token 渲染偏好中心。
func (s *Service) PreferenceCenter(ctx context.Context, token string) (*maildto.PreferenceCenterView, error) {
	p, err := s.ParseTrackToken(token)
	if err != nil {
		return nil, err
	}
	if err := assertTrackPurpose(p, maildto.TrackPurposePreference); err != nil {
		return nil, err
	}
	if p.ContactID == 0 {
		return nil, errors.New("偏好中心链接缺少联系人信息")
	}
	contact, gerr := s.m.GetContact(ctx, p.ContactID)
	if gerr != nil {
		return nil, mailenums.Err(mailenums.ErrContactNotFound)
	}
	members, merr := s.ContactListMemberships(ctx, contact.ID)
	if merr != nil {
		return nil, merr
	}
	return &maildto.PreferenceCenterView{Email: contact.Email, Lists: members, Token: token}, nil
}

// UpdatePreferences 保存偏好中心勾选：subscribed 为订阅，unsubscribed 退订；全部退订即写抑制。
func (s *Service) UpdatePreferences(ctx context.Context, token string, listIDs []uint64, action string) error {
	p, err := s.ParseTrackToken(token)
	if err != nil {
		return err
	}
	if err := assertTrackPurpose(p, maildto.TrackPurposePreference); err != nil {
		return err
	}
	if p.ContactID == 0 {
		return errors.New("偏好中心链接缺少联系人信息")
	}
	contact, gerr := s.m.GetContact(ctx, p.ContactID)
	if gerr != nil {
		return mailenums.Err(mailenums.ErrContactNotFound)
	}
	now := time.Now()
	selected := map[uint64]bool{}
	for _, id := range listIDs {
		selected[id] = true
	}
	// 偏好中心按「勾选 = 订阅、未勾选 = 退订」保存：以该联系人的公共列表全集为基准求差，
	// 只对提交的 listIDs 置 active 会让「取消勾选」永远无效。
	publicLists, lerr := s.m.ListLists(ctx, true)
	if lerr != nil {
		return lerr
	}
	activeIDs := make([]uint64, 0, len(publicLists))
	unsubIDs := make([]uint64, 0, len(publicLists))
	for _, l := range publicLists {
		if selected[l.ID] {
			activeIDs = append(activeIDs, l.ID)
		} else {
			unsubIDs = append(unsubIDs, l.ID)
		}
	}
	if action == "unsubscribe" {
		// 全部退订 = 所有公共列表都置退订。
		activeIDs = nil
		unsubIDs = unsubIDs[:0]
		for _, l := range publicLists {
			unsubIDs = append(unsubIDs, l.ID)
		}
	}
	// 列表状态更新与「全部退订 → 写抑制」在同一事务内完成，避免半截状态。
	if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		// 新增勾选走 Upsert：联系人此前不在该列表时，纯 UPDATE 影响 0 行，勾选落不了库。
		for _, id := range activeIDs {
			if err := s.m.UpsertListMemberTx(ctx, tx, &mailmodel.MailListMemberEntity{
				ListID: id, ContactID: contact.ID, Status: mailmodel.ListMemberStatusActive,
				SubscribedAt: &now, ConsentSource: strPtr("preference"),
			}); err != nil {
				return err
			}
		}
		for _, id := range unsubIDs {
			if err := s.m.UpdateListMemberStatusTx(ctx, tx, id, contact.ID, mailmodel.ListMemberStatusUnsubscribed, now); err != nil {
				return err
			}
		}
		if action != "unsubscribe" {
			return nil
		}
		// 全部退订：无条件把联系人状态与该联系人的所有列表关系置退订并写抑制，
		// 不再依赖「所属公共列表全不活跃」才落抑制 —— 只订阅过非公开列表的联系人否则永远拦不住。
		if uerr := s.m.UpdateContactStatusByEmailTx(ctx, tx, contact.Email, mailmodel.ContactStatusUnsubscribed, now); uerr != nil {
			return uerr
		}
		if uerr := s.m.UpdateListMembersStatusByContactTx(ctx, tx, contact.ID, mailmodel.ListMemberStatusUnsubscribed, now); uerr != nil {
			return uerr
		}
		return s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
			Email: contact.Email, Reason: mailmodel.SuppressionReasonUnsubscribe, Source: strPtr("preference"),
		})
	}); uerr != nil {
		return uerr
	}
	if action == "unsubscribe" {
		// 真实退订入口触发 contact_unsubscribed 自动化（失败不影响退订本身）。
		s.OnContactUnsubscribed(ctx, contact.ID)
	}
	return nil
}

// UnsubscribeAll 把联系人全部退订：状态置 unsubscribed 并写抑制。
func (s *Service) UnsubscribeAll(ctx context.Context, email, source string) error {
	now := time.Now()
	contact, err := s.m.GetContactByEmail(ctx, email)
	if err != nil {
		return mailenums.Err(mailenums.ErrContactNotFound)
	}
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpdateContactStatusByEmailTx(ctx, tx, email, mailmodel.ContactStatusUnsubscribed, now); uerr != nil {
			return uerr
		}
		if aerr := s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
			Email: contact.Email, Reason: mailmodel.SuppressionReasonUnsubscribe, Source: strPtr(source),
		}); aerr != nil {
			return aerr
		}
		return s.m.UpdateListMembersStatusByContactTx(ctx, tx, contact.ID, mailmodel.ListMemberStatusUnsubscribed, now)
	}); err != nil {
		return err
	}
	// 提交后触发 contact_unsubscribed 自动化（失败不影响退订本身）。
	s.OnContactUnsubscribed(ctx, contact.ID)
	return nil
}

// ExportContactData 导出联系人的个人数据（GDPR 访问权），导出动作写入追加式审计。
func (s *Service) ExportContactData(ctx context.Context, contactID uint64, operatorID, operatorName string) ([]byte, error) {
	contact, err := s.m.GetContact(ctx, contactID)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrContactNotFound)
	}
	if aerr := s.m.InsertGDPRAuditTx(ctx, nil, &mailmodel.MailGDPRAuditEntity{
		Module: "mail", SettingKey: gdprAuditExportKey,
		OldValue: "", NewValue: "contact:" + strconv.FormatUint(contactID, 10),
		OperatorID: operatorID, OperatorName: operatorName, CreateTime: time.Now(),
	}); aerr != nil {
		return nil, aerr
	}
	members, _ := s.ContactListMemberships(ctx, contact.ID)
	payload := map[string]any{
		"contact": map[string]any{
			"id": contact.ID, "email": contact.Email, "name": contact.Name,
			"status": contact.Status, "source": contact.Source, "tags": contact.Tags,
			"attributes": contact.Attributes, "subscribedAt": contact.SubscribedAt,
			"consentSource": contact.ConsentSource, "createTime": contact.CreateTime,
		},
		"lists": members,
	}
	return json.Marshal(payload)
}

// EraseContactData 删除联系人（GDPR 被遗忘权）：保留哈希邮箱的抑制记录，防再发。
// 审计行与删除同事务写入（删完联系人后仍能追溯谁在何时执行了删除）。
func (s *Service) EraseContactData(ctx context.Context, contactID uint64, operatorID, operatorName string) error {
	contact, err := s.m.GetContact(ctx, contactID)
	if err != nil {
		return mailenums.Err(mailenums.ErrContactNotFound)
	}
	hash := hashEmail(contact.Email)
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if aerr := s.m.AddSuppressionTx(ctx, tx, &mailmodel.MailSuppressionEntity{
			Email: hash, Reason: mailmodel.SuppressionReasonManual, Source: strPtr("gdpr_erase"),
			Note: strPtr("GDPR 删除：保留哈希邮箱防止再次打扰"),
		}); aerr != nil {
			return aerr
		}
		if derr := s.m.DeleteListMembersByContactTx(ctx, tx, contact.ID); derr != nil {
			return derr
		}
		_, derr := s.m.DeleteContactsByIDsTx(ctx, tx, []uint64{contact.ID})
		if derr != nil {
			return derr
		}
		return s.m.InsertGDPRAuditTx(ctx, tx, &mailmodel.MailGDPRAuditEntity{
			Module: "mail", SettingKey: gdprAuditEraseKey,
			OldValue: "contact:" + strconv.FormatUint(contactID, 10), NewValue: "erased;hash=" + hash,
			OperatorID: operatorID, OperatorName: operatorName, CreateTime: time.Now(),
		})
	}); err != nil {
		return err
	}
	return nil
}

// GDPR 审计的 setting_key（同一模块内的两类操作）。
const (
	gdprAuditExportKey = "gdpr.contact_export"
	gdprAuditEraseKey  = "gdpr.contact_erase"
)

// hashEmail 是删除后保留的不可逆指纹：同地址再次导入时无法直接命中，只能人工核查。
func hashEmail(email string) string {
	// 与抑制查询共用同一份实现（model 侧），避免两处算法漂移导致防再发失效。
	return mailmodel.HashEmailForSuppression(email)
}

// sendOptInConfirmation 发送 double opt-in 确认邮件（事务口径）。
func (s *Service) sendOptInConfirmation(ctx context.Context, contact *mailmodel.MailContactEntity, list *mailmodel.MailListEntity) error {
	base := strings.TrimRight(siteBaseForLinks(), "/")
	if base == "" {
		return facing.WithStatus(facing.New(mailenums.ErrNoSiteBaseURL), 409)
	}
	// double opt-in 用 24h 独立 purpose token（不与追踪/退订 token 混用）。
	token, err := s.SignTrackTokenWithTTL(maildto.TrackPayload{
		ContactID: contact.ID, CampaignID: list.ID, Purpose: maildto.TrackPurposeOptIn,
	}, 24*time.Hour)
	if err != nil {
		return err
	}
	link := base + "/_t/v/" + token
	_, serr := s.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: "optin_confirm",
		To:          contact.Email,
		ContactID:   contact.ID,
		Vars:        map[string]any{"confirmUrl": link, "listName": list.Name},
	})
	return serr
}

func listItemOf(e *mailmodel.MailListEntity) *maildto.ListItem {
	item := &maildto.ListItem{
		ID: e.ID, Name: e.Name, DoubleOptIn: e.DoubleOptIn, IsPublic: e.IsPublic,
	}
	if e.Description != nil {
		item.Description = *e.Description
	}
	return item
}

func siteBaseForLinks() string {
	return strings.TrimSpace(seo.SiteBaseURL())
}
