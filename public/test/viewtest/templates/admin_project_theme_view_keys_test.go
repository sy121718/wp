package templates

import (
	projectdto "go_wp/internal/module/project/dto"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type themeManageViewData struct {
	Title             string
	Projects          []themeViewProject
	SelectedProjectID string `view:"SelectedProject"`
	Themes            []projectdto.ThemeRowResp

	Err            facingMsgView
	NoProjectEmpty bool
}

type themeViewProject struct {
	ID   string
	Name string
}

// facingMsgView 对应 facing.Msg（Key / Fallback / Args / Named）。
type facingMsgView struct {
	Key      string
	Fallback string
	Args     []string
	Named    map[string]string
}

// viewMapProbe 只复刻「字段名 / view tag 取哪个」这一条规则，与 adminui.ViewMap
// 同一语义。规则本身另有 internal/adminui 的用例对着真实 ViewMap 断言，这里不
// 复制第二套判断逻辑。
func viewMapProbe(t *testing.T, view any) map[string]any {
	t.Helper()
	out := map[string]any{}
	rv := reflect.ValueOf(view)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return out
		}
		rv = rv.Elem()
	}
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		field := rt.Field(i)
		name := field.Name
		if tag := field.Tag.Get("view"); tag != "" {
			name = tag
		}
		out[name] = rv.Field(i).Interface()
	}
	return out
}

func themeRenderData(t *testing.T, view any) map[string]any {
	t.Helper()
	data := adminShellData()
	data["Buttons"] = map[string]bool{}
	for k, v := range viewMapProbe(t, view) {
		data[k] = v
	}
	return data
}

func TestThemeManagePageRendersWithStructViewKeys(t *testing.T) {
	view := &themeManageViewData{
		Title: "主题管理", Projects: []themeViewProject{{ID: "p1", Name: "官网"}, {ID: "p2", Name: "商城"}},
		SelectedProjectID: "p2",
		Themes: []projectdto.ThemeRowResp{{
			ID: "t-1", ProjectID: "p2", Name: "默认主题", Palette: []string{"#112233", "#ffeecc"}, BindingCount: 2,
		}},
		Err: facingMsgView{Key: "admin.theme.err.sample", Fallback: "示例失败", Args: []string{"x"}},
	}
	data := themeRenderData(t, view)

	if _, ok := data["SelectedProject"]; !ok {
		t.Fatalf("data 缺少 SelectedProject 键 —— 模板会整页中断；现有键：%v", sortedKeysOf(data))
	}
	if _, ok := data["SelectedProjectID"]; ok {
		t.Errorf("data 里不该同时出现字段名 SelectedProjectID（模板取不到它）")
	}

	out, err := render(t, newAdminTestSet(), "admin/project/theme", data)
	if err != nil {
		t.Fatalf("主题管理页渲染失败（data 键名与模板引用对不上）: %v", err)
	}
	for _, want := range []string{
		`<h1 class="topbar-title">主题管理</h1>`,
		`class="data-table"`,
		`<strong>默认主题</strong>`,
		`fill="#112233"`, `fill="#ffeecc"`, `data-label="全局区块">2</td>`,
		`href="/admin/themes/settings?id=t-1"`,
		`<option value="p2" selected>商城</option>`,
		`</html>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("主题管理页缺少 %q", want)
		}
	}
}

func TestThemeSettingsPageRendersWithStructViewKeys(t *testing.T) {
	view := &projectdto.ThemeSettingsPageResp{ThemeID: "t-1", ThemeName: "默认主题", ProjectID: "p1", ThemeSettingsJSON: `{"colors":{"primary":"#123456"}}`, Values: map[string]string{"colors.primary": "#123456"}, HeaderTemplateID: "st-1", HeaderTemplateOptions: []projectdto.StructureTemplateOptionResp{{ID: "st-1", Name: "结构模板", IsDefault: true}}}
	data := themeRenderData(t, view)

	if _, ok := data["ThemeSettings"]; !ok {
		t.Fatalf("data 缺少 ThemeSettings 键 —— 模板会整页中断；现有键：%v", sortedKeysOf(data))
	}
	if _, ok := data["ThemeSettingsJSON"]; ok {
		t.Errorf("data 里不该同时出现字段名 ThemeSettingsJSON（模板取不到它）")
	}

	out, err := render(t, newAdminTestSet(), "admin/project/theme_settings", data)
	if err != nil {
		t.Fatalf("主题设置页渲染失败（data 键名与模板引用对不上）: %v", err)
	}
	for _, want := range []string{
		`id="theme-settings-json"`,
		`{"colors":{"primary":"#123456"}}`,
		`id="theme-settings-form"`,
		`</html>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("主题设置页缺少 %q", want)
		}
	}
}

func sortedKeysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestSiteThemeDrawerRendersTargetAndVersion(t *testing.T) {
	view := &projectdto.SiteThemeView{
		Site:   &projectdto.SiteResp{ID: "site-1", ProjectID: "p-1", Name: "春季站", ConfigVersion: 7},
		Themes: []projectdto.ThemeResp{{ID: "theme-1", Name: "暗色"}},
	}
	for _, empty := range []bool{false, true} {
		if empty {
			view.Themes = nil
		}
		out, err := render(t, newAdminTestSet(), "admin/project/drawers/site_theme", themeRenderData(t, view))
		if err != nil {
			t.Fatal(err)
		}
		if empty {
			if strings.Contains(out, "<form") || !strings.Contains(out, "还没有主题") {
				t.Fatal("无主题时不能提供写入口")
			}
			continue
		}
		for _, want := range []string{`action="/admin/sites/appearance"`, `name="projectId" value="p-1"`, `name="siteId" value="site-1"`, `name="expectedVersion" value="7"`, `name="themeId"`, `value="theme-1">暗色`, "春季站", "保留页面覆盖"} {
			if !strings.Contains(out, want) {
				t.Errorf("站点主题抽屉缺少 %q", want)
			}
		}
	}
}
