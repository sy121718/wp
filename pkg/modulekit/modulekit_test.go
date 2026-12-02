package modulekit

import (
	"strings"
	"testing"
)

func TestValidateAcceptsDistinctManifests(t *testing.T) {
	err := Validate([]Manifest{
		{Name: "masterdata", Tables: []string{"master_data_changes"}, I18nShards: []string{"masterdata"}},
		{Name: "fx", Tables: []string{"currency_rates", "fx_settings"}, I18nShards: []string{"fx"}},
	})
	if err != nil {
		t.Fatalf("互不重叠的声明应通过：%v", err)
	}
}

func TestValidateRejectsDuplicatesAndBadKeys(t *testing.T) {
	cases := []struct {
		name      string
		manifests []Manifest
		want      string
	}{
		{
			name:      "缺名字",
			manifests: []Manifest{{Tables: []string{"a"}}},
			want:      "缺少 Name",
		},
		{
			name:      "模块名重复",
			manifests: []Manifest{{Name: "a"}, {Name: "a"}},
			want:      "模块名 \"a\" 重复",
		},
		{
			name:      "表重复归属",
			manifests: []Manifest{{Name: "a", Tables: []string{"t"}}, {Name: "b", Tables: []string{"t"}}},
			want:      "同时归属",
		},
		{
			name:      "词条分片重复",
			manifests: []Manifest{{Name: "a", I18nShards: []string{"s"}}, {Name: "b", I18nShards: []string{"s"}}},
			want:      "同时归属",
		},
		{
			name:      "带路径",
			manifests: []Manifest{{Name: "a", Tables: []string{"tables/x"}}},
			want:      "必须是文件名",
		},
		{
			name:      "带后缀",
			manifests: []Manifest{{Name: "a", Tables: []string{"x.sql"}}},
			want:      "必须是文件名",
		},
		{
			name:      "空条目",
			manifests: []Manifest{{Name: "a", EntityTypes: []string{" "}}},
			want:      "含空条目",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.manifests)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("期望错误包含 %q，实际 %v", tc.want, err)
			}
		})
	}
}

func TestBuildPlanSelectsCoreAndEnabledSuites(t *testing.T) {
	manifests := []Manifest{
		{Name: "project", Tables: []string{"projects"}},
		{Name: "product", Tables: []string{"products"}},
		{Name: "inventory", Tables: []string{"inventory_stocks"}},
		{Name: "mail", Tables: []string{"mail_lists"}},
	}
	suites := []Suite{
		{Name: "commerce", Modules: []string{"product", "inventory"}},
		{Name: "mail", Modules: []string{"mail"}},
	}

	plan, err := BuildPlan(manifests, suites, nil)
	if err != nil {
		t.Fatalf("仅核心应可构建：%v", err)
	}
	if len(plan.Modules) != 1 || plan.Modules[0].Name != "project" {
		t.Fatalf("默认只应选中核心模块，得到 %+v", plan.Modules)
	}
	if got := strings.Join(plan.Disabled, ","); got != "inventory,mail,product" {
		t.Fatalf("Disabled 不符：%s", got)
	}

	plan, err = BuildPlan(manifests, suites, []string{"commerce"})
	if err != nil {
		t.Fatalf("启用 commerce 失败：%v", err)
	}
	var names []string
	for _, m := range plan.Modules {
		names = append(names, m.Name)
	}
	if got := strings.Join(names, ","); got != "inventory,product,project" {
		t.Fatalf("commerce 选中不符：%s", got)
	}
	if got := strings.Join(plan.Tables, ","); got != "inventory_stocks,products,projects" {
		t.Fatalf("表聚合不符：%s", got)
	}
	if got := strings.Join(plan.Disabled, ","); got != "mail" {
		t.Fatalf("未启用套件应被跳过：%s", got)
	}
}

func TestBuildPlanRejectsBadSuitesAndDependencies(t *testing.T) {
	manifests := []Manifest{
		{Name: "project"},
		{Name: "product", Requires: []string{"inventory"}},
		{Name: "inventory"},
	}
	cases := []struct {
		name   string
		suites []Suite
		enable []string
		want   string
	}{
		{"未知套件", []Suite{{Name: "commerce", Modules: []string{"product"}}}, []string{"mail"}, "不存在的套件"},
		{"套件引用不存在模块", []Suite{{Name: "commerce", Modules: []string{"nope"}}}, nil, "不存在的模块"},
		{"模块重复归属", []Suite{{Name: "a", Modules: []string{"product"}}, {Name: "b", Modules: []string{"product"}}}, nil, "同时属于"},
		{"依赖未启用", []Suite{{Name: "commerce", Modules: []string{"product"}}, {Name: "core-ish", Modules: []string{"inventory"}}}, []string{"commerce"}, "依赖 \"inventory\"，但后者所属套件未启用"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildPlan(manifests, tc.suites, tc.enable); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("期望错误包含 %q，实际 %v", tc.want, err)
			}
		})
	}
}

func TestBuildPlanRejectsMissingRequirement(t *testing.T) {
	_, err := BuildPlan([]Manifest{
		{Name: "project"},
		{Name: "product", Requires: []string{"ghost"}},
	}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "依赖不存在的模块") {
		t.Fatalf("期望报依赖不存在，实际 %v", err)
	}
}
