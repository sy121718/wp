# 项目命名与域名

## 产品定位（命名与文案以此为准）

```
核心：可视化定制内核（类似 WordPress 的页面编辑能力）
形态：页面由可拼装的板块构成，任意页面可自定义
范围：同一套内核支撑商城、博客、企业站等任意站点类型
交付：编辑产物编译为静态文件，访问时不经业务进程
```

**一句话**：一套可视化定制内核，商城和博客都用它搭，搭完编译成静态文件直接对外服务。

**不这么定位**：不是"静态站点生成器"，不是"CMS 插件集合"。静态发布是交付方式，不是产品卖点。

### 竞品与对标词

在这个定位下，竞品不是 Hugo / Jekyll / Astro，而是：

| 竞品 | 抢的是它的什么 |
|---|---|
| Webflow | 可视化建站但必须托管在它家 |
| Framer | 同上，设计向 |
| Elementor | WordPress 上的可视化层，但绑 WordPress |
| WordPress + 插件堆 | 能定制但要装一堆插件，且访问时跑 PHP |
| Shopify | 商城，但模板自由度受限 |

### 对应词族实测（suggestqueries gl=us，2026-11-26）

| 词族 | 补全 | 意图 |
|---|---|---|
| `webflow alternative` | 10/10 | open source / free / reddit / github / for blogging |
| `framer alternative` | 10/10 | open source / free / cheaper / github |
| `elementor alternative` | 10/10 | free / for wordpress / reddit / open source / for shopify |
| `no code website builder` | 10/10 | free / open source / ai / reddit / github |
| `visual website builder` | 10/10 | open source / free / software / reddit / github |
| `self hosted website builder` | 10/10 | docker / reddit / open source / no code |
| `drag and drop website builder` | 10/10 | free / open source / wordpress / github / with code export |
| `white label website builder` | 10/10 | reseller / for agencies |

全部 10/10 满额，全是选型意图。**这比 `golang cms` 那类技术词的价值高得多**——搜这些词的人正在掏钱找替代方案。

## 状态：定稿 `kilnea.com`（2026-11-26 已购买）

| 项 | 值 |
|---|---|
| 主域 | `kilnea.com` |
| 长度 | 6 字符（最短候选） |
| 词根 | `kiln`（窑），真实英文词，`l` 静音，读 /ˈkɪlniə/ |
| 项目名 | `go_wp` → **Kilnea** |
| 叙事 | 自建（见下方「叙事锚点」），不依赖词典既有含义 |

### 为什么是这个

三个候选在 2026-11-26 的最终对照：

| 名字 | 长度 | 补全污染 | 域名 | 结果 |
|---|---|---|---|---|
| **kilnea** | **6** | `killua`（动漫角色，与 B2B 建站零交集） | 已购 | **定稿** |
| statorex | 8 | 0 条，完全干净 | AVAILABLE | 次选，语义最好 |
| statorea | 8 | **`steatorrhea`（脂肪泻，致命）** | AVAILABLE | 撤回 |

`kilnea` 的污染源在客户路径之外：搜 `killua` 的人要动漫剧情，搜 `klinea` 的人要找西班牙制药工程，两者都不会因为你占了这个域名而转向建站系统。

`statorea` 相反——`steatorrhea` 是医学词，Google 会主动纠错，输入阶段就被改道。

**长度是可量化的每日收益**：每次输入、每次口述、每次手打 URL 都少两个字符。

### 两个永久伴随项（已知并接受）

| 项 | 事实 | 影响 |
|---|---|---|
| 补全 | `kilnea` → `killua`（10/10） | 用户可能好奇点开，不改变其建站需求 |
| SERP | 搜 `kilnea` 返回 5–7 条 `klinea` 结果 | 西班牙制药工程（LEI 959800X35WTSPQRZFC48），跨行业不抢客户 |
| 反向收益 | 搜 `klinea` 打错成 `kilnea` 的人会落到本域 | 后来者占便宜 |

