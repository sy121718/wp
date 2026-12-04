// Package modulekit 是模块对组合根的自包含协议（T38 阶段 2）。
//
// 设计目标：二开裁剪可选业务套件时，能在**显式列表**上知道每个模块拥有哪些表、
// 系统词条分片与扩展声明，而不引入反射 ServiceProvider、包级全局单例或自动装配。
// 组合根仍然显式 New/Link/Setup；本包只提供声明结构与一致性校验。
package modulekit

import (
	"fmt"
	"sort"
	"strings"

	"go_wp/pkg/lifecycle"
)

// Manifest 是模块的自包含声明。
//
// Tables 与 I18nShards 都是**文件名**（不含扩展名）：
//   - Tables 对应 public/schema/tables/<name>.sql；
//   - I18nShards 对应 public/lang/{zh-CN,en-US}/<name>.json 的词条分组。
//
// EntityTypes / BuilderSources 是模块向 builder 与评论/引用反查登记的扩展键；
// 为空表示该模块没有这类扩展。它们用于裁剪时判断模块间的可选依赖。
type Manifest struct {
	Name string

	Tables     []string
	I18nShards []string

	EntityTypes    []string
	BuilderSources []string

	// Requires 是模块之间的显式依赖（可选），用于套件裁剪时的闭包校验。
	Requires []string
}

// Provider 由模块的可选实现暴露自包含声明。
//
// 组合根不靠类型断言自动发现它：模块在组合根的显式清单里交出 Manifest，
// 再由 Validate 做全局一致性校验。
type Provider interface {
	ModuleManifest() Manifest
}

// SetupModule / TaskModule 是可选的模块生命周期；组合根按显式顺序调用。
type SetupModule interface {
	Setup()
}

type TaskModule interface {
	Tasks() []lifecycle.BackgroundTask
}

