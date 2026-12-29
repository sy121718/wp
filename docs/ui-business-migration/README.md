# go_wp 后台业务模板迁移与集成验收

## 335 份脚本调用链复核

后续的[画布动效复核](../guide/builder-motion-components.md)已将按钮磁吸合入公共指针效果，移除 `button/enhance.ts` 及其独立注册。以下清单保留当时的文件和判断，当前组件范围见动效复核表。

[交互脚本调用链](交互脚本调用链.tsv)逐项记录 `ecbd5ed3d` 的 335 份 TS，包含声明、生成数据、共享控件和业务入口。以该清单计，本轮改动 23 份，退役 3 份，保留 332 份，TS 源码净减 799 行。下方 340 份清单是上轮起点。

- 后台权限树和调拨复用原生折叠，移除 `toggle_target.ts`。删除无挂载点的 `customer_pick.ts`、`navigation-preview.ts` 及关联监听。搜索、权限禁用、动态增行和未提交输入仍需保留浏览器状态。
- 画布复用原生控件，一份预览表单按四种宿主渲染。写入门禁直接读取四份真实输出。选区、拖放、撤销和跨框消息仍由编辑器维护。
- 访客立即购买与加购共享提交路径，跳转地址在写入前验证。快览按实际入口加载，规格切换直接显示服务交付的有效划线价。动态目录仍需管理同页多实例与历史记录。已发布页面包含构建时的组件代码，升级后需重新发布受影响页面。
- 后台默认写表单和显式交换共用一套检查。默认目标和交换方式可同时省略，非默认组合仍应完整声明。访客与独立提交按钮保留各自协议。

验证列按最直接的证据记录。浏览器场景覆盖代表性操作，主包执行命中包含初始化。源码与装配复核、类型检查和 Node 行为测试均不能证明每个分支已在浏览器操作。模拟接口用于隔离请求、失败与跳转行为，不代表线上支付或第三方服务联调。

### 本轮验收

整仓测试覆盖 646 个包，17,468 个测试及子测试通过，91 个按环境或场景跳过。跳过项中的 42 个画布浏览器用例及另外 13 个专项已按独立开关全部跑通，覆盖工作台输入与主题保存、表单、商品、优惠券和购物车等路径。含数据库的 38 项门禁通过，覆盖 95 份控件测试文件、565 个用例。写入检查核对 720 个提交入口与 654 条契约。

组件浏览器巡检在 375、768、1440 像素下覆盖 98 类组件、582 份预览与发布样本，以及 22 类实际交互。购物车状态和购买选项使用 HTML 片段，访客会话带主体字段。巡检同时检查重试入口及加购、结账、登录是否就绪，避免把未就绪的控件作为正常首屏。

对比度自动复核项从 36 降至 18，涉及半透明卡片、抖色背景、评论按钮和轮播链接。375 像素截图已抽查，其余视口的合成效果仍需人工核验。卡片堆叠与跑马灯的 12 条布局提示来自单行子内容和移动轨道，窄屏样本能看到正文。未放宽测量规则。

## 上轮原生 HTML 迁移

[当前模板](当前模板.tsv)共 493 份，其中应用后台 442 份、共享后台 41 份、工作台 10 份。文章新建与编辑共用署名和日期字段，双权限用例通过具名块传入表单。独立空态改用带状态角色的原生容器，删除旧空态外壳。其余三项退役和保留原因见[逐项审查](../jet-directives.md)。采购退货面板在无数据时仍输出表头，空行使用公共表格计算的跨度。下列历史统计按各轮验收时的版本保留。

本轮把区块预设、检查器原型登记到[新增模板复核](新增模板复核.tsv)。画布文档预览共用一份 POST 表单，保留四种模式的字段差异。流量页签、筛选、菜单、批量操作、商品评分与预览使用[公共控件及 Jet 写表单](../ui-components.md)。网站搜索、浮动菜单和视频复用原生对话框，客服使用原生折叠。动态草稿、撤销、上传、输入法、流式消息和第三方支付仍需浏览器状态。

[脚本逐项复核](交互脚本复核.tsv)记录本轮开始时的 340 份 TS 文件，包含类型声明、生成数据和公共设施。退役 5 个专用入口，保留 335 份。共调整 107 份 HTML，其中应用后台 90 份。113 处默认写表单省去目标和交换属性。独立访客表单、非默认目标和提交按钮的覆盖参数仍按实际协议声明。

本轮验收覆盖 Jet 编译、模板渲染与权限矩阵、商品和折扣的 PostgreSQL 集成测试、四种画布宿主的三种视口、发布组件和共享交互。前端 Node 测试覆盖应用脚本、公共 UI 和画布共 715 项。浏览器测试按场景执行，客服使用模拟接口和事件流。旧统计保留各轮当时的口径。

## 2026-12-29 专项复验

本轮只复验上次的待查项和相关回归。下方 12 月 28 日章节保留当日结果。

### 浏览器原生缩放与系统输入法

当时的模板清单为 490 份。按真实文档输出校正了三个分类。登录、预览提示是独立整页，富文本字段的注释仅演示布局继承，实际是局部块。应用后台 440 份中有 175 份整页、170 份局部或布局、95 份抽屉。