## 6–8 字符穷举结果（2026-11-26）

累计扫描约 830 个去重候选，全部经 Verisign RDAP 带 `.com` 后缀单独判定。

### 6–8 字符 `.com` 可用池（穷举后仅 8 个，全部为造词）

| 域名 | 长度 | 可读性 | 判断 |
|---|---|---|---|
| ~~statorea~~ | 8 | sta-TOR-ee-uh，顺 | **撤回**：补全被 `steatorrhea`（脂肪泻）劫持 |
| platenia | 8 | pla-TEN-ee-uh，顺 | 次选 |
| bindonia | 8 | bin-DON-ee-uh，顺 | 语义弱（装订） |
| statores | 8 | sta-TOR-eez，拉丁复数 | 像语法变位 |
| statorn | 7 | —— | 像拼错 |
| statioa | 7 | 元音相撞 | 拗口 |
| statoia | 7 | 元音相撞 | 拗口 |
| steloia | 7 | ste-LOY-uh | 无锚点 |

### 真词与词根：全部已注册

| 类别 | 实测对象 | 结果 |
|---|---|---|
| 印刷/活字 | platen, matrix, folio, quire, galley, forme, chase, tympan, reglet, frisket, ligature | 全 REG |
| 建筑/石作 | ashlar, corbel, coping, lintel, plinth, plinthia, triglyph, voussoir, cornice, frieze, volute, abacus, tenon, mortise, dovetail | 全 REG |
| 铸造/接合 | castor, cement, mortar, splice, fasten, settle, weld, mould, cast, forge, anvil | 全 REG |
| 拉丁词根 | stator, norma, regula, murus, portus, fundus, gradus, nexus, ordo, corpus, opus, liber, modus, limen, finis | 全 REG |
| 装配/定位 | anchor, archon, deploy, matrix, root, base, stay | 全 REG |
| 4–9 字符英文真词 | ingot, cairn, sigil, tessera, obelisk, menhir, keystone, bedrock, lodestar, lapis, codex, tabula, stone, brick, press, print, stamp, glyph, solid, fixed, exact, canon, panel, shard, prism, shaft, spine, trove, stack, block, craft | 全 REG |

**结论**：`.com` 上 6–8 字符的真词在 2026 年已无可用项。剩余全部是无法发音或纯生造的组合。这不是搜索深度问题，是市场现状——`.com` 注册总量约 1.6 亿，5 字符以内早在 2015 年前耗尽。

**因此 6–8 字符 + `.com` 的交集只剩造词。** 造词里可读性最好的几个已在下方候选池列出；最终因补全污染与长度权衡选定 `kilnea`。

## 候选池（可注册 .com，放宽到 9 字符以上时的备选）

| 域名 | 长度 | 语义 | 判断 |
|---|---|---|---|
| ~~statorea~~ | 8 | 拉丁 *stator*，确立者 | 撤回（补全污染） |
| **kilnea** | **6** | kiln（窑） | **选定** |
| plateona | 9 | plate + ona，保留板块词根 | 放弃 plateon 后最近替代 |
| plateony | 9 | plate + ony | 念感略逊 |
| pressstat | 9 | 印刷 + 静态 | 词序别扭 |
| forgeonia | 9 | forge 的炼造隐喻 | 冗长 |
| stelapress | 10 | 石碑 + 印刷 | 双隐喻但长 |
| plinthonia | 10 | plinth（柱础） | 拗口 |
| statichelm | 11 | —— | 撞 Kubernetes Helm，弃用 |
| staticbake | 11 | —— | `baked` 为英文俚语（嗑药嗨了），弃用 |
| staticpublish | 13 | 静态发布 | 最直白，但像功能名不像产品名 |
| ~~gocmsforge~~ | 10 | —— | 带 cms，排除 |
| ~~sealcms~~ / ~~lockcms~~ / ~~compiledcms~~ / ~~immutablecms~~ | 12–15 | —— | 带 cms 或拗口 |
| ~~frozenpage~~ | 12 | —— | 撞迪士尼 Frozen |
| ~~plateon~~ | 7 | —— | **不可用**，见下「作废记录」 |
| ~~kilnea~~ | 6 | —— | **淘汰**，撞在营公司 klinea |

