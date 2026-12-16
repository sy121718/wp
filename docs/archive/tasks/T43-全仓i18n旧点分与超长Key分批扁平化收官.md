# T43：全仓 i18n 旧点分与超长 Key 分批扁平化收官

- **状态**：已完成（2026-12-04）。B0–B5 已收清，旧词条台账剩余 0 条。
- **B5 实际收口**：改短 1 个种子键，退役 1 个无消费键，收敛 68 个错误或消息常量，其中 61 个对外键补齐中英双语种子。公共模板、枚举和 SQL 种子执行扁平短键门禁，脚本已退役旧点分基线。
- **优先级**：P1
- **前置依赖**：建议先完成 **T41**（先消除 `themeStructTitle` 与门禁噪音），再按本任务书 `B0 → B1 → B2 → B3 → B4 → B5` 顺序逐批交付；每批独立验收并单独提交，禁止跨批混提。
- **全仓盘点基线文件**：[data/i18n-nonflat-inventory.tsv](data/i18n-nonflat-inventory.tsv)

## 一、全仓扫描真实数据（2026-12-02 实测）

`public/schema/tables/sys_i18n/*.sql`（34 个分片）当前共有 **7,790** 个去重 key，加上模板里未入库的 8 个非合规引用，待清理全量合计 **5,585 条**（另有 **2,213** 个已合规扁平短 key 保持不动）：

| 类别 | 数量 | 说明 |
|---|---|---|
| 点分旧 key（`admin.xxx.yyy` 等） | **5,300** | 主要遗留形态 |
| 超长纯字母数字（>15 字符，如 `ErrInvalidProjectID`） | **268** | 虽无点分，但超过 15 字符上限 |
| 含 `_` 或 `-`（如 `msg_save_success`） | **16** | `common.sql` 等遗留 |
| 其他非合规格式 | **1** | — |
| **合计待收敛** | **5,585** | 全部记录在 `data/i18n-nonflat-inventory.tsv` |

### 批次切分与数量分布

| 批次 | 范围 | 条目数 | 核心目标 |
|---|---|---|---|
| **B0** | `prod_refs == 0 && test_refs == 0` 疑似退役孤儿 | **1,813** | 核对动态拼接清单后确认退役、删 SQL 孤儿行 |
| **B1** | 公共与底座（`common.sql` / `admin.sql` / `sysconfig.sql` / `i18n.sql` / `pkg/enums` / `workbench.sql` 等） | **847** | 公共提示、错误码、后台基座全面扁平化 |
| **B2** | 电商主链（`order` / `product` / `inventory` / `purchase` / `cart` / `membership`） | **1,042** | 电商 6 大核心模块前后端统一短 key |
| **B3** | 站点引擎与内容（`page` / `content` / `block` / `navigation` / `contenttemplate` / `media` / `project` / `builder` / `artifact` / `blueprint` / `publication` / `build`） | **869** | 引擎与建站域统一短 key（含 8 个未入库模板 key） |
| **B4** | 独立业务套件（`mail` / `ai` / `user` / `seo` / `analytics` / `comment` / `masterdata` / `webhook` / `knowledge` / `skill`） | **1,014** | 外围套件统一短 key |
| **B5** | 门禁终态升级与旧基线归零 | — | 删除点分放行规则、`text_domain_test.go` 点分允许与旧基线 |

---

## 二、铁律（每批均须严格遵守，违规即返工）

1. **新 Key 唯一合法格式**（遵循根目录 `AGENTS.md`）：
   - 正则：`^[A-Za-z][A-Za-z0-9]{0,14}$`（仅 ASCII 字母数字、首字符字母、**总长度 1–15**）。
   - **禁止** `.`、`_`、`-` 或动态前缀拼接（如 `t("step" + x)`）。
   - 用完整词或清晰可读短 camelCase 表达完整语义，**严禁**随机编号/哈希（如 `k9x2a`）。模块前缀建议 2–4 字母：
     - 公共：`ui*` / `cm*` / `sys*`（例：`uiSaveOk`、`sysBadParam`）
     - **业务错误与消息事实（关键防坑红线！）**：`pkg/facing/fact.go:11` 的 `IsBusinessKey` 对未包 `facing.New` 的裸字符串只识别 `^(Err|Msg)[A-Z][A-Za-z0-9]*$`！因此所有业务错误 key **必须以 `Err` + 大写字母开头**（总长 ≤15，如 `ErrOrdNone`、`ErrPrdBad`），业务消息 key **必须以 `Msg` + 大写字母开头**（总长 ≤15，如 `MsgOrdSaved`），**严禁**改成小写 `eOrdNone` 前缀！（Go 常量标识符名本身不受 15 字符限制，如 `const ErrOrderNotFound = "ErrOrdNone"`）
     - 模板界面 key：`adm*` / `ai*` / `ord*` / `prd*` / `inv*` / `pur*` / `mbr*` / `crt*` / `pg*` / `art*` / `blk*` / `nav*` / `tpl*` / `med*` / `prj*` / `bld*` / `ml*` / `usr*` / `md*` / `cmt*` / `wh*` / `seo*` / `ana*` / `kb*` / `skl*`