[桌面复验脚本](../../scripts/native-desktop/check.sh)从双权限矩阵导出完整 Jet 文档，逐一核对清单。175 份整页加后台布局和公共错误页，共 177 份，允许与拒绝两种权限各一次。每种窗口宽度均检查 354 份文档。Chrome 在隔离 X11 桌面按原生快捷键缩放到 200%，1500 和 1280 的视口分别变为 750、640 CSS 像素，设备像素比从 1 变成 2，视觉视口比例保持 1。检查页面级横向溢出和本地静态资源，未覆盖全部弹窗与长文案的视觉审阅。

评论列表使用 Fcitx5 拼音和真实浏览器输入事件。在搜索框输入拼音后等待超过防抖时间，组字和 Esc 取消均无请求。重新输入 `zhongguo` 后空格选词，仅一次提交“中国”，回填值一致。按键来自 X11 自动化，浏览器拦截请求并回放本地样本。未验证物理键盘人工输入、手机系统键盘或其他输入法。

安装项目浏览器依赖、Xvfb、D-Bus、xdotool、Fcitx5 及拼音模块后，在仓库根目录执行以下命令。可用 `GOWP_CHROME` 和 `GOWP_PUPPETEER_MODULE` 指定本地程序和模块。

```bash
bash scripts/native-desktop/check.sh
GOWP_DESKTOP_WIDTH=1280 bash scripts/native-desktop/check.sh
```

### 真实会话逐路由撤权

[逐路由撤权明细](逐路由撤权.tsv)对应[应用装配测试](../../internal/routers/admin_revocation_test.go)。独立进程使用迁移库克隆、测试 Redis 和临时发布目录，经真实登录入口取得普通账号及超管会话。在同一会话中修改 Casbin 策略，逐个移除必要权限后重新请求，检查 403 和拒绝原因。登录和登出不适用业务策略，语言和主题另验匿名 401。

528 条受测 HTML 路由中，订单详情按全部订单、待处理和已完成三条替代权限分别验证，共 530 个场景。普通账号撤权 560 次，另对 11 个安全观察入口撤销超管策略，合计 571 次请求均返回 403。利润片段分别撤销利润权限和订单读取权限，避免只检查第一个守卫。

| 撤权前的请求 | 结果 | 覆盖边界 |
|---|---|---|
| 364 个 GET 场景 | 270 次 200，含整页协议 176 次、片段协议 94 次 | 安全观察入口先检查普通账号仍被拒绝，再以超管验证。协议含下载等独立响应 |
| 其余 GET | 85 次 400、3 次 404、3 次 422 | 缺少完整入参或实体，仅验证授权、参数或资源拒绝，未证实这些页面的成功展示 |
| 其余业务分支 | 302、403、409 各一次 | 邮件营销入口转向联系人，仅有已完成订单权限不能看待付款单，待付款单不可改地址 |
| 166 个 POST 入口 | 均验证撤权后拒绝 | 保留真实会话和 CSRF，未执行授权后的批量写入或预览 |

任务事件路由曾将非法 ID 传入 PostgreSQL 并返回 500。任务读取和对话统一校验标准 UUID。非法 ID 返回 400，不泄露 SQLSTATE，合法格式但缺失的任务返回 404。

复验命令为 `GOWP_REQUIRE_PG=1 go test -count=1 -v -run '^TestAdminSessionRouteRevocation$' ./internal/routers`。成功日志按场景列出路由、响应协议、授权后状态和所需策略。POST 的 0 表示未执行正向请求。

### 跳过项与索引

- [跳过项逐条复验](跳过用例复验.tsv)沿用原 92 个顶层用例加 1 个子测试。公网搜索和官方包离线解析已通过，合计 88 个顶层用例及 1 个子测试已通过。公网 ACME、真实模型、付费技能与真实外发邮件仍缺条件。已补验本地草稿确认、异步流水和本地 SMTP 送达，未申请证书、使用外部付费凭据或对外发信。
- [8 组索引计划](索引复验.tsv)涉及 7 棵短索引。在 PostgreSQL 18.6 的隔离克隆中以 32 个工程、每工程 4 个站点造数，分析后逐棵移除短索引，对照执行计划并回滚。共享块按根节点命中和读取次数之和统计，不能折算为耗时降幅。
- 积分批次按账户锁定 4 行时，改用 `loyalty_lots_account(project_id,site_id,user_id)` 后共享块访问从 1,040 次降至 24 次。索引从 1,040 增至 3,272 KiB，站点过期扫描从 1,029 增至 1,032 次。保留全部唯一约束，其余 7 组仍有查询用途。新结构克隆复查为 7 组候选，未升级业务库。
- [索引增量脚本](../../scripts/index-usage-report.sh)区分新建、同名重建、换库、重启和数据库统计重置。旧七列快照和单索引手动重置后需重新采样。隔离库对照不能代替完整业务周期的生产观察。

## 2026-12-28 收尾基线（历史快照）

当时的模板清单逐路径登记 490 份文件。后台应用 440 份，包括整页 174 份、局部与布局 171 份、抽屉 95 份。公共后台部件 42 份，工作台 8 份。前两组共 482 份由 `TestAdminAccessMatrix` 以允许和拒绝两种授权直接渲染。工作台按独立协议用 `check-workbench.sh` 验证。

