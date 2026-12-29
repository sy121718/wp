# 框架入口索引

界面请求从 [视图绑定](../pkg/web/view_binding.go) 与 [请求处理](../pkg/view/ui/src/js/ui/request.ts) 两端核对，示例见 [请求指南](guide/http-and-writes.md)。

架构判断见 [AGENTS.md](../AGENTS.md)。本文按调用关系定位源码。想了解旧接口为何消失，见 [架构演进与重构复盘](architecture-evolution.md)。

## 从启动到一次请求

| 要查什么 | 从哪里跟进 |
|---|---|
| 模块在哪登记、接线和启动 | [主路由](../internal/routers/modules.go)登记模块。[生成的接线](../internal/routers/wiring_gen.go)按依赖顺序构造所有实例，[启动阶段](../internal/routers/routes.go)按清单顺序挂载。特殊适配与初始化查[组合根](../internal/routers/providers.go)，真环或晚接查[跨模块接线](../internal/routers/links.go)。详见[接入示例](guide/modules.md) |
| 实际挂载的权限 | [路由元数据](../pkg/web/route_meta.go) → [后台视图端口](../internal/routers/view_ports.go) 的 CanAccess → [授权判断](../pkg/middleware/casbin.go)。开放接口另查 [网关装配](../internal/routers/openapi_install.go) |
| 表单、数据和文件 | [请求绑定与写操作指南](guide/http-and-writes.md) 对照输入、控制器结果和前端接收端 |
| 后台模板和显示函数 | [请求结果](../pkg/web/result.go) → [页面上下文](../pkg/view/admin_page.go) → [Jet 渲染适配](../pkg/view/jet/jet_render.go)。语法与执行看 [内化引擎](../pkg/view/engine/doc.go)，页面复用看 [部件手册](ui-components.md) |
| 静态资源来自哪里 | [应用合成入口](../internal/templates/static_embed.go) 组合公共 UI、编辑器与应用资产。生成与校验从 [资产构建命令](../cmd/assetbuild/) 查起 |
| 工程与站点 | [Host 绑定与刷新](../internal/routers/host_registry.go) 和 [静态面、业务面挂载](../internal/routers/routes.go)。控制面写入另看 [工程作用域](../pkg/rls/rls.go) 与所属模块的站点查询 |
| 组件到上线产物 | [构建器](../pkg/builder/) → [应用侧编译与发布适配](../internal/builder/publish/) → [发布内核](../pkg/publish/publisher.go) → [激活状态](../pkg/publish/publication.go) |
| 表结构和词库 | [结构源](../public/schema/)、[系统词条默认源](../public/lang/) 与 [词库升级说明](i18n-l10n-upgrade.md) 分别查证 |

## 路由为什么命中这个处理器

[路由入口](../pkg/web/router.go) 把匹配交给 [路径索引](../pkg/web/route_tree.go)。定位问题时带上方法和完整路径。纯静态路径先查表，动态树逐段优先尝试静态、单段参数和末尾通配。通配可以接空余段。高优先级分支找不到当前方法的处理器时仍会回退，静态表的方法未命中也能继续查树。最终有路径、无匹配方法才汇总 Allow 并返回 405。

同层参数名来自各自路由。相同方法和形状重复注册时，后者可能被先注册的处理器遮蔽。HEAD 在没有显式处理器时可复用 GET。实例见 [路由优先级用例](../pkg/web/router_priority_test.go)。
