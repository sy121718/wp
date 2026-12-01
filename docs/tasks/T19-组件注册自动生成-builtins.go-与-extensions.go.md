# T19 · 组件注册自动生成（builtins.go 与 extensions.go）

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批2
- **前置依赖**：无
- **并行性**：可并行

## 背景与证据

`core.Types()` 注册了 **86** 个类型，来自**两处**：
- `pkg/builder/components/*`：73 个目录，注册靠 `pkg/builder/components/builtins.go` 里手写的 `_ import`。
- `internal/builder/extensions/*`：13 个业务型组件（product、addtocart、articlelist、orderlist、productlist、nav、cardstack、productselector、checkoutform、productcard、carticon、searchresults、userforms），走 `internal/builder/extensions/extensions.go`。

新增一个组件**必须**手改 `builtins.go`（或 `extensions.go`）。漏了 → 组件不会注册，且编译不报错。
（`catalog.ts` 的 `paletteTypeOrder` **不是必须改**：未列出的类型按字典序追加，现在 86 个类型里有 20 个不在这个数组里。）

## 做什么

1. 用 `//go:generate` 写一个生成器（建议 `cmd/gen-components`，纯 Go，只读目录），扫描 `pkg/builder/components/*/` 与 `internal/builder/extensions/*/`，生成 `builtins.go`、`extensions.go`（含 `// Code generated ... DO NOT EDIT.` 头）。
   目录白名单规则：目录下有 `init()` 调用 `core.Register(` 的包才算组件。
2. 生成物保持**确定性**（按目录名排序，同输入同字节）。
3. 加一条架构测试：生成器输出与仓库里的文件一致（防止有人手改或漏跑）。
4. 在 `scripts/check-all.sh` 的 PLAIN 组加一项 `check-components-generated.sh`。
5. （可选，P3）给 `Palette()` 增加 `Order` 字段，`catalog.ts` 的顺序改为由它生成；但这不是本任务必须。

## 涉及文件

- `cmd/gen-components/`（新增）、`pkg/builder/components/builtins.go`、`internal/builder/extensions/extensions.go`
- `public/test/architecture/*`、`scripts/check-all.sh`、`scripts/check-components-generated.sh`（新增）

## 验收（全部满足才算完成）

- 新建一个空组件目录（只含最小 `Register`），运行 `go generate ./...` 后 `builtins.go` 自动出现它，**无需手改任何其它共享文件**，`core.Types()` 数量 +1。
- 删掉该目录再生成，恢复原状。
- `go test ./pkg/builder/... ./internal/builder/... ./public/test/architecture/...` 通过。

## 注意

- 注意 `core.Types()` 数量断言（见 T20）要先去掉，否则新增组件仍会被它挡住。

---
通用要求见 [README.md](README.md)。
