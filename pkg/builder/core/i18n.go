package core

// I18nAware 由「视图文案只能在构建期取词」的组件实现。
//
// 迁移中的历史机制：模板拿不到请求级 t 时，Go 侧只能用 key + 兜底文案换取译文。
// 新组件一律在模板里写 t("key", "兜底")，退出这条路径 —— 迁移台账见
// tasks/todo.md 的「组件取词迁到模板 t」。
type I18nAware interface {
	ApplyI18n(text func(key, fallback string) string)
}
