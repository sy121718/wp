package templates

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

type themeManageViewData struct {
	Title             string
	Projects          []themeViewProject
	SelectedProjectID string `view:"SelectedProject"`
	Themes            []themeRowView

	Err            facingMsgView
	NoProjectEmpty bool
}

type themeViewProject struct {
	ID   string
	Name string
}

type themeRowView struct {
	ID        string
	ProjectID string
	Name      string
	IsActive  bool
	CreatedAt string
	UpdatedAt string
}

// facingMsgView 对应 facing.Msg（Key / Fallback / Args / Named）。
type facingMsgView struct {
	Key      string
	Fallback string
	Args     []string
	Named    map[string]string
}

type themeSettingsViewData struct {
	Title     string
	ThemeID   string
	ThemeName string
	ProjectID string

	PColor     string
	TColor     string
	BgColor    string
	SColor     string
	BdColor    string
	FontFamily string

	ThemeSettingsJSON string `view:"ThemeSettings"`

	Groups    []themeFieldGroupView
	Values    map[string]string
	Workbench bool

	HeaderTemplateID       string
	FooterTemplateID       string
	AnnouncementTemplateID string

	SlotTemplates map[string]string

	HeaderTemplateOptions       []structureTemplateOptionView
	FooterTemplateOptions       []structureTemplateOptionView
	AnnouncementTemplateOptions []structureTemplateOptionView
}

type themeFieldGroupView struct {
	TitleKey      string
	TitleFallback string
	Fields        []themeFieldView
}

type themeFieldView struct {
	LabelKey      string
	LabelFallback string

	Path    string
	Name    string
	Kind    string
	Value   string
	Options []panelOptionView

	Invalid       bool
	ErrorKey      string
	ErrorFallback string
}

type panelOptionView struct {
	Value         string
	LabelKey      string
	LabelFallback string
	Selected      bool
}

type structureTemplateOptionView struct {
	ID string

	Name string

	SuffixKey      string
	SuffixFallback string
	Selected       bool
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
		Themes: []themeRowView{{
			ID: "t-1", ProjectID: "p2", Name: "默认主题", IsActive: true,
			CreatedAt: "2026-01-02 03:04", UpdatedAt: "2026-01-03 04:05",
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
	view := &themeSettingsViewData{
		Title: "主题设置", ThemeID: "t-1", ThemeName: "默认主题", ProjectID: "p1",
		ThemeSettingsJSON: `{"colors":{"primary":"#123456"}}`,
		// 给每个容器填入一个样例，防漂移检查才能递归收集字段。
		Groups: []themeFieldGroupView{{
			TitleKey: "admin.theme_settings.group.colors", TitleFallback: "颜色",
			Fields: []themeFieldView{{
				LabelKey: "admin.theme_settings.field.pcolor", LabelFallback: "主色",
				Path: "colors.primary", Name: "colors.primary", Kind: "color", Value: "#123456",
				Options: []panelOptionView{{
					Value: "#123456", LabelKey: "admin.theme_settings.option.sample", LabelFallback: "示例",
				}},
				Invalid:       true,
				ErrorKey:      "admin.theme_settings.field.pcolor.invalid",
				ErrorFallback: "主色取值不合法",
			}},
		}},
		HeaderTemplateOptions:       []structureTemplateOptionView{{ID: "st-1", Name: "结构模板", SuffixKey: "k", SuffixFallback: "（当前生效）", Selected: true}},
		FooterTemplateOptions:       []structureTemplateOptionView{{ID: "st-2", Name: "结构模板二", SuffixKey: "k2", SuffixFallback: "（当前生效）", Selected: true}},
		AnnouncementTemplateOptions: []structureTemplateOptionView{{ID: "st-3", Name: "结构模板三", SuffixKey: "k3", SuffixFallback: "（当前生效）", Selected: true}},
		SlotTemplates:               map[string]string{"checkout": "st-1"},
	}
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
