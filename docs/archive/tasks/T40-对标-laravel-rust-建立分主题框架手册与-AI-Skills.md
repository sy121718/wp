# T40 · 对标 `laravel/rust` 建立分主题框架手册与仓库 `.agents/skills`

## 背景

`go_wp` 已完成模块单一 `Deps` 装配（T36）、`sys_i18n` 分片（T28）、引擎与业务单向解耦（T25）、后台 UI 部件库收官（T37）与基础设施泛型底座收敛（T39），相关规范已写入 [AGENTS.md](../../../AGENTS.md)。

但目前二开开发者与新会话 AI 仍需要通读 230+ 行的 `AGENTS.md` 并翻找分散的源码才能写出合规的模块与页面。对标 `laravel/rust` 的工程做法（`docs/*.md` 分主题框架手册 + `.agents/skills/*/SKILL.md` 情景化技能包），本任务为 `go_wp` 补齐按主题切分的落地参考文档与项目级 AI 技能库。

---

## 核心原则（严禁违背）

1. **[AGENTS.md](../../../AGENTS.md) 是全仓唯一规则源**：架构判据、层边界与红线**只引用、不复制、不派生第二份判据**；手册与 Skill 只写「怎么正确用、真实签名与最小可复制示例、该跑什么验收命令」。
2. **100% 对齐真实源码**：每个示例里的包路径、函数签名、结构体字段、HTML/Jet 短标签名必须核对当前仓库源码（如 [pkg/view/write_action.go](../../pkg/view/write_action.go)、[pkg/pagination/pagination.go](../../pkg/pagination/pagination.go)、[pkg/rls/rls.go](../../pkg/rls/rls.go)、[pkg/database/tx.go](../../pkg/database/tx.go)、[docs/ui-components.md](../../ui-components.md)），禁止凭记忆编造签名。
3. **不触发 `TestNoDanglingDocsPointers`**：任务书和文档中不写不存在的占位文件路径；文档之间互链只在目标文件已创建之后添加。

---

## 实施步骤（建议分 2 个独立提交）

### 批 1：分主题框架开发手册（`docs/guide/` 目录）
在 `docs/guide/` 子目录下按核心开发主题编写 7 份高密度参考文档（每份控制在 120–250 行，重代码模板、轻空话）：

1. **`README.md`（目录导读）**：说明适用角色，索引下列 6 份主题手册以及现有的 [docs/ui-components.md](../../ui-components.md)、[docs/quickstart.md](../../quickstart.md)、[docs/framework-contracts.md](../../framework-contracts.md)。
2. **`modules.md`（模块结构与契约装配）**：
   - `internal/module/<mod>/` 各目录边界、`contract` 使用 `type Xxx = dto.Xxx` 类型别名、单一 `<Mod>Deps` 结构体与 `New`/`Link`/`Setup`/`Tasks`、`internal/routers` 接线、5k–20k 行黄金粒度与新建独立重域（如 `payment`/`shipping`）的单向依赖约定。
3. **`database.md`（Schema、RLS、泛型事务与分页）**：
   - `public/schema/tables/<tbl>.sql` 分段写法、`public/schema/tables/sys_i18n/<mod>.sql` 模块词条分片、`model` 无列型 tag、GORM 链式查询规范；
   - `rls.InProjectScope` / `InProjectScopeTx[R]`、`database.WithTx[R]`（命名必须以 `Tx` 结尾）；
   - `pagination.ClampPage`/`Slice` 与 `pagination.Result[T]`（自动满足 `view.PageList`）。
4. **`http-and-writes.md`（请求绑定、泛型写骨架与响应协议）**：
   - `pkg/binding` 三大显式入口（`ParseForm`/`ParseJSON`/`ParseQuery`）与 `FormMultipart`；
   - `pkg/view.OnScene(scene)` Go 1.27 泛型方法全家桶（`WithBindError`、`BindForm`/`BindJSON`、`RunForm`/`RunJSON`/`ConvertAndRunForm`、`ValidatePresence`/`Validate` 执行顺序、`failBinding` 保留业务校验事实规则）；
   - 成功/失败出口（`pageview.RenderPage`/`RenderFragment`/`Success`/`SuccessMessage`/`FailScene`）、`cmd/write-contracts` 静态对账。
