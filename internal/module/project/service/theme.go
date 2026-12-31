package projectservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectmodel "go_wp/internal/module/project/model"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

func (s *Service) findThemeForLocate(ctx context.Context, id, explicitProjectID string) (*projectmodel.ThemeEntity, error) {
	if pid := strings.TrimSpace(explicitProjectID); pid != "" {
		return s.model.GetTheme(ctx, pid, id)
	}
	projects, err := s.model.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(projects))
	for i := range projects {
		ids = append(ids, projects[i].ID)
	}
	projectID, err := s.model.LocateThemeProjectID(ctx, id, ids)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.model.GetTheme(ctx, projectID, id)
}

func (s *Service) GetTheme(ctx context.Context, id string) (res *projectdto.ThemeResp, err error) {
	entity, err := s.findThemeForLocate(ctx, id, "")
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrThemeNotFound
	}
	if err != nil {
		return nil, err
	}
	return toThemeRespPtr(entity), nil
}

// ParseThemeSettings 将配置解析错误统一映射为对外错误，存量损坏数据不得用于表单合并。
func ParseThemeSettings(raw json.RawMessage) (*builder.ThemeSettings, error) {
	if len(raw) > 0 && !strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		return nil, ErrInvalidThemeSettings
	}
	ts, err := builder.ParseThemeSettings(raw)
	if err != nil || ts == nil {
		return nil, ErrInvalidThemeSettings
	}
	return ts, nil
}

// normalizeThemeSettings 校验主题配置并保留独立的结构模板绑定等字段。
func normalizeThemeSettings(raw json.RawMessage) (json.RawMessage, error) {
	settings, err := normalizeSettings(raw)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	if _, err := ParseThemeSettings(settings); err != nil {
		return nil, ErrInvalidThemeSettings
	}
	return settings, nil
}

func (s *Service) CreateTheme(ctx context.Context, req *projectdto.ThemeCreateReq) (res *projectdto.ThemeResp, err error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, ErrThemeNameRequired
	}
	if strings.TrimSpace(req.ProjectID) == "" {
		return nil, ErrThemeProjectIDEmpty
	}

	raw := req.Settings
	if len(raw) == 0 {
		raw = json.RawMessage(`{"motion":{"profile":"natural"}}`)
	}
	settings, err := normalizeThemeSettings(raw)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		var writeErr error
		res, writeErr = createThemeTx(tx.Statement.Context, tx, s.model, s.templateCheck, uuid.NewString(), req.ProjectID, req.Name, settings)
		return writeErr
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func createThemeTx(ctx context.Context, tx *gorm.DB, model *projectmodel.Model, reader projectcontract.TemplateExistenceTxReader, id, projectID, name string, settings json.RawMessage) (*projectdto.ThemeResp, error) {
	name = strings.TrimSpace(name)
	if err := rls.LockProjectContentWrite(ctx, tx, projectID); err != nil {
		return nil, err
	}
	exists, err := model.ThemeNameExistsTx(ctx, tx, projectID, name)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrThemeDuplicateName
	}
	if err := checkThemeRefsTx(ctx, tx, reader, projectID, settings); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	entity := &projectmodel.ThemeEntity{ID: id, ProjectID: projectID, Name: name, Settings: settings, CreatedAt: now, UpdatedAt: now}
	if err = model.CreateThemeTx(ctx, tx, entity); err != nil {
		return nil, err
	}
	return toThemeRespPtr(entity), nil
}