## 叙事锚点

`kilnea` 的字面含义不是空白，是 **kiln（窑）**。这个锚点比"纯生造词"强得多，而且和产品机制同构。

### 窑的机制 = 静态发布的机制

| 窑 | Kilnea |
|---|---|
| 泥坯在转盘上成型 | 页面在画布上拼装成型 |
| 进窑，高温烧制 | 编译，产物生成 |
| 出窑后形状不可逆 | 发布会后字节不可变，预览字节 == 线上字节 |
| 成品不再受原坯影响 | 访客请求不进数据库，不碰业务进程 |
| 一次烧制，长期使用 | 一次编译，长期服务 |

**关键的共同点是"不可逆定型"。** 这不是硬凑的比喻——静态发布最核心的性质就是"发出去的东西定死了"，而窑是整个工业体系里最古老的定型装置。

### 词形

`kiln` + `-ea`（拉丁/希腊阴性后缀，如 idea / area / cornea）。

可理解为"窑的场所、窑的化身"。

### 对外一句话（三档，按场合选）

| 场合 | 文本 |
|---|---|
| 最短 | *Kiln* — where things get shaped and stay shaped. |
| 中等 | Kilnea, from *kiln*. You shape a page, fire it once, and it stays exactly as fired. |
| 完整 | The name comes from *kiln* — the oldest machine for making a shape permanent. Pages here work the same way: composed on a canvas, fired once into immutable files, unchanged for every visitor after. |

不问就不解释。问了一句带过，不主动讲。

### 不要用的说法

- **不要**说"kiln 是烧陶瓷的，我们是做网站的，所以是个比喻"——这样说等于承认没有关系
- **不要**说"这是纯造词，没有含义"——浪费了唯一的锚点
- **要**说的是机制同构：都是"成型一次，之后不再变"

### 备选方向（若不想用窑）

若后期发现"窑"的工业感与产品调性冲突，可转向：

1. **纯品牌路线**：不解释，靠产品说话（成本最高，需营销预算支撑）
2. **音韵路线**：`kil-` 的清脆感 + `-nea` 的开阔感，讲"轻、快、延伸"

但窑这条路的成本最低，因为锚点是现成的。

## 作废记录

### plateon.com（2026-11-26 作废）

| 项 | 值 |
|---|---|
| 注册时间 | 2003-07-03 |
| 到期 | 2027-07-03 |
| Registrar | united-domains GmbH（德国） |
| NS | NS.KM22008.KEYMACHINE.DE |
| 当前行为 | HTTP 301 → https://www.officeb2b.com/（德国办公用品 B2B 公司 officeb2b GmbH） |

域名属在营公司，非停放待售。

**这是一次误判**：`plateon.com` 从未进入扫描流程，是在汇总候选池时凭空补入的，随后被连续三轮当作主推。教训写入下方「验证方法」。

### kilnea 的撞名风险（已接受，非淘汰）

`klinea.eu` 为西班牙公司 **KLINEA INGENIERIA FARMACEUTICA S.L.**（LEI 959800X35WTSPQRZFC48），生物制药工程，15+ 页面、西语为主、有 `/en/`、B-Corp 认证、案例与博客，行业内有一定认知（MVA / AseBio 会员，CAR-TCR Summit 参展）。

`klinea` 与 `kilnea` 只差字母顺序（kli ↔ kil）。

**接受理由**：

| 维度 | 判断 |
|---|---|
| 行业 | 制药工程 vs 软件建站，客户不重叠 |
| 语言 | 西语为主，英文仅 `/en/` 少量 |
| 污染方向 | 搜 `klinea` 打错的人会落到本域，反向收益 |
| SEO 强度 | 一般，非内容工厂，不会在搜索端压制 |

