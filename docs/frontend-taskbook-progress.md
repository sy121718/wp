# 前端任务书执行进度

本文件由 [frontend-taskbook.md](frontend-taskbook.md) 第 6 章「自动化执行协议」在执行期写入，
每批追加：批次 / commit hash / 验收结果 / 遗留问题。

---

## 基线

- 开始时间：2026-11-18T04:32:29+08:00
- 基线 commit：c234c69490c30cbcf02ca6affdaa5a5dec3c98ce1
- 分支：ai/artex-fusion-20261116-1041（**非 main**）
- 前置说明：任务书 6.1 要求在 main 上实施。当前工作区分支领先 main 46 个提交，且用户本次明确要求执行全部任务；未自动切分支、merge 或搬移工作区，实施留在当前分支。该分支前置条件如实记录为偏差。
- 开始前 `git status --short`：`docs/frontend-audit.md`、`docs/frontend-taskbook.md`、`docs/frontend-unification.md` 三个既有文档修改，属用户原有改动，本批未暂存。
- 开始前 `go build ./...`：通过。

## 批次记录

### 批 1：T1 + T2 + T3

- commit：`cea3da75b42755a6963532ae5a7ce0395eacefc6`
- 状态：完成。

#### 改动

- `pkg/builder/core/defaults.go`：`MergePropsDefaults`、`ApplyNodeDefaults`、`NodeWithDefaults`、`ApplyNodeDefaultsDeep`、`CloneNodesWithDefaults`；缺键补齐、嵌套递归、显式 null/空串/0/false/数组保留；非法 JSON 与非对象载荷报错；旧字段名先归一再补默认值。
- `pkg/builder/clone.go`：`ClonePageWithDefaults`，深复制 settings 与节点树，nil 页面返回 nil。
- `pkg/builder/builder.go`：`ValidatePage` / `ValidatePageTolerant` 只校验规范化副本；`Compile` 只克隆一次并在副本上校验、渲染、取 settings/SEO；预览模式提前注入 `.sky-render-failed` CSS。
- `pkg/builder/jetview.go`：`NodeViewOf` 入口统一走 `NodeWithDefaults`；引用块与菜单面板展开后补默认值；统一绑定 `OnRenderFailure`；根渲染改走 `_nodewrap`。
- 六个组件：accordion / marquee / tabs 子节点为空改 incomplete，配置与数量校验前置；globalref 未选块 incomplete、格式与长度保持普通错误；layoutSlot 拆空槽位 / 未知槽位 / 合法槽位缺块；heading 非法 binding / 装饰 / 字重 / 样式先于缺内容。
- `internal/templates/components/_nodewrap.jet`、`_node_render_failure.jet`：统一 try/catch 包装与安全占位（节点 ID、类、`data-sky-render-failed` 标记），不含内部错误原文。
- 全部组件递归 include（7 个内置组件 + cardstack）改经 `_nodewrap`；`nodeViewFromCore` 保留占位文本字段。
- 测试：`defaults_test.go`、`frontend_defaults_test.go`、`render_isolation_test.go`、`component_wrapper_test.go`、`layoutslot_test.go`；更新 Jet golden 与富媒体测试夹具（显式声明 richtext）。
- 卡片/信息框旧字段归一新增 `LegacyKeys()`，避免默认值先占键导致旧文档显式值被忽略。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go test ./pkg/builder/core/ -run 'TestMergeDefaults\|TestNodeDefaults' -v` | 通过 |
| `go test ./pkg/builder/ -run 'TestValidateDoesNotMutatePage\|TestCompileDoesNotMutatePage\|TestDefaultsIsolation\|TestReferencedNodeDefaults\|TestClearedFieldMatrix' -v` | 通过 |
| `go test ./pkg/builder/ -run 'TestEmptyPropsMatrix\|TestClearedFieldMatrix\|TestIncompleteInvalidPrecedence' -v` | 通过；矩阵实测 46 类型 = 通过 40 / 普通错误 0 / incomplete 6（accordion globalref layoutSlot marquee slider tabs） |
| `go test ./pkg/builder/components/layoutslot/ -v` | 通过 |
| `go test ./pkg/builder/ -run 'TestRenderIsolation\|TestComponentRegistryComplete\|TestComponentAssetsConsistent' -v` | 通过 |
| `go test ./internal/templates/ -run 'TestComponentWrapper\|TestJetRenderFailureDoesNotCommitPartialSuccess' -v` | 通过（开发 + 嵌入 Set） |
| `bash scripts/check-no-internal-error-leak.sh` | 通过 |
| `go build ./...` | 通过 |
| `go test ./pkg/builder/ ./pkg/builder/core/ ./pkg/builder/components/... ./internal/builder/extensions/... ./internal/pipeline/ ./internal/templates/` | 通过 |

#### 遗留问题

- 分支偏差：实施未在 main 上（原因见基线）。
- Jet golden 因默认值与 `.sky-render-failed` 规则按预期变化后重新生成；差异仅见卡片/信息框默认文案与图片/图集默认尺寸，属 T1 预期行为。
- 富媒体测试夹具显式补 `mode=richtext`；此前依赖零值语义，服务端默认值生效后该依赖不再成立。
