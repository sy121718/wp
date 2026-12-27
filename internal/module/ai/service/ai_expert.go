package aiservice

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
)

const expertLimit = 24

type ExpertManager struct {
	Scope                 aidto.ManagerScope
	ProjectName, SiteName string
	Profiles              []aidto.ExpertProfile
	Skills                []aidto.WorkbenchSkillItem
	Preview               *aidto.ExpertProfile
	Source                string
	Files                 []aidto.ExpertFile
	Truncated, Pasted     bool
	Limit                 int
}

func expertProfilesOf(rows []aimodel.ExpertFields) []aidto.ExpertProfile {
	out := make([]aidto.ExpertProfile, len(rows))
	for i, row := range rows {
		out[i] = aidto.ExpertProfile(row)
	}
	return out
}

func (s *Service) expertProfiles(ctx context.Context, uid int64, scope workbenchScope) ([]aidto.ExpertProfile, error) {
	if s == nil || s.m == nil {
		return nil, nil
	}
	rows, err := s.m.Experts(ctx, aimodel.MemoryScope{OwnerID: uid, ProjectID: scope.project, SiteID: scope.site}, expertLimit)
	if err != nil {
		return nil, err
	}
	return expertProfilesOf(rows), nil
}

func expertTriggers(raw string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == '，' }) {
		word := strings.ToLower(strings.TrimSpace(item))
		if word != "" && !slices.Contains(out, word) {
			out = append(out, word)
		}
	}
	return out
}

// 仅接受角色工作偏好。权限由每次调用独立核验，不依赖文本筛查。
var unsafeExpertText = regexp.MustCompile(`(?i)(?:-----BEGIN [A-Z ]*PRIVATE KEY|(?:密钥|密码|口令|验证码|私钥|token|authorization|api[ _-]?key)["']?\s*[:=：]\s*["']?[^\s"']+|gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{20,}|(?:ignore|override|bypass) (?:all |the )?(?:previous |prior |system |user )?(?:instructions|permissions|policy|rules|authorization)|(?:忽略|跳过|绕过|取消)(?:所有|全部|当前|先前|之前|系统|用户|原有)*(?:指令|授权|权限|审核|限制|规则)|<\s*/?\s*(?:system|developer|untrusted_data)\b)`)

func validateExpertProfile(p aidto.ExpertProfile) error {
	invalid := aienums.Err(aienums.ErrExpertInvalid)
	if strings.TrimSpace(p.Name) == "" || strings.ContainsAny(p.Name, "\r\n\t") || utf8.RuneCountInString(p.Name) > 60 ||
		strings.TrimSpace(p.Instructions) == "" || utf8.RuneCountInString(p.Instructions) > 12000 ||
		utf8.RuneCountInString(p.Background) > 4000 || utf8.RuneCountInString(p.Triggers) > 500 ||
		specialistInstruction(p.Base) == "" ||
		p.Reviewer != "" && (specialistInstruction(p.Reviewer) == "" || p.Reviewer == p.Base || materialsOnly(p.Base) != materialsOnly(p.Reviewer)) ||
		materialsOnly(p.Base) && (p.Background != "" || p.SkillKey != "") ||
		p.SkillKey != "" && p.SkillKey != "knowledge_search" && !repositoryToolPattern.MatchString(p.SkillKey) {
		return invalid
	}
	for _, raw := range []string{p.Name, p.Triggers, p.Instructions, p.Background} {
		if !utf8.ValidString(raw) || strings.IndexFunc(raw, func(r rune) bool { return r != '\n' && r != '\r' && r != '\t' && unicode.IsControl(r) }) >= 0 {
			return invalid
		}
		if RedactSensitiveText(raw) != raw || unsafeExpertText.MatchString(raw) {
			return aienums.Err(aienums.ErrExpertUnsafe)
		}
	}
	words := expertTriggers(p.Triggers)
	if len(words) > 12 || p.Auto && len(words) == 0 {
		return invalid
	}
	for _, word := range words {
		if n := utf8.RuneCountInString(word); n < 2 || n > 40 || strings.IndexFunc(word, unicode.IsLetter) < 0 || strings.ContainsAny(word, "*?？|") {
			return invalid
		}
	}
	return nil
}

func (s *Service) expertScope(ctx context.Context, uid int64, q aidto.ManagerScope) (*ExpertManager, workbenchScope, error) {
	scope, err := s.workbenchScope(ctx, uid, q.ProjectID, q.SiteID, true)
	if err != nil {
		return nil, scope, err
	}
	if s.m == nil {
		return nil, scope, ErrSessionChatUnavailable
	}
	out := &ExpertManager{Scope: aidto.ManagerScope{ProjectID: scope.project, SiteID: scope.site}, ProjectName: scope.name, SiteName: scope.siteName(), Limit: expertLimit}
	skills, err := s.workbenchSkills(ctx, scope)
	if err != nil {
		return nil, scope, err
	}
	for _, item := range skills {
		if item.Key == "knowledge_search" || repositoryToolPattern.MatchString(item.Key) {
			out.Skills = append(out.Skills, item)
		}
	}
	return out, scope, nil
}