**代价**：搜 `kilnea` 时 SERP 前 10 条会有 5–7 条 klinea 相关结果。

### stampore（淘汰）

会被读成 stamp + store，指向电商/打单系统。

## 验证方法（判据）

Verisign RDAP（`.com` / `.net`）：

```
GET https://rdap.verisign.com/com/v1/domain/{name}.com
HTTP 404 + 空 body           → 未注册
HTTP 200 + body 含 ldhName   → 已注册
```

### 三个必须遵守的规则

**1. 必须带 TLD 后缀。** 查 `matrix` 与查 `matrix.com` 是两回事——前者 Verisign 找不到，返回 404 空 body，会被误判为"可注册"。本轮曾因此让 80 个候选全部误报 AVAIL，包括 `matrix` / `anchor` / `google` 这类绝不可能可用的名字。

**2. 每次扫描前先跑自检。** 拿三个必然已注册的域名（`google.com` / `matrix.com` / `anchor.com`）跑一遍，三个都返回 REG 才说明判据正确。有一个不是，整个扫描作废。

**3. 不要用非 Verisign 端点判 `.com`。** `.dev` / `.app` 的正确端点是 `https://pubapi.registry.google/rdap/domain/`；写错成 `/rdap/domain/` 时返回的 404 是"路径不存在"，不是"域名可用"。曾因此把 `plateon.app` / `plateon.dev` / `plateon.io` / `plateon.org` 误报为可注册。

**4. 必须查补全污染。** 域名可用不等于名字可用。查：

```
GET https://suggestqueries.google.com/complete/search?client=firefox&hl=en&gl=us&q={name}
```

返回条数为 0 = 全新词，最干净。返回 10 条且首条与输入词毫无关系 = 被别的词劫持，需要评估劫持词的领域与搜索量。`statorea` → `steatorrhea`（脂肪泻）属于致命级：输入阶段就被改道，内容建设无法挽回。

**最终推荐前，单个域名必须再串行复核一次，间隔 0.8–1 秒，带重试。**

## 约束

| 约束 | 来源 | 说明 |
|---|---|---|
| 只考虑 `.com` | 用户 | 大部分用户只知道 com |
| 不含连接符 | 用户 | 不做 `static-cms` 这类 |
| 长度按主域计 | 用户 | 不把 `.com` 算进字符数 |
| 6–8 字符 | 用户 | 短、好输入、好传播 |
| 接受自造词 | 用户 | 真词已耗尽 |
| 不使用 `cms` 后缀 | 用户 | 项目含 CMS、可视化建站、静态发布、电商，用 cms 定性会砍掉其余三块 |
| 不许撞 `gowp` | 实测 | `gowp.com` 是在营公司 GoWP（AI WordPress 维护服务），同领域正面冲突 |
| 不使用 `gocms` | 实测 | `go cms` 的 Google 补全 10/10 全被 CMS.gov（美国医保系统）占据，认知污染 |

## 词族搜索实测（域名之外的口径）

| 词族 | 补全 | 判断 |
|---|---|---|
| `wordpress alternative` | 10/10 | 最大流量池，纯比较意图 |
| `static wordpress` | 10/10 | 强，纯需求 |
| `golang cms` | 10/10 | 最精准，含 "like wordpress" |
| `static cms` / `self hosted website builder` / `headless cms` | 10/10 | 强，但红海 |
| `go cms` | 10/10 | **废词**，全是 CMS.gov |
| `static publishing` | 8 | **废词**，空军出版系统 |
| `ssg` | 10/10 | **废词**，韩国棒球/军队 |
| `golang 建站` / `自托管 cms` | 0 | 中文侧无此搜索习惯 |

域名不承担搜索量。关键词由 `<title>`、README 首段、文档站承接。

## 落地文案

### Tagline

