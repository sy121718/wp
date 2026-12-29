package projectservice

import (
	"context"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

// ExportTheme 返回经过完整安全校验的主题设置 JSON 与主题名。
func (s *Service) ExportTheme(ctx context.Context, id string) (name string, settings json.RawMessage, err error) {
	theme, err := s.GetTheme(ctx, id)
	if err != nil {
		return "", nil, err
	}
	if theme == nil {
		return "", nil, ErrThemeNotFound
	}
	parsed, err := builder.ParseThemeSettings(theme.Settings)
	if err != nil {
		return "", nil, ErrInvalidThemeSettings
	}
	raw, err := json.Marshal(parsed)
	if err != nil {
		return "", nil, ErrInvalidThemeSettings
	}
	return theme.Name, raw, nil
}

// ImportTheme 用完整 ParseThemeSettings 安全校验后覆盖指定主题设置。
func (s *Service) ImportTheme(ctx context.Context, id string, raw json.RawMessage) (*projectdto.ThemeResp, error) {
	if strings.TrimSpace(id) == "" || len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return nil, ErrInvalidThemeSettings
	}
	parsed, err := builder.ParseThemeSettings(raw)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	theme, err := s.GetTheme(ctx, id)
	if err != nil {
		return nil, err
	}
	if theme == nil {
		return nil, ErrThemeNotFound
	}
	// 外部主题只携带样式，结构模板 ID 始终保留目标工程自己的绑定。
	var bindings builder.StructureBindings
	if len(theme.Settings) > 0 && json.Unmarshal(theme.Settings, &bindings) != nil {
		return nil, ErrInvalidThemeSettings
	}
	normalized, err := json.Marshal(struct {
		*builder.ThemeSettings
		builder.StructureBindings
	}{parsed, bindings})
	if err != nil {
		return nil, err
	}
	return s.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: id, Name: theme.Name, Settings: normalized})
}

// CopyTheme 把其他工程的主题经完整校验复制为当前工程的新主题。
func (s *Service) CopyTheme(ctx context.Context, req *projectdto.ThemeCopyReq) (*projectdto.ThemeResp, error) {
	if req == nil || strings.TrimSpace(req.SourceID) == "" || strings.TrimSpace(req.ProjectID) == "" {
		return nil, ErrThemeProjectIDEmpty
	}
	ok, err := s.Exists(ctx, strings.TrimSpace(req.ProjectID))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrThemeProjectIDEmpty
	}
	source, err := s.GetTheme(ctx, strings.TrimSpace(req.SourceID))
	if err != nil {
		return nil, err
	}
	if source == nil {
		return nil, ErrThemeNotFound
	}
	parsed, err := builder.ParseThemeSettings(source.Settings)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	raw, err := json.Marshal(parsed)
	if err != nil {
		return nil, ErrInvalidThemeSettings
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = source.Name
	}
	return s.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: strings.TrimSpace(req.ProjectID), Name: name, Settings: raw})
}

// ListThemeCopySources 列出其他工程可复制到当前工程的主题候选。
func (s *Service) ListThemeCopySources(ctx context.Context, targetProjectID string) ([]projectdto.ThemeCopySourceResp, error) {
	projects, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []projectdto.ThemeCopySourceResp
	for _, p := range projects {
		if p.ID == targetProjectID {
			continue
		}
		themes, terr := s.ListThemes(ctx, p.ID)
		if terr != nil {
			return nil, terr
		}
		for _, t := range themes {
			out = append(out, projectdto.ThemeCopySourceResp{ThemeID: t.ID, ProjectID: p.ID, ProjectName: p.Name, ThemeName: t.Name})
		}
	}
	return out, nil
}
