package aiservice

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/facing"
	"go_wp/pkg/web/actor"
)

func channelOption(p aidto.ExpertProfile) aicontract.ExpertOption {
	return aicontract.ExpertOption{Ref: "expert:" + p.ID + ":" + strconv.FormatInt(p.Version, 10), Name: p.Name, Base: p.Base}
}

// 单人巡检、试写均不追加技能或独立审核，也不能将只读材料审阅角色用于读取业务数据。
func channelCompatible(p aidto.ExpertProfile, lang string) bool {
	return p.Enabled && p.SkillKey == "" && p.Reviewer == "" && !materialsOnly(p.Base) &&
		(lang == "" || slices.Contains(aicontract.MarketRoleKeys(lang), p.Base))
}

func channelExperts(rows []aidto.ExpertProfile, lang string) []aicontract.ExpertOption {
	var out []aicontract.ExpertOption
	for _, p := range rows {
		if channelCompatible(p, lang) && validateExpertProfile(p) == nil {
			out = append(out, channelOption(p))
		}
	}
	return out
}

func channelExpert(rows []aidto.ExpertProfile, ref, lang string) (aidto.ExpertProfile, error) {
	var zero aidto.ExpertProfile
	raw, ok := strings.CutPrefix(ref, "expert:")
	id, value, hasVersion := strings.Cut(raw, ":")
	version, err := strconv.ParseInt(value, 10, 64)
	if !ok || !hasVersion || len(id) != 36 || uuid.Validate(id) != nil || err != nil || version < 1 || version > 9007199254740991 || strconv.FormatInt(version, 10) != value {
		return zero, ErrInvalidParam
	}
	p, err := checkExpert(rows, id, version)
	if err != nil {
		return zero, err
	}
	if !channelCompatible(p, lang) {
		return zero, ErrInvalidParam
	}
	return p, nil
}

// 站点只能来自原文提供方。同工程下不能混用工程级角色、其他站点角色或上次工作台的站点。
func (s *Service) translationProfiles(ctx context.Context, projectID, siteID, lang string) ([]aidto.ExpertProfile, error) {
	uid := actor.From(ctx).ID
	if strings.TrimSpace(projectID) == "" || len(aicontract.MarketRoleKeys(lang)) == 0 {
		return nil, ErrInvalidParam
	}
	scope, err := s.workbenchScope(ctx, uid, projectID, siteID, false)
	if err != nil {
		return nil, err
	}
	return s.expertProfiles(ctx, uid, scope)
}

func (s *Service) TranslationExperts(ctx context.Context, projectID, siteID, lang string) ([]aicontract.ExpertOption, error) {
	rows, err := s.translationProfiles(ctx, projectID, siteID, lang)
	if err != nil {
		if status, _ := facing.StatusOf(err); status == http.StatusForbidden || errors.Is(err, ErrUserRequired) {
			return nil, nil
		}
		return nil, err
	}
	return channelExperts(rows, lang), nil
}

func (s *Service) TranslationExpert(ctx context.Context, projectID, siteID, lang, ref string) (aicontract.ExpertOption, string, error) {
	rows, err := s.translationProfiles(ctx, projectID, siteID, lang)
	if err != nil {
		return aicontract.ExpertOption{}, "", err
	}
	p, err := channelExpert(rows, ref, lang)
	if err != nil {
		return aicontract.ExpertOption{}, "", err
	}
	return channelOption(p), personalRoleAdvice(p), nil
}
