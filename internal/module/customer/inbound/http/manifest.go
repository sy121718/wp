package customerhttp

import "go_wp/pkg/modulekit"

// 客户后台组合已有账户与交易数据，不持有用户表或重复装载用户词库。
func Manifest() modulekit.Manifest { return modulekit.Manifest{Name: "customer"} }

func (m *CustomerModule) ModuleManifest() modulekit.Manifest { return Manifest() }
