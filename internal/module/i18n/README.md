# i18n 模块 · 界面词条管理

后台词条列表与编辑从 HTTP 路由进入，列表查询见[列表服务](service/list.go)。[出厂词条](../../../public/lang/)由[共享词库](../../../pkg/i18n/)装载。界面取词见[取词技能](../../../.agents/skills/i18n-and-copy/SKILL.md)，业务内容译文见[内容翻译](../l10n/README.md)。

[主路由](../../routers/modules.go)在 `module` 回调中注入平台、页面服务和共享词库。

[HTTP 路由](http/i18n_router.go) · [词条编辑模板](../../templates/admin/system/i18n_form.html) · [相关测试](../../../public/test/i18n/feature/)
