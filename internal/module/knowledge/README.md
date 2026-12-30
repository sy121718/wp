# knowledge 模块 · 知识库与检索

从[知识服务](service/knowledge_service.go)查工程文档与检索，从[账号知识库](service/knowledge_account.go)查个人文档归属和平台公共文档的发布、删除权限。检索在技能运行中的使用方式见[内置技能](../skill/README.md)。

[HTTP 路由](http/knowledge_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/knowledge/) · [相关测试](../../../public/test/knowledge/feature/)

## 主题设计基础预设

在知识检索中输入 `design-dining` 查看咖啡与餐饮示例。其余行业见[设计资料目录](service/design/)。专题可查 `design-motion`（滚动与微交互）、`design-navigation`（导航与弹窗焦点）、`design-catalog`（目录操作）和 `design-distinction`（主题差异）。

这些随程序提供的只读参考不写入文档管理列表。要替换建议，在当前个人空间或工程共享范围导入相同文档键的规范，例如用 `design-dining` 保存本店选豆要求。站点专属资料不作为全工程设计规范。设计建议不能作为库存、价格、评价等业务事实。