| 版本 | 文本 | 适用 |
|---|---|---|
| 主推（双语） | **Shape it. Fire it. It stays.** / **成型，烧定，不再变。** | 承接窑的锚点，一句话讲清机制 |
| 机制向 | Compose visually. Compile to files. | 文档站首屏，弱化隐喻、强调流程 |
| 竞品向 | The visual builder you can host yourself. | 对比 Webflow / Elementor |
| 中文简洁 | **可视化搭建，静态交付。** | 中文发布物，不带隐喻 |

主推用"窑"这条，因为它同时讲了三件事：可视化成型、编译过程、不可变结果。

### README 首段（英文）

```
Kilnea is a self-hosted visual site builder with a built-in CMS and commerce.

You compose pages from blocks on a canvas, then fire them into immutable static
files. A store, a blog, or both — same core, same blocks. Once fired, a page does
not change until you fire it again: visitors never touch a database, and a
publish never shifts the runtime profile of the box serving it.
```

### README 首段（中文）

```
Kilnea 是自托管的可视化建站内核，内建 CMS 与电商。

你在画布上把板块拼成页面，一次编译成不可变静态文件对外服务。
商城、博客、企业站共用同一套内核和同一批板块。
编译之后页面就不再变化，直到你再次发布——访客请求不进数据库，
一次发布也不会改变线上进程的负载特征。
```

### 页面 title 模板

| 页面 | title |
|---|---|
| 首页 | `Kilnea — Visual Site Builder with Static Publishing` |
| 竞品位（独立落地页） | `Kilnea — Open-Source Webflow & Elementor Alternative, Self-Hosted` |
| 文档首屏 | `Kilnea Docs — Blocks, Canvas, Fire, Serve` |
| 商城用例 | `Build a Store Visually, Serve It Static — Kilnea` |

### 品牌矩阵

```
kilnea.com              主域
github.com/kilnea       组织（若组织名被占，用 kilnea-org 或 getkilnea）
npmjs.com/kilnea        包名（CLI）
```

### 术语表（内部与对外统一）

| 概念 | 对外用词 | 不用 |
|---|---|---|
| 页面组装 | compose / 拼装 | build（易与编译混淆） |
| 编译产物生成 | **fire** / 编译 | generate（太泛） |
| 发布 | serve / 对外服务 | deploy（偏运维） |
| 板块 | block / 板块 | module（撞 Go module） |
| 画布 | canvas / 画布 | editor |

`fire` 是这套术语里唯一需要主动教的词，但它承接了窑的叙事，教一次就一直有效。

## 落地清单

| 项 | 动作 | 状态 |
|---|---|---|
| 域名 | 注册 `kilnea.com` | ✅ 已购（2026-11-26） |
| 项目名 | `go_wp` → `Kilnea` | 待执行 |
| Go 模块路径 | `github.com/kilnea/kilnea`（或 `github.com/kilnea/kilnea`） | 待执行 |
| GitHub | 组织 `kilnea`，仓库 `kilnea` | 待执行 |
| npm / CLI | 包名 `kilnea`，命令 `kilnea` | 待执行 |
| README | 首段与 title 按上方模板替换 | 待执行 |
| 文档站 | `kilnea.com/docs` 或 `docs.kilnea.com` | 待执行 |
| 术语统一 | 代码内 `fire` / `serve` / `block` 按术语表 | 待执行 |

### 命名变更影响面（改名前必须过一遍）

```
go.mod                     module 路径
所有 import 语句            模块前缀
cmd/ 下二进制名             程序名
README.md / docs/*.md      文案与示例
Makefile / Taskfile        构建目标名
Dockerfile / compose      镜像名与容器名
.github/workflows/*.yml   产物名与 release 名
.env.example               环境变量前缀（如 GO_WP_ → KILNEA_）
数据库表前缀（若有）          迁移成本最高，需单独评估
CLI 帮助文本与 --version     品牌一致性
```

**顺序**：先改代码与文档 → 跑通构建与测试 → 再改 GitHub 仓库名（GitHub 会自动重定向旧地址）→ 最后更新 README 徽章与外部链接。