2. **禁止误改非词条标识符**：
   - `admin.products.create` 这类 **Casbin 权限码 / 按钮权限 key**（`Buttons[...]`、`sys_permission`、`sys_casbin_rule`）**不是词条**，严禁改动！
   - `order.paid`、`product.updated`、`content.published` 这类 **webhook 事件名**、**SEO 算法检查项**、**内容字段路径**、**JS `data-write-handler` / `registerResultHandler` 处理器名** **不是词条**，严禁改动！
   - 若某模块 `enums` 中同时混放事件名和词条 key，只改 `facing.New(...)` / `facing.WithStatus(...)` / `SuccessMessage` / `FailMessage` / `enums.Err(...)` 真正使用的词条 key。
3. **译文、占位参数与主键唯一性**：
   - `sys_i18n/*.sql` 内每个新 key **必须同时保留 `zh-CN` 与 `en-US`（及该 key 原有的任何额外语言）**，保留原译文与 `{name}` 占位符，**禁止**丢失译文或改坏占位参数。
   - **禁止**把两个不同语义的原 key 合并成一个新 key 导致译文冲突；**禁止**在 SQL 中出现重复 `(item_key, lang)` 主键冲突。
4. **必须保留完整词条一致性**：
   - 改 SQL 的同时，必须全局替换 Go（`enums` / `inbound` / `service` / `dto`）、Jet 模板（`.html` / `.jet`）、测试（`*_test.go` / `public/test/**`）里的全部出现点，**不允许出现「只改 SQL 没改代码」或「只改代码没改 SQL」**。

---

## 三、分批执行规程

### 批 B0：核对并清理退役孤儿 Key（1,813 条，先删死肉）

1. 运行 `bash scripts/check-i18n-keys-seeded.sh || true`，读取 `/tmp/i18n-keys-missing.txt.unresolved`（静态扫不出的动态取词白名单）。
2. 从 `data/i18n-nonflat-inventory.tsv` 提取 `batch == B0-orphan` 的全部 key：
   - 逐个确认它们是否在 Go 字符串拼接前缀、模板动态映射（`unresolved` 清单）、JS 构建字典或旧文档测试中真实使用；
   - **确认被动态使用的**：不得删除，将它们的 `batch` 就地改为所属业务批次（B1–B4），留待对应批次替换；
   - **确认全仓已无任何消费方（死文案）的**：从对应 `public/schema/tables/sys_i18n/*.sql` 中直接删除这些整条 `INSERT` 行（同步清理旧逗号/分号格式），并在 `data/i18n-nonflat-inventory.tsv` 标明已删除或重刷 TSV。
3. 验收：
   - `go test -v ./public/schema/...`
   - `bash scripts/check-i18n-keys-seeded.sh` 不新增任何缺失报错
   - `go test ./internal/... ./pkg/...` 与未退化（同当前基线对比）。
4. 提交：`chore(i18n): B0 清理全仓已退役的孤儿词条行`

### 批 B1 – B4：业务域迁移（严格按 `B1 → B2 → B3 → B4` 依次执行，每次只做一批）

对当前批次（例如 `B1-core`），**机械执行以下 5 步**：

1. **导出当前批次待替换清单**：
   从 `data/i18n-nonflat-inventory.tsv` 过滤出当前批次的全部 `key`，结合对应 `sys_i18n/<shard>.sql` 中的 `zh-CN` / `en-US` 中文/英文原文，在内存或临时脚本中生成确定性的 1 对 1 映射表 `oldKey -> newFlatKey`（必须校验：全部 `newFlatKey` 满足 `^[A-Za-z][A-Za-z0-9]{0,14}$`，且与全库已有全部 7,790 个 key **零冲突、零重复**）。
