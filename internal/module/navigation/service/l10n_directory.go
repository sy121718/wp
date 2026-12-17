package navigationservice

import l10ncontract "go_wp/internal/module/l10n/contract"

// L10nDirectory 暴露本模块的翻译目录实现；组合根注册给 l10n（AGENTS.md 不变量 9）。
func (s *Service) L10nDirectory() l10ncontract.EntityLister {
	return l10ncontract.NewEntityDirectory(s.m.ListL10nEntities)
}
