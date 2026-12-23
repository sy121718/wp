package sysconfigservice

import (
	"context"
	"regexp"
	"strings"
	"time"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigmodel "go_wp/internal/module/sysconfig/model"
)

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

var (
	ValidThemeModes    = []string{"light", "dark", "system"}
	ValidThemePalettes = []string{"mono", "olive", "cobalt", "amber", "violet", "custom"}
	ValidLoginPresets  = []string{"orbit", "prism", "contour", "blocks", "wings"}
	ValidLoginStyles   = []string{"dither", "ascii"}
)

// DefaultAppearance 返回后台外观与登录页视觉的默认兜底值。
func DefaultAppearance() sysconfigdto.Appearance {
	return sysconfigdto.Appearance{
		ThemeMode:     "light",
		ThemePalette:  "mono",
		CustomPrimary: "",
		LoginPreset:   "orbit",
		LoginStyle:    "dither",
		BrandDomain:   "kilnea.com",
	}
}

func inSet(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func mapString(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	s, _ := data[key].(string)
	return strings.TrimSpace(s)
}

// NormalizeAppearance 把原始 JSON map 归一化为合法的后台外观配置。
func NormalizeAppearance(data map[string]any) sysconfigdto.Appearance {
	out := DefaultAppearance()
	if mode := mapString(data, sysconfigcontract.KeyThemeMode); inSet(ValidThemeModes, mode) {
		out.ThemeMode = mode
	}
	if pal := mapString(data, sysconfigcontract.KeyThemePalette); inSet(ValidThemePalettes, pal) {
		out.ThemePalette = pal
	}
	if hex := mapString(data, sysconfigcontract.KeyCustomPrimary); hexColorPattern.MatchString(hex) {
		out.CustomPrimary = strings.ToLower(hex)
	}
	if out.ThemePalette == "custom" && out.CustomPrimary == "" {
		out.ThemePalette = "mono"
	}
	if pre := mapString(data, sysconfigcontract.KeyLoginPreset); inSet(ValidLoginPresets, pre) {
		out.LoginPreset = pre
	}
	if sty := mapString(data, sysconfigcontract.KeyLoginStyle); inSet(ValidLoginStyles, sty) {
		out.LoginStyle = sty
	}
	if dom := mapString(data, sysconfigcontract.KeyBrandDomain); dom != "" && len([]rune(dom)) <= 60 {
		out.BrandDomain = dom
	}
	return out
}

// IsValidAppearanceHex 判断自定义主色是否为合法 6 位 Hex（或空串）。
func IsValidAppearanceHex(hex string) bool {
	s := strings.TrimSpace(hex)
	return s == "" || hexColorPattern.MatchString(s)
}

// InvalidateAppearance 清空进程内外观缓存，下次读取会从数据库刷新。
func (s *Service) InvalidateAppearance() {
	if s == nil {
		return
	}
	s.appearanceCache.invalidate()
}

// GetAppearance 读取全局后台外观配置（带 TTL 与代际控制缓存；读不到时回落默认值）。
func (s *Service) GetAppearance(ctx context.Context) sysconfigdto.Appearance {
	if s == nil || s.m == nil {
		return DefaultAppearance()
	}
	now := time.Now()
	cached, startGen, hit := s.appearanceCache.load(now)
	if hit {
		return cached
	}
	e, err := s.m.FindByKey(ctx, sysconfigcontract.GroupAppearance)
	if err != nil || e == nil {
		return DefaultAppearance()
	}
	norm := NormalizeAppearance(e.ConfigData)
	s.appearanceCache.storeIfGen(startGen, norm, configCacheTTL, time.Now())
	return norm
}

// EnsureAppearanceGroup 在旧数据库缺少 appearance 行时幂等补齐默认分组记录。
func (s *Service) EnsureAppearanceGroup(ctx context.Context) error {
	if s == nil || s.m == nil {
		return nil
	}
	def := DefaultAppearance()
	return s.m.EnsureGroup(ctx, sysconfigcontract.GroupAppearance, "外观与登录页", "后台全局主题色板、默认明暗模式与登录页预设图案。", sysconfigmodel.JSONMap{
		sysconfigcontract.KeyThemeMode:     def.ThemeMode,
		sysconfigcontract.KeyThemePalette:  def.ThemePalette,
		sysconfigcontract.KeyCustomPrimary: def.CustomPrimary,
		sysconfigcontract.KeyLoginPreset:   def.LoginPreset,
		sysconfigcontract.KeyLoginStyle:    def.LoginStyle,
		sysconfigcontract.KeyBrandDomain:   def.BrandDomain,
	})
}
