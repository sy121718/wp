# 业务模块索引

按业务问题找下方模块。每份说明列出请求入口、关键处理步骤和相关测试。架构判据见 [AGENTS.md](../../AGENTS.md)，新增模块、调整依赖与事务时查[模块开发技能](../../.agents/skills/writing-gowp-modules/SKILL.md)。

## 沿请求查代码

1. 普通模块在 `http/` 的 `Deps` 声明依赖。组合根只改[主路由](../routers/modules.go)，导入模块并在 `ModuleManifests()` 登记一次。Air 会在保存后自动生成。也可运行 `go run ./cmd/wp wire` 更新[静态接线](../routers/wiring_gen.go)，用 `go run ./cmd/wp check` 核验。已有模块新增端点只改模块内的路由与相应实现。
   - [查询直接依赖](../../docs/guide/modules.md#查询模块依赖)用 `go run ./cmd/wp deps customer`，反查使用方用 `go run ./cmd/wp deps order --used-by`。
   - 所有模块的构造调用均由生成器按依赖顺序输出。特殊适配查[基础服务](../routers/providers_foundation.go)、[内容](../routers/providers_content.go)、[交易](../routers/providers_commerce.go)或[分析](../routers/providers_insight.go)。真环和晚接查[跨模块接线](../routers/links.go)，任务收集查[模块注册](../routers/module_registration.go)，启停查[后台任务](../routers/background_tasks.go)。详见[接入示例](../../docs/guide/modules.md)。
2. 模块内从 `http/<模块名>_router.go` 查路由、守卫和处理器。开放 API 从 `p.OpenAPI` 的挂载点追到处理器，例如[页面路由](page/http/page_router.go)与[开放接口](page/http/page_openapi_handle.go)。沿 `dto/` 查请求校验与返回结构，沿 `enums/` 查状态和业务错误。独立后台循环放在与 `http/` 同级的 `tasks/`，从模块的 `Tasks()` 查挂载。
3. 从 `service/` 查规则、事务和结果计算，从 `model/` 查表读写、聚合与锁。跨模块调用从 `contract/` 的接口与数据类型回查实现和接线，外部适配查 `outbound/`。
4. 页面与片段见[应用模板](../templates/CLAUDE.md)，接口链路、渲染和架构门禁见[测试目录](../../public/test/CLAUDE.md)。

目录按实际职责设置。例如 `overview` 直接组合只读契约，`workbench` 负责编辑器接线，`i18n` 通过共享词库提供管理能力。

## 表隔离约定

查模块自有表先看 `http/` 包中 `Manifest().Tables`，例如[库存声明](inventory/http/inventory_router.go)和[页面声明](page/http/manifest.go)，共享表需另查 [SQL 结构](../../public/schema/)。[个人工作台](../routers/aiworkspace/manifest.go)组合 ai、knowledge、skill 的 `PersonalManifest()`，只选取完整清单中不依赖工程或站点的表。

跨域读取走所属模块的契约。例如[概览处理器](overview/http/overview_router.go)通过库存与采购各自的 `OverviewStatsReader` 获取统计。Service 通过本模块 Model 读写，事务内也不直接用数据库句柄拼查询。检查跨模块引入 model/service 和裸查询时，结合[语法门禁](../../public/test/architecture/service_db_boundary_gate_test.go)与[句柄类型门禁](../../public/test/architecture/service_db_type_boundary_test.go)。

## 工程、身份与平台

- [project](project/README.md) · 工程与站点
- [admin](admin/README.md) · 后台账号与授权
- [user](user/README.md) · 访客账号与会话
- [security](security/README.md) · 安全设置与事件统计
- [sysconfig](sysconfig/README.md) · 系统参数与外观
- [i18n](i18n/README.md) · 界面词条管理
- [masterdata](masterdata/README.md) · 主数据变更记录
- [correction](correction/README.md) · 业务更正与冻结
- [webhook](webhook/README.md) · 事件通知与投递

## 内容与可视化编辑

- [workbench](workbench/README.md) · 可视化编辑器接线
- [blueprint](blueprint/README.md) · 页面蓝图
- [block](block/README.md) · 区块与组件接口
- [page](page/README.md) · 页面文档与发布
- [content](content/README.md) · 文章与内容来源
- [contenttemplate](contenttemplate/README.md) · 内容模板与站点绑定
- [presentation](presentation/README.md) · 展示实例与站点表单
- [navigation](navigation/README.md) · 导航菜单
- [media](media/README.md) · 媒体与衍生资源
- [l10n](l10n/README.md) · 内容翻译与本地化
- [comment](comment/README.md) · 评论与审核

## 构建、发布与流量

- [build](build/README.md) · 构建队列
- [artifact](artifact/README.md) · 构建产物与回收
- [publication](publication/README.md) · 发布路由与站点文件
- [analytics](analytics/README.md) · 访问采集与分析
- [seo](seo/README.md) · 搜索优化与报告

## 商品、交易与履约

- [product](product/README.md) · 商品与规格
- [cart](cart/README.md) · 购物车与结账
- [order](order/README.md) · 订单与售后
- [payment](payment/README.md) · 支付与退款
- [fx](fx/README.md) · 汇率与本位币
- [subscription](subscription/README.md) · 订阅与续期
- [funnel](funnel/README.md) · 加购活动与报价
- [inventory](inventory/README.md) · 仓库与库存
- [purchase](purchase/README.md) · 采购与收货
- [overview](overview/README.md) · 库存与采购概览

## 客户与营销

- [customer](customer/README.md) · 客户管理与分析
- [membership](membership/README.md) · 会员等级与权益
- [loyalty](loyalty/README.md) · 积分策略与兑换
- [giftcard](giftcard/README.md) · 礼品卡发放与使用
- [affiliate](affiliate/README.md) · 推广与佣金
- [mail](mail/README.md) · 邮件模板与营销

## 智能工作台与沟通

- [ai](ai/README.md) · 智能助手与工作流
- [skill](skill/README.md) · 内置技能与技能仓库
- [knowledge](knowledge/README.md) · 知识库与检索
- [imbot](imbot/README.md) · 即时通信机器人
- [livechat](livechat/README.md) · 在线客服