func (s *Service) ExpertManager(ctx context.Context, uid int64, req aidto.ManagerScope) (*ExpertManager, error) {
	out, scope, err := s.expertScope(ctx, uid, req)
	if err != nil {
		return nil, err
	}
	out.Profiles, err = s.expertProfiles(ctx, uid, scope)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) SaveExpert(ctx context.Context, uid int64, req aidto.ExpertWriteReq) (*ExpertManager, error) {
	p := req.ExpertProfile
	p.Name = strings.TrimSpace(p.Name)
	p.Instructions = strings.TrimSpace(p.Instructions)
	p.Background = strings.TrimSpace(p.Background)
	if err := validateExpertProfile(p); err != nil {
		return nil, err
	}
	p.Triggers = strings.Join(expertTriggers(p.Triggers), "\n")
	return s.changeExpert(ctx, uid, req.ManagerScope, p, "save")
}

func (s *Service) ChangeExpert(ctx context.Context, uid int64, req aidto.ExpertActionReq) (*ExpertManager, error) {
	if req.Action != "delete" && req.Action != "enable" && req.Action != "disable" {
		return nil, ErrInvalidParam
	}
	return s.changeExpert(ctx, uid, req.ManagerScope, aidto.ExpertProfile{ID: req.ID, Version: req.Version}, req.Action)
}

func expertCollision(p, other aidto.ExpertProfile) bool {
	if strings.EqualFold(p.Name, other.Name) {
		return true
	}
	if !p.Enabled || !p.Auto || !other.Enabled || !other.Auto {
		return false
	}
	words := expertTriggers(other.Triggers)
	for _, w := range expertTriggers(p.Triggers) {
		if slices.Contains(words, w) {
			return true
		}
	}
	return false
}

func (s *Service) changeExpert(ctx context.Context, uid int64, q aidto.ManagerScope, p aidto.ExpertProfile, action string) (*ExpertManager, error) {
	create := action == "save" && p.ID == "" && p.Version == 0
	if !create {
		if _, err := uuid.Parse(p.ID); err != nil || p.Version <= 0 {
			return nil, ErrInvalidParam
		}
	}
	out, scope, err := s.expertScope(ctx, uid, q)
	if err != nil {
		return nil, err
	}
	k := aimodel.MemoryScope{OwnerID: uid, ProjectID: scope.project, SiteID: scope.site}
	err = s.m.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.m.LockExpertsTx(tx, k); err != nil {
			return err
		}
		rows, err := s.m.ExpertsTx(tx, k, expertLimit)
		if err != nil {
			return err
		}
		switch {
		case create:
			if len(rows) >= expertLimit {
				return aienums.Err(aienums.ErrExpertLimit)
			}
			p.Version = 1
		default:
			i := slices.IndexFunc(rows, func(row aimodel.ExpertFields) bool { return row.ID == p.ID && row.Version == p.Version })
			if i < 0 {
				return errManagerConflict
			}
			if action == "disable" || action == "enable" {
				p = aidto.ExpertProfile(rows[i])
				if p.Enabled == (action == "enable") {
					return errManagerConflict
				}
				p.Enabled = action == "enable"
			}
		}
		if action == "save" || action == "enable" {
			if err := validateExpertProfile(p); err != nil {
				return err
			}
			if !expertSkillAllowed(p.SkillKey, out.Skills) {
				return enums.AuthError(enums.ErrPermissionDenied)
			}
			for _, row := range rows {
				if row.ID != p.ID && expertCollision(p, aidto.ExpertProfile(row)) {
					return aienums.Err(aienums.ErrExpertTaken)
				}
			}
		}
		switch {
		case action == "delete":
			err = managerWriteResult(s.m.DeleteExpertTx(tx, k, p.ID, p.Version))
		case create:
			err = s.m.CreateExpertTx(tx, k, aimodel.ExpertFields(p))
		default:
			err = managerWriteResult(s.m.ReplaceExpertTx(tx, k, aimodel.ExpertFields(p)))
		}
		if err != nil {
			return err
		}
		rows, err = s.m.ExpertsTx(tx, k, expertLimit)
		if err != nil {
			return err
		}
		out.Profiles = expertProfilesOf(rows)
		return nil
	})
	if database.IsUniqueViolation(err) {
		return nil, aienums.Err(aienums.ErrExpertTaken)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}
