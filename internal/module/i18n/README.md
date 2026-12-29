# i18n 模块 · 界面词条管理

后台词条列表与编辑从 HTTP 路由进入，列表查询见[列表服务](service/list.go)。[出厂词条](../../../public/lang/)由[共享词库](../../../pkg/i18n/)装载。界面取词见[取词技能](../../../.agents/skills/i18n-and-copy/SKILL.md)，业务内容译文见[内容翻译](../l10n/README.md)。

[词库修订记录](../../../public/schema/tables/sys_i18n_revision.sql)的 `id = 1` 同时保存资源版本、种子摘要和首次分类时间。后台改词和种子同步共用事务级顾问锁。仅接受摘要不递增资源版本，重复同步返回现有版本。已有词条但缺少首次分类时间时，先按[升级说明](../../../docs/i18n-l10n-upgrade.md)分类，防止覆盖运营译文。见[同步与回滚测试](../../../public/test/i18n/feature/seed_sync_test.go)。

在[主路由](../../routers/modules.go)登记 `i18nhttp.Manifest()`。[生成的接线](../../routers/wiring_gen.go)按 `Deps` 注入平台、页面服务和词典读口。页面和展示实例服务都满足 `i18nPageMarker`，因此 `Deps.Pages` 用 `wire:"page.Service"` 指定负责标记页面过期的实现。

[HTTP 路由](http/i18n_router.go) · [词条编辑模板](../../templates/admin/system/i18n_form.html) · [相关测试](../../../public/test/i18n/feature/)
