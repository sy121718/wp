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
// Tables 与 I18nShards 都是**文件名**（不含 .sql）：
//   - Tables 对应 public/schema/tables/<name>.sql；
//   - I18nShards 对应 public/schema/tables/sys_i18n/<name>.sql。
//
// EntityTypes / BuilderSources 是模块向 builder 与评论/引用反查登记的扩展键；
// 为空表示该模块没有这类扩展。它们用于裁剪时判断模块间的可选依赖。
type Manifest struct {
	Name string

	Tables     []string
	I18nShards []string

	EntityTypes    []string
	BuilderSources []string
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
//   - Tables / I18nShards 条目非空、不带路径分隔符或 .sql 后缀、且全局唯一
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
		if strings.ContainsAny(key, `/\`) || strings.HasSuffix(key, ".sql") {
			*problems = append(*problems, fmt.Sprintf("%s 的%s %q 必须是文件名（不含路径与 .sql）", module, kind, key))
			continue
		}
		if prev, dup := seen[key]; dup && prev != module {
			*problems = append(*problems, fmt.Sprintf("%s %q 同时归属 %s 与 %s", kind, key, prev, module))
			continue
		}
		seen[key] = module
	}
}
