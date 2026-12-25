---
name: testing-and-arch-gates
description: 为 go_wp 变更选择定向验证、编写回归测试或解释架构门禁与生成物检查结果。
---

# 测试与门禁排错

## 从要证明的行为选测试

纯计算看所属包，Jet 实际输出查渲染测试，交互依赖脚本时用浏览器。事务、隔离和真实持久化用模块的 PG 夹具。架构门禁证明约束的特定形状，另用真实调用验证用户可见结果。

从受影响目录查现有用例与夹具，例如 `rg -n '^func (Test|Benchmark)' 路径`。在 `public/test/architecture/` 和 `scripts/` 按职责查对应门禁，阅读全文确认覆盖范围、参数与副作用。运行范围按仓库「测试」和「流程」确定。

## 让断言指向需求

- 用可独立观察的结果作比较，避免测试复写实现。失败分支同时看对外状态、内容与未发生的副作用。新增边界要能识别反例。
- 改分配字段或合并抽屉时，用 `go test -count=1 ./public/test/viewtest/templates ./public/test/architecture/templates -run '^Test(AssignmentDrawerSubmission|DrawerFragmentsHaveRootMarker)$'` 验证六个入口的字段、保存权限和抽屉根。标签表单复用另跑 `go test -count=1 ./internal/module/product/inbound/http -run '^Test(ProductTagDrawer|TaxonomyPagesSuccessRendersPage|TaxonomyEditDrawerReturnsFragment)'`。日期输入与操作条用 `go test -count=1 ./pkg/view/jet -run '^TestNativeControls'` 检查原生属性和错误诊断。
- 运行 `go test -count=1 ./public/test/architecture/templates -run '^TestDrawerFragments'` 检查 Jet 展开后引用闭包。用商品标签和发布历史验证真实片段没有残留受限标签，禁用标签的反例也应能触发门禁。
- 运行 `go test -count=1 ./pkg/view/jet -run '^Test(NativeFieldConditionalContainer|RowCheckFieldNamesAndDisabled|ResourceActionFormAssociationAndSwap|ResourceActionRejectsInvalidSwap)$'` 核对字段容器、勾选名与禁用状态、外部表单和更新目标。
- 折扣门槛运行 `go test -count=1 ./internal/module/order/{service,inbound/http} -run '^Test(ParseYuanToCentsAndFormat|DiscountConditionAmount|SaveDiscountRuleRejectsInvalidThreshold|DiscountsPageConditionAmounts)$'`。对照服务解析、拒绝写入和实际列表输出，确认错误金额既不导致 500，也不显示成零。
- 改[公共表格](../../../docs/ui-components.md#131-公共表格)后，用 `go test -count=1 ./public/test/viewtest/templates -run ^TestNativeTable` 核对勾选列和操作列的四种组合。比对条件表头、数据行与空态实际跨度，覆盖嵌套表格、行级禁选、外部表单和无权操作内容未输出。再用 `go test -count=1 ./cmd/jet-html-data` 与 `go run ./cmd/jet-html-data -check` 核对编辑器提示。
- 表头标签行为运行 `node --test internal/templates/static/js/ui/table-labels-browser.test.cjs`，核对浏览器确实启动并覆盖显式标签和动态重扫。时间展示与资源按钮运行 `go test -count=1 ./pkg/view/jet -run 'Test(NativeTimeRange|ResourceNativeBodies|RejectConflictingResourceBody|BadgeTranslatedBody)'`。另查徽标正文取词、空正文资源默认值、拒绝授权时正文不求值和各类表单的实际提交内容。
- 变更独立写操作时，运行 `python3 scripts/tests/test_write_endpoints_scan.py`、`python3 scripts/tests/test_write_attributes_scan.py` 及对应的 `bash scripts/check-write-endpoints.sh`、`bash scripts/check-write-attributes.sh`。分别核对固定地址和查询串动态的地址，未装配真实路由时记录未验证。
- 改字段、标签页或批量按钮时，运行 `go test -count=1 ./pkg/view/jet -run 'Test(NativeField|TabsInitialSelection|NativeBulkSubmitter)'`。对照真实渲染结果，检查辅助说明去重、父级选择只求值一次、嵌套组独立、按钮正文和提交属性保留、无权按钮未输出。日期区间改动在资产构建后用 `node --test internal/templates/static/js/ui/daterange*.test.cjs` 验证，确认浏览器场景真实执行，分别检查首次挂载、销毁、重挂、克隆和表单重置。
- 门禁报错回到实际命中代码，区分职责越界、扫描器遗漏和台账漂移。生成物差异先查来源，避免为通过检查直接改输出或扩白名单。
- 需要限定用例时使用 `go test 包路径 -run '用例表达式' -count=1 -v`，替换为实际包和函数。确认目标确实执行，分别说明跳过、未命中、环境限制与已验证行为。

模板变更先按 [部件手册](../../../docs/ui-components.md) 选择 Jet 展开、真实渲染和浏览器测试。分别核对原生属性、提交字段、注册端点和动作组合，区分源码扫描与展开后的实际请求。

Jet 指令调整按 [前端层与入口](../../../AGENTS.md#前端层与入口) 同步编辑器数据。运行 `go test -count=1 ./pkg/view/engine ./pkg/view/jet ./cmd/jet-html-data` 与 `bash scripts/check-jetcheck.sh`。用拼错指令、重复属性和用错插槽的模板反查错误位置，再用真实模板验证输出。将 HTML 指令补全和 Jet 编译诊断分开验收。

操作消息改动先跑 [Action 用例](../../../pkg/view/action_test.go) 和 [HTML 失败用例](../../../pkg/view/failure_template_test.go)，再验证缺标记、状态不一致、静默模式下失败可见和迟到请求。路由协议变化同步检查 jetcheck、命名路由夹具与鉴权扫描器。

改类型生成器后运行 `bash scripts/check-ts-typecheck.sh` 和 `bash scripts/tests/test_ts_declarations.sh`，确认孤立声明里的未知类型会触发失败。编译器试切另按[隔离验证流程](../../../docs/frontend-typescript.md)对照产物。

改抽屉引用后运行 `go test -count=1 ./public/test/architecture/templates ./public/test/viewtest/templates -run 'Test(DrawerTableDependencies|DrawerFragments|PurchaseReturnDrawerTable)'`。验证 `x-table` 独立可用，实际引入 `x-thumb` 时仍能拦截运行时模板。

[AGENTS.md](../../../AGENTS.md) · 测试、流程、门禁