5. **`auth-and-site-face.md`（后台鉴权、访客面与静态访问守卫）**：
   - 后台 Casbin `(路径, 方法)` 数据库策略 + `sys_permission`/`sys_casbin_rule` + `scripts/check-permission-gaps.sh`；
   - 前台 `/api/site/**` 访客会话/CSRF/限流隔离（区别于后台管理员会话）；
   - 工作台 `AccessGuard`（公开 / 密码 / 登录可见）与 `guard.json` 机制。
6. **`builder-and-publishing.md`（可视化组件、静态发布与动态字段）**：
   - `core.AtomSpec[P]` 组件规范、`./cmd/make-component` 与 `go generate` / `go run ./cmd/assetbuild`、`Node.Bindings` 节点动态字段、两路径共享静态发布管线与不变量 1/4/5。
7. **`testing-and-gates.md`（测试分层与常用架构门禁排错）**：
   - 模块内无库 unit 测试 vs `public/test/<mod>/feature`（`support.NewMigratedPGTestDB`）；
   - 常用定范围验收命令与高频门禁（DTO 命名、Controller 语句数、写属性、i18n key、裸 SQL、事务边界）报错定位指南。

同步在 [docs/quickstart.md](../../quickstart.md) 与 [README.md](../../../README.md) 挂上 `docs/guide/` 入口指针（仅在批 1 文件均落盘后添加）。

### 批 2：仓库专属 AI 技能包（`.agents/skills/`）
在仓库根目录新建 `.agents/skills/`（同时检查根目录 `.gitignore` 确保不忽略 `.agents/`），对标 `laravel/rust` 产出 7 个面向高频任务的紧凑型 `SKILL.md`（每个带 YAML `name` + `description` frontmatter，正文 60–140 行，含「何时触发 / 操作清单 / 必查参考文档 / 验收命令」）：

1. `writing-gowp-modules/SKILL.md`：新增或扩展业务模块（目录、单向 `contract` 别名、`Deps` 接线、`sys_i18n` 分片）。
2. `database-and-rls/SKILL.md`：建表改表、`rls.InProjectScopeTx` / `database.WithTx`、事务边界与 `pagination.Result[T]`。
3. `binding-and-write-actions/SKILL.md`：`pkg/binding` 与 `pkg/view.OnScene` Go 1.27 泛型写端点、DTO 校验与 `write-contracts` 对账。
4. `admin-ui-jet-htmx/SKILL.md`：使用 `list_shell` / `form_shell` / `form_field` / `drawer_shell` / `createdLink` 等后台标准部件与 HTMX 4 属性。
5. `builder-components/SKILL.md`：`./cmd/make-component`、组件 Props/Jet/CSS、`assetbuild` 与几何/动效/契约规范。
6. `auth-and-site-face/SKILL.md`：后台接口权限 SQL 补齐与 `/api/site/**` 访客端点开发规范。
7. `testing-and-arch-gates/SKILL.md`：编写轻量单测 / PG feature 测试及排查 `public/test/architecture` 与 `scripts/check-*.sh` 门禁失败。

---

## 验收基准

```bash
# 1. 文档死指针检查（必须全绿）
go test -v ./public/test/architecture -run "TestNoDanglingDocsPointers|TestDocs"

# 2. 检查所有引用的源码路径、符号存在性及 .agents/skills/*/SKILL.md 的 YAML frontmatter
python3 - <<'PY'
import glob, os, re
skills = sorted(glob.glob(".agents/skills/*/SKILL.md"))
assert len(skills) == 7, f"expected 7 skills, got {len(skills)}"
for s in skills:
    txt = open(s).read()
    assert re.match(r"^---\nname:\s+\S+\ndescription:\s+.+\n---", txt, re.M), f"bad frontmatter: {s}"
print("OK skills:", len(skills))
PY
```

## 约束与注意事项

- 严禁触碰仓库内其他未提交的工作区文件；严禁使用 `git add -A` / `git add .`，必须逐个文件路径显式 `git add`。
- 所有回复、注释、文档与提交信息一律使用简体中文（代码标识符、命令与上游术语保留原文）。
- 不得修改现有 `.claude/` 目录内容（只增补 `.agents/skills/` 与 `docs/guide/`）。