2. **定位真实引用点（严格排除非词条）**：
   搜索每个 `oldKey` 在全仓 `.go` / `.html` / `.jet` / `.ts` / `.js` / `*_test.go` / `public/test/**` 的全部出现位置，人工/脚本逐条核对上下文属于词条消费（`t(`、`tf(`、`tn(`、`enums` 错误/消息常量、`facing.*`、`SuccessMessage`/`FailMessage`、`LabelPair`、单元测试断言），排除权限码、webhook 事件名与 `data-write-handler`。
3. **原子落盘替换**：
   - 更新对应 Go / Jet / TS / 测试文件中的所有 `oldKey` 引用为 `newFlatKey`（注意 Go `enums` 中保持常量标识符语义不变，只改字符串值）；
   - 更新对应 `public/schema/tables/sys_i18n/<shard>.sql` 中对应的 `'oldKey'` 为 `'newFlatKey'`。
4. **静态 & 真实编译测试验收**：
   - `grep` 确认当前批次原 `oldKey` 在词条消费者与 SQL 中剩余 **0** 处；
   - 运行 Python 校验当前分片 SQL 中所有新 key 均满足 `^[A-Za-z][A-Za-z0-9]{0,14}$`、无 `(item_key, lang)` 重复、且成对具备 `zh-CN` 与 `en-US`；
   - 运行：`go build ./... && go test ./public/schema/... && bash scripts/check-i18n-keys-seeded.sh`（若其它未整改前置红灯尚存，需确认本批涉及文件 0 报错）及该批涉及模块的 `go test`。
5. **独立提交**：
   - `refactor(i18n): B1 核心公共词条扁平短 key 收敛`
   - `refactor(i18n): B2 电商主链词条扁平短 key 收敛`
   - `refactor(i18n): B3 站点引擎与内容词条扁平短 key 收敛`
   - `refactor(i18n): B4 独立套件词条扁平短 key 收敛`

### 批 B5：门禁终态收口与旧点分规则退役

**前置条件**：`B0–B4` 全部提交后，`public/schema/tables/sys_i18n/*.sql` 与全仓模板/Go 词条消费者中点分/超长 key 已清零（0 条）。

1. **`public/test/architecture/text_domain_test.go`**：
   - 将 `uiKeyAllowed(key)` 收窄为只认 `flatUIKey.MatchString(key)`（删除 `uiKeyPrefixes` 与 `Msg` 特判分支）。
   - 同时检查是否新增 AST/正则测试强制要求 `internal/module/*/enums/` 与 `pkg/enums/` 中的全部 `Err*`/`Msg*` 字符串值满足 `^[A-Za-z][A-Za-z0-9]{0,14}$`。
2. **`scripts/check-i18n-keys-seeded.sh` & `scripts/i18n-keys-seeded-baseline.txt`**：
   - 清空并退役点分旧基线 `scripts/i18n-keys-seeded-baseline.txt`，关闭/报错任何残余点分词条；
   - 更新 `scripts/test-i18n-keys-seeded.py` 对应测试，保证非 `^[A-Za-z][A-Za-z0-9]{0,14}$` 词条直接硬失败。
3. **验证与提交**：
   - 全量校验：`go test -v ./public/test/architecture -run "TestTemplateTranslateKeysStayInUIDomain" && python3 scripts/test-i18n-keys-seeded.py && bash scripts/check-i18n-keys-seeded.sh && go test ./public/schema/...`
   - 更新 [data/i18n-nonflat-inventory.tsv](data/i18n-nonflat-inventory.tsv)（或确认全仓剩余 0 条）并标注 T43 已完成。
   - 提交：`feat(i18n): B5 全仓词条扁平短 key 收官并关闭旧点分放行规则`

---

## 四、纯执行提示词模板（直接复制派发给执行 AI）

> 以下内容为派工提示词，每次派发**只填一个批次**（先 `B0`，再依次 `B1`、`B2`、`B3`、`B4`、`B5`）：

```text
严格按任务书 docs/archive/tasks/T43-全仓i18n旧点分与超长Key分批扁平化收官.md 执行本轮任务：仅完成【批 B0】（按批替换这里：B0 / B1 / B2 / B3 / B4 / B5）。
执行纪律：
1. 禁止自行重新规划、发散重构或提出替代方案，逐条对照任务书第二步「铁律」与第三步本批次操作步骤执行。
2. 遇到确实无法判断是否为动态调用/权限码/事件名的歧义条目，立即停止并列出清单向我汇报，不准擅自猜测或批量硬改。
3. 严禁使用 git add -A；严格先跑完本批次清单内的全部验证命令并确认全绿，再只暂存本批次修改的文件提交一次。
4. 完成后只汇报：本批处理条数、修改文件数、验证命令实跑输出、提交 SHA。
```
