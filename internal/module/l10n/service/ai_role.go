package l10nservice

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	l10ndto "go_wp/internal/module/l10n/dto"
	l10nenums "go_wp/internal/module/l10n/enums"
	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
)

// 角色预览是同步的单字段请求。长正文留给常规翻译队列，不截掉部分原文后送给模型。
const roleSourceLimit = 4096

// RolePreview 只在本次响应中展示，既不生成预译作业也不替换已有译文。
type RolePreview struct {
	Role, ExpertName, SlotPath, Lang string
	Source, Text                     string
}

func previewableSlot(slot l10n.SourceSlot) bool {
	if slot.Path == "" || slot.Spec.Skip || slot.Spec.Kind != "" && slot.Spec.Kind != slot.Kind {
		return false
	}
	switch slot.Kind {
	case l10n.KindPlain, l10n.KindText, l10n.KindHTML:
		if utf8.RuneCountInString(slot.Text) > roleSourceLimit {
			return false
		}
		_, err := l10n.NormalizeSource(slot.Text, slot.Kind)
		return err == nil
	}
	return false
}

func prepareRoleChoices(editor *l10ndto.EditorFacts, slots []l10n.SourceSlot) {
	if !editor.AILangEnabled {
		return
	}
	editor.AIRoles = aicontract.MarketRoleKeys(editor.Lang)
	editor.AIRoleMaxRunes = roleSourceLimit
	for _, slot := range slots {
		if previewableSlot(slot) {
			editor.AIRoleFields = append(editor.AIRoleFields, l10ndto.RoleField{Path: slot.Path, Source: slot.Text})
		}
	}
	slices.SortFunc(editor.AIRoleFields, func(a, b l10ndto.RoleField) int { return strings.Compare(a.Path, b.Path) })
}

// PreviewRole 复用工作台的市场角色。只在短事务内读取原文和工程模型配置，事务外请求模型。
func (s *Service) PreviewRole(ctx context.Context, req l10ndto.RolePreviewReq) (*RolePreview, error) {
	if !s.TranslatorReady() {
		return nil, l10nenums.Err(l10nenums.ErrNoAI)
	}
	personal := strings.HasPrefix(req.Role, "expert:")
	if strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.EntityID) == "" ||
		personal && s.experts == nil || !personal && !slices.Contains(aicontract.MarketRoleKeys(req.Lang), req.Role) {
		return nil, l10nenums.BadRequest()
	}
	targets, err := s.translationLangs(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(targets, req.Lang) {
		return nil, l10nenums.BadRequest()
	}
	var siteID string
	in, err := rls.InProjectScopeTx(ctx, s.db, req.ProjectID, func(tx *gorm.DB) (l10n.TranslateInput, error) {
		slot, site, err := s.sourceSlotTx(ctx, tx, req.ProjectID, req.EntityType, req.EntityID, req.SlotPath)
		if err != nil {
			return l10n.TranslateInput{}, err
		}
		siteID = site
		if !previewableSlot(slot) {
			return l10n.TranslateInput{}, l10nenums.BadRequest()
		}
		setting, err := s.settings.GetTx(ctx, tx, req.ProjectID)
		if err != nil {
			return l10n.TranslateInput{}, err
		}
		return l10n.TranslateInput{
			ProjectID: req.ProjectID, EntityType: req.EntityType, EntityID: req.EntityID,
			SlotPath: slot.Path, Lang: req.Lang, Role: req.Role, SourceText: slot.Text,
			FieldKind: slot.Kind, MaxBytes: slot.Spec.MaxBytes, MaxRunes: slot.Spec.MaxRunes,
			ProviderKey: setting.ProviderKey, Model: setting.Model,
		}, nil
	})
	if err != nil {
		return nil, err
	}
	var expertName string
	if personal {
		option, preferences, e := s.experts.TranslationExpert(ctx, in.ProjectID, siteID, in.Lang, req.Role)
		if e != nil {
			return nil, e
		}
		if option.Ref != req.Role || preferences == "" || !slices.Contains(aicontract.MarketRoleKeys(in.Lang), option.Base) {
			return nil, l10nenums.BadRequest()
		}
		in.Role, in.RolePreferences, expertName = option.Base, preferences, option.Name
	}
	out, err := s.translator.TranslateSlot(ctx, in)
	if errors.Is(err, l10n.ErrInvalidKey) {
		return nil, l10nenums.Err(l10nenums.ErrRoleOutput)
	}
	if err != nil {
		return nil, err
	}
	text, err := l10n.NormalizeAIText(l10n.FieldSpec{Kind: in.FieldKind, MaxBytes: in.MaxBytes, MaxRunes: in.MaxRunes}, out.Text)
	if err != nil {
		return nil, errors.Join(l10nenums.Err(l10nenums.ErrRoleOutput), err)
	}
	return &RolePreview{Role: in.Role, ExpertName: expertName, SlotPath: in.SlotPath, Lang: in.Lang, Source: in.SourceText, Text: text}, nil
}
