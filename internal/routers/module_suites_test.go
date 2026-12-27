package routers

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModuleManifestsAreConsistent(t *testing.T) {
	manifests := ModuleManifests()
	if len(manifests) == 0 {
		t.Fatal("模块清单为空")
	}
	known := map[string]bool{}
	for _, m := range manifests {
		if known[m.Name] {
			t.Errorf("routers.ModuleManifests() 重复登记模块 %s", m.Name)
		}
		known[m.Name] = true
	}
	entries, err := os.ReadDir(filepath.Join("..", "module"))
	if err != nil {
		t.Fatalf("读取 internal/module 目录失败: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !known[entry.Name()] {
			t.Errorf("模块 %s 未登记到 routers.ModuleManifests()", entry.Name())
		}
	}
	for _, suite := range ModuleSuites() {
		for _, module := range suite.Modules {
			if !known[module] {
				t.Errorf("套件 %s 引用了未登记的模块 %s", suite.Name, module)
			}
		}
	}
}

func TestModulePlanCoreAndSuites(t *testing.T) {
	core, err := ModulePlan()
	if err != nil {
		t.Fatalf("核心计划失败：%v", err)
	}
	if len(core.Modules) == 0 || len(core.Disabled) == 0 {
		t.Fatalf("核心计划应至少含一个模块并跳过套件模块：%+v", core)
	}
	coreNames := map[string]bool{}
	for _, m := range core.Modules {
		coreNames[m.Name] = true
	}
	if !coreNames["user"] {
		t.Fatal("核心计划缺少访客账户模块")
	}
	if !coreNames["security"] {
		t.Fatal("核心计划缺少平台安全模块")
	}
	for _, module := range []string{"product", "inventory", "mail", "seo", "customer"} {
		if coreNames[module] {
			t.Fatalf("核心计划不应包含套件模块 %s", module)
		}
	}

	for _, suite := range ModuleSuites() {
		plan, err := ModulePlan(suite.Name)
		if err != nil {
			t.Fatalf("套件 %s 计划失败：%v", suite.Name, err)
		}
		names := map[string]bool{}
		for _, m := range plan.Modules {
			names[m.Name] = true
		}
		if names["customer"] != (suite.Name == "commerce") {
			t.Fatalf("客户后台应随交易套件启用，当前套件 %s", suite.Name)
		}
		for _, module := range suite.Modules {
			if !names[module] {
				t.Fatalf("套件 %s 未选中模块 %s", suite.Name, module)
			}
		}
		for coreName := range coreNames {
			if !names[coreName] {
				t.Fatalf("套件 %s 丢失核心模块 %s", suite.Name, coreName)
			}
		}
	}
	if _, err := ModulePlan("nope"); err == nil {
		t.Fatal("未知套件应报错")
	}
}