| 对照范围 | 对账结果 | 证据 |
|---|---|---|
| 原始 356 份应用模板 | 354 条同路径保留，会员的 `components/load_error.html`、`membership_assignments.html` 已退役，另有 86 个新路径 | [原逐文件记录](后台逐文件.tsv)与当前清单的原批次列 |
| 上一轮 473 份逐项审查 | 退役 `internal/templates/admin/partials/report_tab.html`，新增 18 份 | [新增模板复核](新增模板复核.tsv)逐项列出调用方、处置和回归用例 |
| 原 38 项跨页验收 | 原先 9 项通过，另 29 项按原编号逐一关联补充证据 | [跨页复验](跨页复验.tsv)与[原验收记录](验收记录.tsv) |

`TestTemplateMigrationInventory` 对照三个模板目录检查漏登、重复、退役路径和复核记录对应关系。原批次列保留当时的结论，空缺以「—」表示。原有 53 条部分通过路径已纳入当前渲染矩阵。矩阵检查入口和输出，不能据此推断每种账号均已实际登录、撤权并写入。真机输入法、浏览器原生 200% 缩放和逐页视觉检查仍为人工验收范围。

### 本轮处置

- 订阅启用核验站点投放、有效发布和 SKU 绑定。绑定与批量导入共享库存表头和数据列，表单分别提交 `warehouseSku` 与 `skuCodes`。库存组合扣减无需目录时省去相应读取。
- 页面创建限定可见蓝图，税区查询核对工程范围。轨迹导入资格由业务服务计算，模板保留权限与展示分支。保留调拨、订单行操作等按读写权限分别控制的公共块。
- 礼品卡和会员内容补齐功能未开通提示。发信测试共用请求校验，日志写入失败可见。取词、写入字段契约和资产同步更新。
- 筛选仍按表单选用。[手册](../ui-components.md#10-基础选择与自动筛选组件)区分原生链接、自动提交、已选条件摘要和独立搜索防抖。授权扫描识别实际挂载的 `RouteAuthz()`。音频控件使用统一主题令牌及默认值。
- 邮件分页按关键词隔离 41 条样本，避免出厂模板改变末页。旧路径回收在实际停用操作前从另一连接探测行锁，仅接受 PostgreSQL 的 `55P03`。
- 采购详情、生产与新建共用各自页面上保留的白名单筛选。无列表读取权限时隐藏返回和取消链接，新建成功后刷新当前页。`TestPurchaseMultiFilterRoundTrip` 检查重复筛选值、未知参数剔除、顶部与底部的返回地址及成功导航。

### 回归验证

- 启用 `GOWP_REQUIRE_PG=1` 和夹具导出目录后执行 `go test -count=1 -p 7 -timeout 45m ./...`，637 个包中 432 个通过、205 个无测试文件。顶层测试通过 9,254 个，跳过 92 个，失败 0 个。含子测试通过 17,037 项，跳过 93 项。
- [跳过用例复验](跳过用例复验.tsv)记录 86 个顶层用例和 1 个子测试的补跑结果。其余 6 个需要公网 ACME、公开搜索、官方技能包离线样本、真实模型、付费技能或外发邮箱。表单选项指定本机 Chrome 和 Puppeteer 模块后编辑器整包通过。词条浏览器夹具根据路由授权目标校验返回列表，修正后后台功能包在开启浏览器测试时通过。
- `bash scripts/check-all.sh --with-db` 38 组全部通过，含 `go vet`、94 个文件的 569 项控件测试。索引审计报告 8 组同序前缀候选，隔离库缺少业务周期统计，保留现有索引。

- `go build ./...` 通过。带 `uitest` 标签运行 `./public/test/viewtest/templates` 并指定 `GOWP_REVIEW_DUMP_DIR`，349 个顶层测试全部通过，含子测试共 1,417 项。
- PostgreSQL 使用测试库克隆和一次性本地实例。专用 Redis 复验超级管理员会话。发信抽屉使用本地 SMTP，未向外部邮箱投递。
- 清单核对按包名与测试名匹配。默认跳过的用例中，单独运行的测试保持独立统计。预览导出和限时夹具的通过只说明产物生成或启动自检成功。

## 原始集成快照

本节与同目录四张 TSV 反映集成后的状态。后续编号章节保留各次交付时的历史数据，供核对原始证据包。表内源摘要、总行数和扫描特征属于开工快照。

- 356 份后台模板中，129 份已迁移、179 份已合规、48 份专用保留。原批次迁移 127 份，集成阶段补齐文章导入预览和媒体上传。逐文件验证 303 份通过、53 份部分通过。
- 38 项跨页面验收中，9 项通过、29 项部分通过。单个页面的结构检查无法替代全部真实场景验证。D06 仅覆盖特定路由和隔离环境，尚未遍历全部业务模块的实登录、撤权与持久化链路。真机输入法、浏览器原生 200% 缩放和全部页面视觉检查仍未完成。
- `0a5e259f3` 完成目录整理和测试依赖归位，`6221fece7` 修复 MatrixDigits 回调类型检查，`3e849bf97` 统一文章导入徽标。徽标预算保持为零。
- `05d2341d9` 移除专用媒体上传脚本，改用[公共上传队列](../ui-components.md#117-媒体上传队列)。公共模板拥有单个绑定队列的原生输入。业务调用限制在媒体上传页，离线示例使用模拟地址。删除旧脚本的门禁白名单项。浏览器和隔离库分别验证传输与落库，未连接现有业务库。
- `5cbac37a5` 统一邮件访客错误解析。对仅含 Git 已提交文件的导出快照执行资产生成、一致性检查、应用构建、模板和媒体测试，两个浏览器测试文件合计 8 项通过。工作区控件门禁 75 个文件共 406 项通过。

### 定向复验入口

```bash
go test -count=1 ./internal/templates ./public/test/architecture/templates ./public/test/viewtest/templates
go test -count=1 ./public/test/architecture -run 'Test(Media|BadgeMarkup|MsgKeysStayInUIDomain)'
go test -count=1 ./public/test/media/feature ./public/test/mail/feature
GOWP_ORDER_BROWSER=1 go test -count=1 ./public/test/order/feature -run '^Test(WorkbenchAftersaleBrowser|MergedDiscountRulesAndNotifySettingsRoundTrip)$'
go test -count=1 ./public/test/cart/feature -run '^Test(CartRecoveryEmailClaimReleaseAndHeadOfLine|CartRecoveryCouponConditionalAndConcurrency)$'
node --test internal/templates/static/js/media-admin-upload.test.cjs internal/templates/static/js/ui/migration-review-browser.test.cjs pkg/view/ui/assets/js/ui/upload-queue-browser.test.cjs
```

---

## 一、基线、交付 HEAD 与并行现场保护

- **开工 HEAD**：`9b4362a19264c01429a0938139f1881bb58b79c4`（分支 `main`，未推送、未操作业务库）
- **交付业务 HEAD**：`156c7e7f9`（后续仅追加本目录文档提交，业务与文档严格分离）
- **工具版本**：Go `go1.27.5 linux/amd64` · Node `v24.19.0` · Python `3.12.13`
- **终盘点对账**：
  - `后台逐文件.tsv`：`start=356, end=356, added=0, removed=0, changed=127`（与 127 份 `已迁移` 精确 1:1 对齐）
  - `外围边界.tsv`：`start=40, end=40, added=0, removed=0, changed=0`（零后台控件/写入协议泄漏）
- **总代码变更**（`9b4362a19..156c7e7f9`）：`127 files changed, 1083 insertions(+), 1478 deletions(-)`（**净减 395 行**）
- **并行工作区保护核验**：开工前已存在的 237 处未提交修改全部保留未覆盖、未还原、未夹带提交。`git diff --stat 9b4362a19..156c7e7f9 -- <受保护模板/matrixdigits/pkg/view/public/lang>` 为**空**。

受保护并行文件清单（全程只读未写）：
- `internal/templates/admin/content/drawers/article_seo_drawer.html`（Batch 02）
- `internal/templates/admin/content/components/article_import.html`（Batch 02，新增）
- `internal/templates/admin/product/components/product_seo_panel.html`（Batch 03）
- `internal/templates/admin/project/theme_settings.html`（Batch 07）
- `internal/templates/admin/layout.html`、`partials/ai_fab.html`、`partials/seo_*.html`（Batch 10）
- `pkg/builder/components/matrixdigits/enhance.ts` 及并行迁移测试目录

## 二、逐批提交与统计闭合（356 份后台 + 40 份外围）

| 批次 | 模块 | 提交号 | 实改（已迁移） | 已合规 | 专用保留 | 受阻 | 合计 |
|---|---|---|---:|---:|---:|---:|---:|
| 01 | `overview` `analytics` `traffic` | `f42eb4917` | 11 | 14 | 2 | 0 | 27 |
| 02 | `content` `contenttemplate` `comment` | `d5b572abb` | 11 | 8 | 3 | 0 | 22 |
| 03 | `product` | `4a8af6b1e` | 12 | 32 | 6 | 0 | 50 |
| 04 | `inventory` `purchase` | `61cf4bde6` | 23 | 17 | 3 | 0 | 43 |
| 05 | `order` `cart` `payment` `membership` | `43f3478ec` | 14 | 30 | 8 | 0 | 52 |
| 06 | `system` `user` `my` `masterdata` | `43634b0f9` | 23 | 15 | 5 | 0 | 43 |
| 07 | `project` `page` `block` `navigation` `l10n` | `0695c74c5` | 20 | 18 | 1 | 0 | 39 |
| 08 | `ai` `imbot` `knowledge` `livechat` `mail` | `156c7e7f9` | 13 | 37 | 8 | 0 | 58 |
| 09 | `media` | —（零改动） | 0 | 1 | 1 | 1 | 3 |
| 10 | `partials` `_root` | —（零改动） | 0 | 7 | 12 | 0 | 19 |
| **主清单合计** | — | **8 个业务提交** | **127** | **179** | **49** | **1** | **356** |
| 外围边界 | `site` `workbench` `components` `fragments` `testdata` | —（零改动） | — | — | — | — | **40** |

**模板指标变化（`盘点.py` 前后对比）**：
- `x-table` 命中：`99` → **`117`**（+18）
- `x-field` 命中：`106` → **`113`**（+7）
- `x-empty` 命中：`119` → **`122`**（+3）
- `x-action` 命中：`8` → **`9`**（+1）
- `强关联` 命中：`142` → **`139`**（-3）
- **新增 JS 请求与资产影响**：**0**（未修改任何 TS/CSS 源与生成资产，`assetbuild -check` 与 `check-assets-fresh.sh` 通过）。

下列样板和逐文件统计为当时的迁移快照。当前徽标、独立空态、键值列表外层和批量按钮写法见[指令审查](../jet-directives.md)。

## 三、六个代表入口样板结果

| 代表入口 | 结论 | 概要 |
|---|---|---|
| `admin/overview/purchase_overview.html` | 已合规 | 保留 `poov-to` 原生日期 + `sr-only` label，避免影响 `x-date-range` |
| `admin/order/discounts.html` | 已合规 | 完整复用 `x-table`、`x-time-range`、`x-badge`、`x-switch`、`x-action`、金额有效性 |
| `admin/product/product_tags.html` | 已迁移（`4a8af6b1e`） | 合并连续三层 `<div class="stack">` 为单层 |
| `admin/inventory/inventory_warehouses.html` | 已合规 | 外层批量 form 下保留表格外行操作隐藏 form |
| `admin/order/order_new.html` | 已合规 | 保留 `data-order-lines` 并行数组与元字符串金额契约 |
| `admin/system/menus.html` | 已迁移（`43634b0f9`） | 旧 `badge(...)` 与裸 `<span class="badge">` 统一迁为 `<span x-badge tone="...">`（保留 `int` 分支比较） |

## 四、迁移中发现并修复的真实缺陷（7 处）

1. **`traffic/components/top.html`**（B01）：原数据格 `data-label` 写死“查询”，改为按 `.Kind` 一次求 `dimLabel` 共用于 `<th>` 和 `<td data-label>`。
2. **`overview/warehouse_overview.html`**（B01）：补齐工程选择 `select` 的 `x-filter-field sr-only` 可访问标签与 `id="whov-project"`。
3. **`order/components/order_profit.html:10`**（B05）：修复 `money(profitprofitAmount, cur)` 拼写错误为 `money(profit.ProfitAmount, cur)`。
4. **`order/order_pending.html:62-63`**（B05）：修复 `badge(label, tone)` 参数颠倒，改为 `<span x-if="..." x-badge tone="warn">`。
5. **`payment/drawers/transaction_detail.html:23`**（B05）：补齐 `tx.Status` 的 `requires_action` 分支。
6. **`mail/mail.html`**（B08）：移除 `#tpl-account-test-{{a.ID}}` 内重复的 `data-write-status`。
7. **`mail/mail_contacts.html`**（B08）：补齐隐藏删除表单 `contact-del-{{c.ID}}` 缺失的 `{{csrfField()}}`。

另修复多处 `<tr>` 直挂 hidden input（移入首列 `<td>`）、`tone="warning"` → `tone="warn"`、`translation_editor.html` 文本域 `:aria-label`、以及 `theme.html` `#tpl-theme-create` 缺失 `for/id` 关联。

## 五、关键门禁约束与专用保留/受阻原因

- **Jet 指令**：`x-switch` 按字符串比较，分支可直接标在原生元素上，详见[部件手册](../ui-components.md)。
- **徽标迁移**：后续已移除通用 `badge(...)` 和调用次数下限。`TestComponentPropsCallSitesAreExplicit` 检查旧写法是否回流，`TestBadgeToneVocabulary` 检查原生徽标的静态和动态 CSS 类，实际显示由渲染用例覆盖。
- **Batch 09 `media_upload.html`（唯一受阻项，严禁强迁）**：存在 7 项硬缺口需改 Go 后端或 `pkg/view/ui` 才能无损接线（`category_id` 缺失、`defaultTransport` 丢弃 `body.data`、未下发整数 `maxBytes`、并发语义差异、重试语义过宽、`setTransport` 全局单例且无分类选择器插槽、`media_single_source_gate_test.go` 白名单约束）。
- **动态行与专用交互保留**：订单/采购/调拨三套动态行独立保留；`data-tree-table`、`grant_menu_tree.html`、`data-attach-pick`、`data-ai-fab-file`、工作台协议、`livechat`/`mail` 画布编辑器与 `media.html` 双视图均完整保留。
- **外围边界 40 份**：零后台控件、写入协议或 HTMX 泄漏（详情见 `外围边界.tsv` 与证据包 `outer-boundary-summary.md`）。

## 六、终验门禁结果（详见证据包 `logs/final-*.log`）

- `go run ./cmd/assetbuild -check`：**EXIT=0**
- `bash scripts/check-assets-fresh.sh`：**EXIT=0**
- `go run ./cmd/jet-html-data -check`：**EXIT=0**
- `bash scripts/check-jetcheck.sh`：**EXIT=0**
- `bash scripts/check-template-presentation.sh`：**EXIT=0**
- `bash scripts/check-write-attributes.sh`：**EXIT=0**
- `bash scripts/check-write-fields.sh`：**EXIT=0**
- `bash scripts/check-write-combinations.sh`：**EXIT=0**
- `bash scripts/check-i18n-keys-seeded.sh`：**EXIT=0**
- `bash scripts/check-ts-typecheck.sh`：**EXIT=0**
- `bash scripts/check-js-controls.sh`：**EXIT=0**（19 + 55 = 74 个测试文件）
- `go test -count=1 ./pkg/view/... ./cmd/ui-showcase ./cmd/jetcheck ./cmd/jet-html-data ./internal/templates`：**EXIT=0**
- `bash scripts/check-viewtest.sh`：**EXIT=0**（`public/test/viewtest` 0.462s、`public/test/viewtest/templates` 11.408s）
- `go test -count=1 ./public/test/architecture/templates`：**EXIT=0**（1.687s）
- `git diff --check 9b4362a19..156c7e7f9`：**EXIT=0**

## 七、未验风险与历史基线违规（严格如实单列）

1. **隔离库直请求 / 撤权 / 落库（`D06`）**：按任务边界禁止操作现有业务库，未执行 `check-write-endpoints.sh`、`ui-gate.sh` 与隔离库实写读回。
2. **多视口真实浏览器截图与 build-tag 用例（`F03`/`F04`）**：`320/768/1440` + 200% 缩放截图及暗色/减少动画视觉验收未全量执行；`TestFollowupWarehouseOverviewBrowser`、`TestRound2IndexingLazyLoadAndViewportsBrowser` 处于 build tag 后未执行。
3. **非本轮改动导致的既有架构/功能测试失败（未越权修改）**：
   - `TestBadgeMarkupStaysInPartial`：受保护并行文件 `internal/templates/admin/content/components/article_import.html:7` 1 处手写 `<span class="badge badge-mute">`。
   - `TestMediaSingleSourceGate`：`internal/tools/writecontracts/browser.go:58` 与 `pkg/view/ui/templates/ui/upload_queue.html:20`（注：`media_single_source_gate_test.go` 处于工作区并行修改中）。
   - `public/test/mail/feature` 预存 2 处失败：`TestMailContactsPageRendersEmpty`（硬编码 `"<thead><tr>"`）与 `TestMailCampaignsPageRenders`（未改动的 `mail_campaigns.html`）。
4. **验收矩阵分布（`验收记录.tsv`，38 行）**：通过 `18` / 部分通过 `18` / 未验（无隔离库） `1` / 受阻 `1`。

## 八、回滚顺序指引（仅说明，未执行回滚）

各批次彼此独立且未改动公共资产或 Go 接口，如需按需回滚，按提交逆序逐个 `git revert --no-edit <sha>`（先文档后业务，不影响工作区其他并行修改）：
1. 文档提交（本文件所在 commit）
2. `156c7e7f9`（Batch 08）
3. `0695c74c5`（Batch 07）
4. `43634b0f9`（Batch 06）
5. `61cf4bde6`（Batch 04）
6. `4a8af6b1e`（Batch 03）
7. `43f3478ec`（Batch 05）
8. `d5b572abb`（Batch 02）
9. `f42eb4917`（Batch 01）

## 九、证据包与表索引

- [后台逐文件.tsv](后台逐文件.tsv)（356 行 × 20 列，100% 闭合）
- [外围边界.tsv](外围边界.tsv)（40 行 × 8 列，100% 闭合）
- [批次.tsv](批次.tsv)（10 批汇总）
- [验收记录.tsv](验收记录.tsv)（A01–F07，38 行）
- 证据归档包（含 `samples-report.md`、`reports/batch-01..10.*`、`reports/outer-boundary.*`、`logs/`、`snapshot-start/`、`snapshot-end/`、`review-screenshots/`）：见最终交付回复路径。

## 十、复验补测、四项失败独立核实与口径校准

基于复验包 `UI-business-review-26bbb196f.zip` 对 `26bbb196f` 完成独立核实、补测与口径校准（保留全部 127 份模板迁移，零改动业务模板、零触碰 237 处并行修改）。

### 1. 四项失败独立核实（基线 vs 本次差异）

| 用例 | 基线与本次差异 | 根因与处置 | 状态 |
|---|---|---|---|
| `TestMailCampaignsPageRenders` | `mail_campaigns.html` 自 `9b4362a19` 到 `26bbb196f` **零改动** | 测试路由未注册 `GET /admin/mail/campaign/plan-form` 且缺 `AdminPort.Resource`。已修复 `public/test/mail/feature/mail_marketing_page_test.go` 并补齐 1 项允许 + 3 项拒绝子场景（无 POST 启动权、无 GET 抽屉资源、无 GET 抽屉权）。 | **4/4 PASS**（完整 `./public/test/mail/feature` 35.459s EXIT=0） |
| `TestMailContactsPageRendersEmpty` | `mail_contacts.html` 仅第 152 行补 `{{csrfField()}}` | 原断言字面量 `"<thead><tr>"` 依赖标签间空白。已改用 `golang.org/x/net/html` 解析真实 DOM（保留全部语义断言：thead/tr/th、colspan=8 cell-wrap、空态分档、导入入口、清空筛选）。 | **3/3 PASS** |
| `TestBadgeMarkupStaysInPartial` | 命中 `internal/templates/admin/content/components/article_import.html:7`（开工前已有并行新增文件） | 属并行目录整理方范围，严禁越权改写或提高 `badgeBudget`。 | 外部单列（未改动） |
| `TestMediaSingleSourceGate` | 命中 `internal/tools/writecontracts/browser.go:58` 与 `pkg/view/ui/templates/ui/upload_queue.html:20`（门禁文件本身处于并行修改中） | 严禁扩白名单或绕过扫描。 | 外部单列（未改动） |

### 2. 新增可重复运行复验测试

- **`public/test/viewtest/templates/migration_review_f01_test.go`**
  - `TestMigrationReviewF01I18nLongTextAndResourceTitles`（4/4 PASS，0.036s）：覆盖 `en-US`、超长译文/XSS 转义（`<script>alert(1)</script>`）、无裸 key、资源标题/抽屉链接回显（`top.html`、`menus.html`、`discounts.html`、`ai/overview.html`）。
  - `TestMigrationReviewRenderFixtures`：平时自动 Skip（`GOWP_REVIEW_DUMP_DIR` 未设），仅由浏览器复验用例触发导出真实生产 Jet 渲染 HTML。
- **`internal/templates/static/js/ui/migration-review-browser.test.cjs`**（7/7 PASS，5.19s；真实 Chromium + 真实生产 `admin-ui.bundle.min.js`/`ui.min.css`/`daterange.js`）
  - **D01-Action**：`discounts.html` 删除表单取消确认 0 请求、在途双击仅发 1 次 POST、网络层实测 HTTP `200` 与 `X-UI-Action: 1`、成功动作仅 1 次。
  - **D01-Fragment**：`abandoned_carts.html` 弃购券与挽回邮件（Fragment 协议）实测成功提交 `projectId`/`snapshotId`、422 失败不触发成功且可见错误、无权时表单不出现在 DOM。
  - **C02**：`.input-group` 装饰 addon 不进 `FormData`、清除 `type="button"` 零误提交、Enter 单次提交、外部 `<button type="submit" form="...">` 精确归属。
  - **C04**：`daterange.js` 双实例隔离、`today` 预设对齐本地日历日（无 UTC 漂移）、非法顺序 `from > to` 保留输入不交换、`reset` 恢复初值。
  - **F02**：`provider_create.html` 双页签方向键切换/Tab 移动、IME 组合态 `Enter` 不误提交、本地与远程 `sku_new_drawer.html` 抽屉 `Esc` 关闭后焦点精确回到原触发按钮。
  - **F03/F04**：`menus.html`、`discounts.html`、`ai/overview.html` 实测 `320×800`、`768×1024`、`1440×900`、200% 放大（`720×450@2x`）零整体横滚，以及 `prefers-color-scheme: dark` 与 `prefers-reduced-motion: reduce`。

### 3. 脱敏截图索引（证据包 `evidence/review-screenshots/`，共 10 张）

- `menus-320x800.png` · `menus-1440x900.png` · `menus-200pct.png` · `menus-dark-reduced.png`
- `discounts-320x800.png` · `discounts-1440x900.png` · `discounts-200pct.png`
- `aiOverview-320x800.png` · `aiOverview-1440x900.png` · `aiOverview-200pct.png`

### 4. 台账口径校准结果

- **`后台逐文件.tsv`**：保留原“结论”列（`已合规 179 / 已迁移 127 / 专用保留 49 / 受阻 1`），最后一列“状态”全部改为严格验证状态枚举（`通过 302 / 部分通过 53 / 受阻 1`）。
- **`验收记录.tsv`**：38 行逐项对照通过条件，未全覆盖者一律下调为 `部分通过`（当前：`通过 9 / 部分通过 27 / 未验（无隔离库） 1 / 受阻 1`；`D06` 保留未验，`E01` 保留受阻，`F03` 因仅抽样 3 个代表页标部分通过）。

### 5. 复验门禁结果（详见 `evidence/logs/review-*.log`）

- `go test -count=1 ./public/test/mail/feature`：**EXIT=0**（35.459s）
- `go test -count=1 ./internal/templates ./public/test/architecture/templates ./public/test/viewtest/templates`：**EXIT=0**
- `GOWP_REVIEW_SHOT_DIR=... node --test internal/templates/static/js/ui/migration-review-browser.test.cjs`：**7/7 PASS，EXIT=0**（5.19s）
- `bash scripts/check-jetcheck.sh`：**EXIT=0**
- `bash scripts/check-write-attributes.sh`：**EXIT=0**
- `bash scripts/check-write-fields.sh`：**EXIT=0**
- `bash scripts/check-write-combinations.sh`：**EXIT=0**
- `bash scripts/check-js-controls.sh`：**EXIT=0**（19 + 56 = 75 个控件测试文件，已纳入 `migration-review-browser.test.cjs`）
- `git diff --check`：**EXIT=0**

## 十一、第二次复验补证与集成受阻说明（基准 `cf79c7e20`）

依据 `UI-business-review-cf79c7e20` 复验反馈逐项补证（保留邮件修复 `9cd73b3a3` 与 127 份业务模板迁移，零修改业务模板、零夹带并行修改、零放宽徽标预算与媒体白名单）：

1. **提交可复现性（`public/test/viewtest/templates/migration_review_f01_test.go`）**：
   - `git ls-tree -r HEAD public/test/viewtest/templates` 仅含 `migration_review_f01_test.go`；其引用的 `siteStructureData`、`testTemplateLoader`、`LanguageOptions`、`TranslateFunc` 等同包辅助位于未提交的并行目录迁移中（与邮件修复无关）。
   - 不夹带并行改动、不复制辅助函数，故**独立提交快照编译明确列为「集成受阻（依赖并行测试目录迁移提交）」**，当前工作区 `go test -count=1 ./public/test/viewtest/templates` 通过；待并行测试目录迁移合入后以纯已提交快照复测。
2. **D01 真实刷新导航与 Go 路由协议**：
   - 浏览器测试（`migration-review-browser.test.cjs`）**完整保留原始 `data-write-reload`**，以本地服务器主文档 GET 计数验证：`discounts.html` 初始 `GET=1` → 取消 `POST=0, GET=1` → 双击在途 `POST=1, HTTP 200, X-UI-Action: 1` + 真实主文档导航 `GET=2`；`abandoned_carts.html` 初始 `GET=1` → 弃购券成功 `GET=2` → 挽回邮件成功 `GET=3` → 422 失败 `GET=3`（零刷新）→ 无权 DOM 裁剪。
   - 新增独立可编译 Go 路由协议测试（零 DB 依赖）：
     - `internal/module/order/http/discount_delete_protocol_test.go`（`TestDiscountRuleDeleteActionProtocol`，2/2 PASS，0.028s）：真实 `Handle.DiscountRuleDelete` 返回 `200`/`422` + `X-UI-Action: 1` + JSON `{code, message}`。
     - `internal/module/cart/http/cart_recovery_protocol_test.go`（`TestCartRecoveryFragmentProtocol`，2/2 PASS，0.025s）：真实 `Fragment().POST` 路由缺参返回 `400` + `text/html` 且不含 `X-UI-Action`。
   - 注：真实数据库落库与 Casbin 鉴权仍归 `D06` 未验（无隔离库）。
3. **F04 真实主题开关、紧凑密度、减少动画与对照截图（`evidence/review2-screenshots/`）**：
   - 在 `menus.html` 同视口（`1440×900`）仅加载真实生产 `theme-boot.js`（移除重复的访客 `themetoggle.js`）+ `admin-ui.bundle.min.js`：
     - 浅色基线 `menus-1440x900-light.png`（SHA256 `510942e0145c10171a08fc6331bf7b89a98d251b4fc96996ad3d3e71c3d7d6fb`）
     - 点击 `[data-theme-toggle]` 切暗色（`data-theme=dark`、`aria-pressed=true`、`body` 背景/文字色严格变化）`menus-1440x900-dark.png`（SHA256 `0f37bdd5ac821a1be8214c4a861a21c5224a8ae5734a6edca95c45b444ef55df`）
     - 切回浅色并点击 `[data-list-columns-toggle]` → `[data-table-density-opt="compact"]`（`data-table-density=compact`、垂直 padding 严格小于舒适态）`menus-1440x900-compact.png`（SHA256 `1e09d93299f0434aecea37cd5bdea9f58a6102262584f206993ff7dabcaeb2e5`）
     - 启用 `prefers-reduced-motion: reduce`：`.list-card > .list-card-head` 的 `transitionDuration` 从基线 `0.15s` 实际降至 `1e-05s`（≤ `0.001s`）。
   - **F03 口径更正**：`720×450@2x`（`menus/discounts/aiOverview-equiv-720x450-2x.png`）仅标注为**等效视口模拟**，不作为浏览器原生 200% 缩放证据；`F03` 保持 `部分通过`。
4. **F02 焦点顺序与合成 IME 口径**：
   - 方向键切换至 `#ai-tab-custom` 后连续 3 次 `Tab`，逐一断言非 `BODY/HTML`、无 `[hidden]` 祖先、留在打开的抽屉内且可见尺寸 `> 0`，精确顺序为 `['ai-custom-key', 'ai-custom-name', 'ai-custom-url']`。
   - 保留本地与远程 `sku_new_drawer.html` 抽屉 `Esc` 关闭回焦至原触发器。
   - 合成 `CompositionEvent`/`KeyboardEvent` 仅作事件级测试，**真机输入法默认提交行为未测**，`F02` 保持 `部分通过`。
5. **独立未结项保持不变**：`D06`（未验，无隔离库）、`E01`（受阻，保留 `media_upload.html` 专用上传）、`TestBadgeMarkupStaysInPartial`（`article_import.html:7` 并行整理方负责）、`TestMediaSingleSourceGate`（门禁文件并行修改中，未扩白名单）。
6. **最终验收记录分布（38 行）**：`通过 7` / `部分通过 29` / `未验（无隔离库） 1` / `受阻 1`。