// Validate 校验一组 Manifest 的全局一致性。
//
// 判据：
//   - Name 非空且唯一；
//   - Tables / I18nShards 条目非空、不带路径分隔符或文件后缀、且全局唯一
//     （一张表只能有一个属主模块；共享表不进 Manifest）；
//   - EntityTypes / BuilderSources 全局唯一（一个扩展键只能登记一次）。
func Validate(manifests []Manifest) error {
	var problems []string
	names := map[string]string{}
	tables := map[string]string{}
	shards := map[string]string{}
	entities := map[string]string{}
	sources := map[string]string{}

	for i, m := range manifests {
		name := strings.TrimSpace(m.Name)
		if name == "" {
			problems = append(problems, fmt.Sprintf("第 %d 个模块缺少 Name", i+1))
			continue
		}
		if prev, dup := names[name]; dup {
			problems = append(problems, fmt.Sprintf("模块名 %q 重复（%s 与 %s）", name, prev, name))
		} else {
			names[name] = name
		}
		checkKeys(&problems, name, "表", m.Tables, tables)
		checkKeys(&problems, name, "词条分片", m.I18nShards, shards)
		checkKeys(&problems, name, "实体类型", m.EntityTypes, entities)
		checkKeys(&problems, name, "Builder 源", m.BuilderSources, sources)
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("模块自包含声明不一致：\n  - %s", strings.Join(problems, "\n  - "))
}

func checkKeys(problems *[]string, module, kind string, keys []string, seen map[string]string) {
	for _, raw := range keys {
		key := strings.TrimSpace(raw)
		if key == "" {
			*problems = append(*problems, fmt.Sprintf("%s 的%s列表含空条目", module, kind))
			continue
		}
		if strings.ContainsAny(key, `/\`) || strings.HasSuffix(key, ".sql") || strings.HasSuffix(key, ".json") {
			*problems = append(*problems, fmt.Sprintf("%s 的%s %q 必须是文件名（不含路径与后缀）", module, kind, key))
			continue
		}
		if prev, dup := seen[key]; dup && prev != module {
			*problems = append(*problems, fmt.Sprintf("%s %q 同时归属 %s 与 %s", kind, key, prev, module))
			continue
		}
		seen[key] = module
	}
}

// Suite 是一个可选业务套件的模块清单（业务语义放组合根，不放进 pkg）。
type Suite struct {
	Name    string
	Modules []string
}

// Plan 是套件裁剪的结果：选中模块、被跳过模块与聚合后的文件清单。
type Plan struct {
	Modules    []Manifest
	Disabled   []string
	Tables     []string
	I18nShards []string
}

// BuildPlan 按显式套件开关计算装配/裁剪清单。
//
// 规则：
//   - 不在任何套件里的模块是核心底座，永远选中；
//   - 只有启用套件里的模块才选中；模块不可同时属于两个套件；
//   - Requires 做闭包校验：依赖模块未选中即报错（不静默降级、不自动启用别的套件）；
//   - 结果按模块名排序，Tables / I18nShards 去重排序。
func BuildPlan(manifests []Manifest, suites []Suite, enabledSuites []string) (Plan, error) {
	if err := Validate(manifests); err != nil {
		return Plan{}, err
	}
	byName := make(map[string]Manifest, len(manifests))
	for _, m := range manifests {
		byName[m.Name] = m
	}

	suiteOf := map[string]string{}
	suiteExists := map[string]bool{}
	for _, s := range suites {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return Plan{}, fmt.Errorf("套件名不能为空")
		}
		if suiteExists[name] {
			return Plan{}, fmt.Errorf("套件名 %q 重复", name)
		}
		suiteExists[name] = true
		for _, module := range s.Modules {
			module = strings.TrimSpace(module)
			if module == "" {
				return Plan{}, fmt.Errorf("套件 %q 含空模块名", name)
			}
			if _, ok := byName[module]; !ok {
				return Plan{}, fmt.Errorf("套件 %q 引用了不存在的模块 %q", name, module)
			}
			if prev, dup := suiteOf[module]; dup {
				return Plan{}, fmt.Errorf("模块 %q 同时属于套件 %q 与 %q", module, prev, name)
			}
			suiteOf[module] = name
		}
	}

	enabled := map[string]bool{}
	for _, name := range enabledSuites {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if !suiteExists[name] {
			return Plan{}, fmt.Errorf("启用了不存在的套件 %q", name)
		}
		enabled[name] = true
	}

	selected := map[string]bool{}
	for _, m := range manifests {
		suite, inSuite := suiteOf[m.Name]
		if !inSuite || enabled[suite] {
			selected[m.Name] = true
		}
	}
	for name := range selected {
		for _, req := range byName[name].Requires {
			req = strings.TrimSpace(req)
			if req == "" {
				continue
			}
			if _, ok := byName[req]; !ok {
				return Plan{}, fmt.Errorf("模块 %q 依赖不存在的模块 %q", name, req)
			}
			if !selected[req] {
				return Plan{}, fmt.Errorf("模块 %q 依赖 %q，但后者所属套件未启用", name, req)
			}
		}
	}

	names := make([]string, 0, len(selected))
	for name := range selected {
		names = append(names, name)
	}
	sort.Strings(names)
	tables := map[string]bool{}
	shards := map[string]bool{}
	plan := Plan{Modules: make([]Manifest, 0, len(names))}
	for _, name := range names {
		m := byName[name]
		plan.Modules = append(plan.Modules, m)
		for _, t := range m.Tables {
			tables[t] = true
		}
		for _, s := range m.I18nShards {
			shards[s] = true
		}
	}
	for name := range byName {
		if !selected[name] {
			plan.Disabled = append(plan.Disabled, name)
		}
	}
	sort.Strings(plan.Disabled)
	for t := range tables {
		plan.Tables = append(plan.Tables, t)
	}
	for s := range shards {
		plan.I18nShards = append(plan.I18nShards, s)
	}
	sort.Strings(plan.Tables)
	sort.Strings(plan.I18nShards)
	return plan, nil
}
