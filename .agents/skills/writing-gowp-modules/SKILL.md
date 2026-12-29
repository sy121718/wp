---
name: writing-gowp-modules
description: 新增或拆分 go_wp 业务域、设计模块契约、调整装配与依赖方向。
---

# 编写 go_wp 模块

## 按业务归属划边界

普通后台 CRUD 从实际页面、抽屉和提交动作出发。新增 JSON 入口先指出结构化消费者或独立契约，按[双入口盘点](../../../docs/ssr-route-audit.md)核实仓内使用和外部依赖。不要为占用授权路径生成平行 API。

从用户动作找数据的拥有者、决策者和消费者。层归属表写清每处修改承担的职责。能在现有子域表达的变更就近完成，不因增加一个页面或动作拆一套包。

查[模块索引](../../../internal/module/CLAUDE.md)和所属模块 README。按业务子域组织控制器和 service。payment、inventory 等独立重域宜单设模块，通常 5k–20k 行，规模只作参考。对照[脚手架](../../../cmd/make-module/main.go)核对真实调用。

## 从调用方向逐层检查

- `http` 共用主 Handle，按[响应与绑定](../binding-and-write-actions/SKILL.md)转交。允许独立调用多个 service，不循环查数、不拼 map、字符串、URL 或加工显示。禁止按页面和 JSON 拆 Handle、直接引入 model、数据库接口或驱动、`pkg/database`、`pkg/rls`、`pkg/casbin`，不造 `run*Write`、`bind*Form`、`toAnySlice` 等转发层。
- dto 承载请求基础校验和 JSON 响应，不适配表单编码、不生成界面属性或文案、不注入语言、不引用 service/model。enums 声明枚举与[业务错误](../i18n-and-copy/SKILL.md)。同含义、来源、可见范围与生命周期可复用，脱敏、外部解码或新语义才转换。商品标题、用户译文、存储 HTML 是业务事实，不凭 Title/Text/Label 判层。
- service 决定校验、事务、结果匹配、筛选排序、金额比例、业务分级与允许动作。提交时重新校验。不得定义 `*PageResp`、取词、引用模板或视图包装。整段页面加工不能搬进 service。视图选择徽标、颜色和布局，不把纯视觉分档改名塞入共享 Go 函数。用户保存的设计配置是构建输入。
- [model](../database-and-rls/SKILL.md) 管理本模块表。按语义分开 `CreateTx/CreateBatchTx`、`PatchTx/ReplaceTx/UpdateBatchTx` 和 `DeleteTx/DeleteBatchTx`，固定列写入，不暴露任意列更新，不引用 service。禁止泛型 BaseRepository/BaseCRUDService。
- contract 只含接口和不可变 DTO，优先 `type Xxx = dto.Xxx`，接口不加泛型参数，不依赖其他模块的 service/model 或 builder/core。同一下游首选一个精简接口，`TestServiceDownstreamContractFieldCap` 上限 2。跨模块用 `Basic` 投影的 `ByIDs/BySKUs/ListAllBasic` 等一次批量获取再本地匹配，大表 All 带范围或上限，检查空集、重复和缺失。禁止 N+1 或来回调用。
- outbound 只适配外部系统或解除真实依赖环。单向契约直连，检查 `TestCrossModuleOutboundAllowlist`。

## 从组合根检查实际依赖

用模块目录名查询。`go run ./cmd/wp deps customer` 查字段来源，`go run ./cmd/wp deps order --used-by` 查订单模块的直接使用方。输出中的 `order.Service` 标识订单模块。`wire` 标签用[生成器的来源键](../../../internal/tools/modulewire/resolve.go)，订单模块有实例字段 `orders`，指定它用 `wire:"orders.Service"`。无实例字段时用模块目录名加 `.Service`，例如 `wire:"cart.Service"`。详见[查询说明](../../../docs/guide/modules.md#查询模块依赖)。

基础层（project/i18n/media/sysconfig/admin）← 站点引擎（block/contenttemplate ← page/presentation/navigation/publication）← 通用能力（comment/masterdata）← 具体业务。引擎、通用能力的 service 不引用具体业务包。数据源、引用反查、影响面与实体类型由底层定义读口或登记口，上层经组合根登记。回调也按实际调用判断方向。

1. 已有模块增加端点直接改 `http/<mod>_router.go`。新模块按[脚手架](../../../cmd/make-module/main.go)实现 `Manifest`、`New<Mod>Module(d <Mod>Deps)`、`ModuleManifest` 和 `Setup`。在[主路由](../../../internal/routers/modules.go)导入模块的 `http` 包，向 `ModuleManifests()` 添加一项，例如 `noticehttp.Manifest(),`。模块的 `ModuleManifest()` 复用 `Manifest()`。核对套件归属、表、词条与权限，见[接入示例](../../../docs/guide/modules.md)。
2. 跨模块调用时，在消费方 `Deps` 声明窄接口，构造时传给 service。普通模块在主路由登记后无需改 `moduleWiring`、写 `provideXxx` 或维护第二份清单。检查匹配服务的业务含义、工程与站点范围。多实现参照[词条模块](../../../internal/module/i18n/README.md)明确选择来源。访客写入链用 `wire:"visitorWrites"`，只有能安全处理依赖缺失时才用 `wire:",optional"`。
3. 构造可能失败时返回模块指针和错误。组合根需要复用实例时才保留类型明确的字段。`provideXxx` 直接返回仅含特殊参数的具名 `Deps` 字面量。构造后初始化用 `readyXxx() error`，真环或晚接用 [Link](../../../internal/routers/links.go)。详见[适配和初始化](../../../docs/guide/modules.md#特殊依赖与初始化)。
4. service 构造接数据库及契约，内部组合 model，禁止导出接收 `*model.Model` 的 New 构造。开放 API 网关先挂载，模块 Setup 用成品服务挂路由，最后收集发现信息。需要独立任务时在模块根建与 `http/` 同级的 `tasks/`，由模块提供 `Tasks()` 或 `RegisterTaskHandlers()`，组合根统一登记与启停。无对应职责时省去空的任务方法和 Link。
5. `pkg/platform` 只放平台句柄。禁止查找业务服务、反射容器、全局工厂、包级自动注册、进程单例和统一服务参数袋。切片转 `[]any` 用 `utils.AnySlice[T]`。其余平台能力查[包索引](../../../pkg/CLAUDE.md)。

装配变更后运行 `go run ./cmd/wp wire`，核对 `git diff -- internal/routers/wiring_gen.go`，再运行 `go run ./cmd/wp check`。新增或调整接口实现时，检查其他模块是否也匹配了这个实现。多个候选会报错，唯一候选换成另一服务仍可能通过检查。
