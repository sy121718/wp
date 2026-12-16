# T58 Jet 主线收口验收记录

日期：2026-12-05。范围：安全链下标语义、页面字段阻断、动态 URL 完整值检查与存量接入。本记录只描述本批实现与验收，不把 T46–T58 全部任务合并判为完成，也不产生第二份架构判据；层边界仍以根 AGENTS.md 为准。

## 层归属与决定

| 落点 | 归属 | 本批决定 |
|---|---|---|
| `pkg/view/engine` | 模板引擎基础设施 | 安全链只在 nil 起点短路；非 nil 空切片、越界与下标类型错误照常报错 |
| `cmd/jetcheck` | 静态检查工具 | 页面字段问题进入失败清单，类型加载错误终止检查；补函数、条件及运算表达式实参遍历 |
| 五个模板根 | 前端模板资产 | 动态 href/src/action 的完整值经 safeURL；不把片段校验当作完整 URL 校验 |
| `scripts/check-jetcheck.sh` | 门禁 | URL 与字段独立阻断，既有词条漂移计数不得抵消这两类问题 |
| 组件测试夹具 | 测试接线 | 使用生产 NewJetSetFromLoader 注册真实模板函数，而非临时补一份测试专用 safeURL |

## 实现

1. `pkg/view/engine/eval.go` 删除安全下标分支里吞掉 resolveIndex 错误的逻辑。nil 起点仍跳过下标求值；补五类错误回归与副作用下标不执行回归，同步 `node.go`、`parse.go` 的语义注释。
2. `cmd/jetcheck/pages.go` 的 reportPageFields 返回问题与错误，`main.go` 将字段问题纳入 exit 1，检查器错误为 exit 2。函数调用、三目、比较、逻辑、算术、空值合并与下标等表达式中的字段也参与遍历。
3. 新增 `cmd/jetcheck/urls.go` 与 `urls_test.go`。用等长 Jet 遮蔽保留原始偏移，再由 HTML tokenizer 定位真实属性，最后用 Jet AST 验证完整值出口；覆盖注释、引号、分支、伪函数文本、管道、拼接及控制标签紧贴属性名等情况。
4. 在 `internal/templates`、`pkg/view/ui/templates`、`pkg/builder/components`、`internal/builder`、`pkg/builder/editor/templates` 五根迁移 220 个模板文件中的 585 个 URL 值。拼接值先合成为完整字符串再校验；HTML 实体只转义一次。该数字来自迁移工具执行记录，不是以当前混合工作树 diff 推算。
5. 新增 `-url-only` 与五根独立 URL 门禁，页面字段另行关闭词库对账后执行。原有 16 条词条占位符漂移仍单独列账，没有提高台账阈值。

## 验收证据

以下命令均在当前工作树执行，退出码为 0。日志是本次本机证据，位于 /tmp，非永久产物。

| 验证 | 命令或证据 |
|---|---|
| 编译 | `go build ./...`，`/tmp/jet-closeout-build-final.log` |
| 相关包集中回归 | `go test ./cmd/jetcheck ./pkg/view/... ./pkg/builder/... ./internal/builder/... -count=1`：101 个包通过，5 个包无测试，0 个失败标记；`/tmp/jet-closeout-tests-final.log` |
| 实际页面渲染 | `go test ./public/test/viewtest -run 'TestAdmin|TestShared|Test.*Render|Test.*Success' -count=1`，`/tmp/jet-closeout-viewtest.log` |
| 分层定向用例 | `go test ./pkg/view/jet ./cmd/jetcheck ./public/test/architecture -run 'TestSafeURL|TestURLAttributes|TestRunBlocksUnsafeURL|TestReportPageFields|TestTemplatesDoNotComputeMoney|TestTemplatesDoNotAccumulate|TestNoHTMLLiteralsInBackend' -count=1` |
| Jet 门禁 | `bash scripts/check-jetcheck.sh`，`/tmp/jet-closeout-gate-final.log` |
| 写属性门禁 | `bash scripts/check-write-attributes.sh`：487 模板通过，`/tmp/jet-closeout-attributes.log` |
| HTMX 门禁 | `bash scripts/check-htmx-api.sh`：487 模板、96 JS、1 文档通过，`/tmp/jet-closeout-htmx.log` |
| 补丁空白 | `git diff --check` |
| 图谱同步 | `code-review-graph update` exit 0；status 的 Last updated 为 2026-12-05T23:09:39 |

页面字段最新输出（`/tmp/jet-closeout-fields-v2.log`）：323 个渲染调用点，218 个模板映射，4133 处字段参与校验，5 处 any 字段未校验，0 个模板解析失败，0 条字段告警；应用根共 333 个模板通过。该统计是静态检查覆盖口径，不等于全部运行时路径。

## 自审发现与处置

- 安全链吞掉真实下标错误：删除吞错分支，并用先红后绿的五类测试锁定。
- 条件语句紧贴属性名造成 URL 漏检：控制节点改用等长空白遮蔽，补回归。
- URL 改成嵌套函数后字段检查数从早期 2847 降到 2750：复现函数实参零校验，补 AST 表达式遍历与回归后达到 4133 处，未将覆盖下降宣称为通过。
- button 模板把 unsafe 当作 safeURL 的普通嵌套函数：媒体 URL 删除该 unsafe 调用，SVG 内容出口保留原语义；组件回归通过。
- 裸引擎测试夹具缺 safeURL 注册：改走生产装配，修正非空模板扩展名选项，相关组件回归通过。

## 仍保留的覆盖边界

- 60 个渲染调用点的模板名非常量或文件归属尚未解析；两份模板存在多 DTO 类型冲突，三份模板另有 map/接口出口；这些未被伪装成完整校验。
- 5 处 any 字段来自 `internal/templates/admin/ai/mcp.html` 的 Name、Description、Permission、Code、Label，保持显式未校验。
- 16 条已有词条占位符漂移未在本批修改，URL 和字段硬门禁与它们隔离。
- 独立 review 工具调用返回 `Error: subagents.list is not a function`，未产出独立评审结果。本批验收依赖自审、回归用例与上述实测，不声称独立评审通过。
- 本批未跑全仓测试、全量 PG feature 或浏览器端全站点击回归；这里的验收仅覆盖所列范围。
- 工作树内用户并发 l10n 业务、接线、词库与静态资源改动原样保留；`internal/templates/admin/l10n/translations.html` 仅 URL 行属于本批。当前未暂存、未提交，避免混入并发成果。