func (s *Service) UpdateTheme(ctx context.Context, req *projectdto.ThemeUpdateReq) (res *projectdto.ThemeResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrThemeNotFound
	}

	entity, err := s.findThemeForLocate(ctx, req.ID, "")
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrThemeNotFound
		}
		return nil, err
	}
	name := entity.Name
	if strings.TrimSpace(req.Name) != "" {
		name = strings.TrimSpace(req.Name)
	}

	if name != entity.Name {
		exists, err := s.model.ExistsByName(ctx, entity.ProjectID, name, entity.ID)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, ErrThemeDuplicateName
		}
	}
	settings := entity.Settings
	if len(req.Settings) > 0 {
		normalized, err := normalizeThemeSettings(req.Settings)
		if err != nil {
			return nil, ErrInvalidThemeSettings
		}
		settings = normalized
	}
	if err = s.model.TransactionScoped(ctx, entity.ProjectID, func(tx *gorm.DB) error {
		if lerr := checkThemeRefsTx(ctx, tx, s.templateCheck, entity.ProjectID, settings); lerr != nil {
			return lerr
		}
		if _, lerr := s.model.LockThemeTx(ctx, tx, entity.ProjectID, entity.ID); lerr != nil {
			return lerr
		}
		if err := s.model.UpdateThemeTx(ctx, tx, entity.ProjectID, entity.ID, name, settings, time.Now().UTC()); err != nil {
			return err
		}
		if s.onThemeChanged != nil {
			return s.onThemeChanged(tx.Statement.Context, entity.ProjectID, entity.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	entity.Name = name
	entity.Settings = settings
	return toThemeRespPtr(entity), nil
}

func (s *Service) DeleteTheme(ctx context.Context, id string) (err error) {
	if strings.TrimSpace(id) == "" {
		return ErrThemeNotFound
	}
	entity, err := s.findThemeForLocate(ctx, id, "")
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrThemeNotFound
		}
		return err
	}

	rows, err := s.model.DeleteTheme(ctx, entity.ProjectID, id)
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrThemeNotFound
	}
	return nil
}

func (s *Service) ensureDefaultThemeNamed(ctx context.Context, projectID, themeName string) (created bool, err error) {
	count, err := s.model.CountThemes(ctx, projectID)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	name := strings.TrimSpace(themeName)
	if name == "" {
		name = builder.DefaultThemeName
	}
	settings := builder.DefaultThemeSettings()
	settings.Motion.Profile = "natural"
	raw, err := json.Marshal(settings)
	if err != nil {
		return false, err
	}
	if _, err = s.CreateTheme(ctx, &projectdto.ThemeCreateReq{
		ProjectID: projectID,
		Name:      name,
		Settings:  raw,
	}); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) EnsureDefaultThemes(ctx context.Context) (fixed int, err error) {
	projects, err := s.model.ListAll(ctx)
	if err != nil {
		return 0, err
	}
	for _, p := range projects {
		id := p.ID
		created, cerr := s.ensureDefaultThemeNamed(ctx, id, "")
		if cerr != nil {

			logger.Scene("project").With("project", id).Error(cerr, "默认主题补齐失败")
			continue
		}
		if created {
			fixed++
		}
	}
	return fixed, nil
}

func (s *Service) ListThemes(ctx context.Context, projectID string) (res []projectdto.ThemeResp, err error) {
	entities, err := s.model.ListThemes(ctx, projectID)
	if err != nil {
		return nil, err
	}
	res = make([]projectdto.ThemeResp, 0, len(entities))
	for i := range entities {
		res = append(res, toThemeResp(&entities[i]))
	}
	return res, nil
}

func (s *Service) ListThemesByBlockID(ctx context.Context, blockID string) (res []projectdto.ThemeResp, err error) {

	projects, err := s.model.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return nil, ErrThemeProjectRequired
	}
	ids := make([]string, 0, len(projects))
	for i := range projects {
		ids = append(ids, projects[i].ID)
	}
	entities, err := s.model.ListThemesByBlockIDInProjects(ctx, blockID, ids)
	if err != nil {
		return nil, err
	}
	res = make([]projectdto.ThemeResp, 0, len(entities))
	for i := range entities {
		res = append(res, toThemeResp(&entities[i]))
	}
	return res, nil
}

var (
	ErrThemeNameRequired    = projectenums.Err(projectenums.ErrThemeNameRequired)
	ErrThemeNotFound        = projectenums.Err(projectenums.ErrThemeNotFound)
	ErrThemeDuplicateName   = projectenums.Err(projectenums.ErrThemeDuplicateName)
	ErrThemeProjectIDEmpty  = projectenums.Err(projectenums.ErrThemeProjectIDEmpty)
	ErrInvalidThemeSettings = projectenums.Err(projectenums.ErrInvalidThemeSettings)

	ErrThemeProjectRequired = projectenums.Err(projectenums.ErrProjectRequired)
)

func toThemeResp(e *projectmodel.ThemeEntity) projectdto.ThemeResp {
	return projectdto.ThemeResp{
		ID: e.ID, ProjectID: e.ProjectID, Name: e.Name, Settings: e.Settings,
		CreatedAt: utils.NewJSONTime(e.CreatedAt), UpdatedAt: utils.NewJSONTime(e.UpdatedAt),
	}
}

func toThemeRespPtr(e *projectmodel.ThemeEntity) *projectdto.ThemeResp {
	r := toThemeResp(e)
	return &r
}
