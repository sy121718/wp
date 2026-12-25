package l10nhttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：l10n 拥有内容本地化槽位表，
// 词条分组 l10n 归 public/lang/{zh-CN,en-US}/l10n.json（翻译中心界面文案）。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name:       "l10n",
		Tables: []string{
			"sys_l10n_job",
			"sys_l10n_setting",
			"sys_localization",
		},
		I18nShards: []string{"l10n"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *Module) ModuleManifest() modulekit.Manifest { return Manifest() }
