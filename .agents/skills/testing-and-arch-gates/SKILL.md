---
name: testing-and-arch-gates
description: 为 go_wp 变更选择定向验证、编写回归测试或解释架构门禁与生成物检查结果。
---

# 测试与门禁排错

## 从要证明的行为选测试

纯计算看所属包，Jet 实际输出查渲染测试，交互依赖脚本时用浏览器。事务、隔离和真实持久化用模块的 PG 夹具。架构门禁证明约束的特定形状，另用真实调用验证用户可见结果。

从受影响目录查现有用例与夹具，例如 `rg -n '^func (Test|Benchmark)' 路径`。在 `public/test/architecture/` 和 `scripts/` 按职责查对应门禁，阅读全文确认覆盖范围、参数与副作用。运行范围按仓库「测试」和「流程」确定。

## 让断言指向需求

- 跨层结果直接断言等式，页面核对真实 HTML 片段，避免测试复写实现。失败同时断言状态码、对外文案、内部错误未泄漏及副作用未发生。新增边界要能识别反例。
- 修改依赖查询时，检查 `wp deps` 的正反向结果、字段定位、缺失与过期生成文件、配置值不外泄和只读行为，核对 `wp check` 的接线未变。
- 变更模块接入时，在[主路由](../../../internal/routers/modules.go)核实一次登记覆盖清单、路由和可选任务。用 `go run ./cmd/wp check` 只读核验接线、清单和路由门禁。变更[接线生成器](../../../internal/tools/modulewire/)时，覆盖漏传、错型、歧义、环、空实例和生成物过期。验证每个登记模块只构造一次，特殊适配、构造、初始化、晚接各自遵守依赖顺序，挂载仍遵守主路由顺序。检查适配和初始化失败能否定位到模块并保留原错误。修正源声明后用 `go run ./cmd/wp wire` 生成并核对差异。再实际请求目标路由并检查权限拒绝。目录调整要验证 `internal/module/*/http` 和同级 `tasks` 的代码、扫描器、脚手架与夹具，避免匹配数归零后误判通过。
- 服务层正确、HTTP 结果异常时，逐项比较测试路由与生产装配的守卫、响应协议、共享出口和视图绑定。
- 并发或重试用独立事务读回状态与计数。断言故障确实触发、恢复后副作用只发生一次。
- 门禁失败先区分行为回归、夹具过期与扫描误判。用带压制注释的违规样本与仅含同名字符串的合法样本验证扫描器。检查工具失败时，确认退出码传到上层。
- 需要限定用例时使用 `go test 包路径 -run '用例表达式' -count=1 -v`，替换为实际包和函数。确认目标确实执行，分别说明跳过、未命中、环境限制与已验证行为。

按[部件手册](../../../docs/ui-components.md)核对真实渲染。表格切换选择与操作权限，比较表头、行和空态跨度。控件查销毁重挂、表单归属与实际请求。

Jet 指令调整按 [Jet 技能](../admin-ui-jet-native/SKILL.md) 同步编辑器数据。运行 `go test -count=1 ./pkg/view/engine ./pkg/view/jet ./cmd/jet-html-data` 与 `bash scripts/check-jetcheck.sh`。用拼错指令、重复属性和用错插槽的模板反查错误位置，再用真实模板验证输出。将 HTML 指令补全和 Jet 编译诊断分开验收。

操作消息改动先跑 [Action 用例](../../../pkg/view/action_test.go) 和 [HTML 失败用例](../../../pkg/view/failure_template_test.go)，再验证缺标记、状态不一致、静默模式下失败可见和迟到请求。路由协议变化同步检查 jetcheck、命名路由夹具与鉴权扫描器。

改类型生成器后运行 `bash scripts/check-ts-typecheck.sh` 和 `bash scripts/tests/test_ts_declarations.sh`，确认孤立声明里的未知类型会触发失败。编译器试切另按[隔离验证流程](../../../docs/frontend-typescript.md)对照产物。

抽屉沿 Jet 展开后的引用检查受限标签，验证共享字段、保存权限和片段根，覆盖独立加载与整页复用。

## 范围与成本

- 新边界先让违规样本变红，再修实现。台账双向校验新增与清理，诊断指出修复方向。检查[扫描测试](../../../public/test/architecture/)与[脚本清单](../../../scripts/README.md)，`bash scripts/check-static-scans.sh` 会运行 security 和 architecture 下全部扫描，日常按需选包和用例。文档改动核对[引用门禁](../../../public/test/architecture/docs_pointer_test.go)及变更链接的目标和锚点。计数只作线索，回读语义，不用整段豁免。
- 模块重构完成后按新契约统一改测试。纯逻辑用 `go test ./internal/module/<mod>/...`，组件在组件包测。真实链路用 `go test ./public/test/<mod>/feature -run 'TestA|TestB' -count=1`，失败定位具体用例，收尾每个相关模块只跑一次 feature 整包。整仓测试与全门禁仅按用户明确要求执行。
- 真实 PG 按[测试索引](../../../public/test/CLAUDE.md)用 `support.NewMigratedPGTestDB` 克隆已载入 public/schema 的模板库，词库用例查 [NewI18nTestDB](../../../public/test/support/i18n_db.go)。禁止手写建表、跑迁移链或重放 seed 来搭夹具。使用隔离配置、数据库、Redis 和临时产物目录，避免读取业务 config.yaml 或覆盖真实文件。
