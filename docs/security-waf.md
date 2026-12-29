# 应用安全、WAF 观察与业务风控

Coraza 与 OWASP CRS 作为 Go 依赖和嵌入规则随应用发布，运行时不下载规则。职责与层边界以 [AGENTS.md](../AGENTS.md) 为准。

后台入口位于「系统设置 → WAF 防护」，地址 `/admin/security`，同时核验路由权限与 service 的超级管理员资格。设置和事件属于平台全局数据，不以当前工程过滤；普通工程管理员不能读取。后台提供固定观察模式、启用状态、正文预算、规则等级、版本与运行状态。规则引擎不单独拒绝请求，也不开放任意 SecLang 输入。业务限流按独立模式执行。

页面保留概览、网站防护、防护事件、黑白名单、防护大屏、地区限制、流量限制、自定义规则、专属规则、统计报表、全局设置 11 个标签。概览、统计报表和防护大屏按需查询真实聚合；事件标签独立分页；策略与能力说明标签只取轻量状态。没有接入的黑白名单、地区拦截和自定义执行规则只展示能力说明，不提供虚假可写开关。

第一个「概览」标签在统计卡片下整行展示深色世界地图，趋势与来源排行依次位于地图下方。概览与「防护大屏」复用同一地图和国家明细；防护大屏保留地图与趋势并排及全屏展示。

## 业务风控与分层执行

`server.risk_mode` 由实例启动配置决定，支持环境变量 `GOWP_SERVER_RISK_MODE`。默认 `observe`。后台「流量限制」展示本实例实际模式、已检查动作、限流建议（包含已执行）、实际限流、边缘代检次数与异常明细。本机统计重启清空，明细可选 PostgreSQL 留存。仅超级管理员可读。行为数据与数据库中的 CRS 事件分开统计，可用请求 ID 关联排查。请求 ID 可能来自客户端，不作为身份凭据。

| 模式 | 处理 |
|---|---|
| off | 关闭业务行为检测，原有 CRS、权限、CSRF 和限流按各自配置执行 |
| observe | 运行检测并记录建议，不改变响应 |
| login | 后台与访客登录执行限流，其他接入动作继续观察 |
| enforce | 所有已接入动作执行限流，沿原协议返回 429 |

请求先经过来源解析与 CRS 观察，路由守卫和原有限流独立运行。后台登录、访客登录和注册、正式购物车结账（含用券）、活动主单及购后确认、后台与 API 新建订单在副作用前执行检查。活动与后台已完成订单的幂等重放不扣数。购物车重试仍可能触发支付，每次检查。只读试算、定时任务、编辑器和上传不执行这些业务动作。通过风控不授予权限，不替代验证码、登录失败锁定、库存、价格或订单状态校验。

### 信号和阈值

按动作、可信工程与站点、来源 IP、边缘供应商与可用指纹、浏览器声明和语言短期关联。默认在本机计数，HMAC 密钥由实例启动时生成，标识按 UTC 自然分钟变化。账号或会话参与独立主体计数。注册优先关联已签名访客会话。浏览器无需增加采集脚本。行为记录不含账号、会话、原始指纹、URL、正文或 User-Agent。既有 CRS 事件仍按下文保存来源 IP。检测器两组各 32 分片，每片最多 512 个来源，每来源最多保留 8 个近期主体。容量满时覆盖早期项，不对新访客一概拒绝。

- 登录把 400、401、403 计为失败，其他动作还计 409、422。只回填已检查动作的最终响应。429 和服务错误不增加失败数。这里统计的是失败响应，不代表均为错误密码。
- 同来源同主体本分钟登录失败达到 5 次后建议限流。注册失败至少 4 次还需本次独立风险信号。同主体第 12 次起，需要本次独立风险信号或此前至少 8 次失败。
- 同来源至少 6 个主体且已失败 8 次，仍需本次独立风险信号。独立信号为可信边缘高风险评级（Cloudflare 分值 1–10，或 EdgeOne 明确 evil_bot），或没有引擎错误且命中 930000–944999 范围内严重度 0–2 的 CRS 规则。单次信号不直接封禁。
- `source_rate`、`actor_rate` 代表来源及主体频率，`source_failures`、`actor_failures` 代表失败累积，`actor_fanout` 表示来源涉及多个主体，`edge_bot` 与 `crs` 为本次辅助信号。`account_sources`（同账号至少两个 IP 且五次失败）与 `ip_profiles`（同 IP 至少四种画像）仅供观察。
- 阈值为初始值，未用生产流量校准。默认各实例独立计数，跨分钟、重启、驱逐和分流都会影响判定。共享模式仍有自然分钟边界，不能当作严格的全局配额。

### 可选风险分析与处置

以下 server 能力均默认关闭。沿用已有业务动作检查点，静态资源、发布页和探针不产生行为历史。只分析现有信号，不增加设备采集脚本、持久设备 ID 或跨站跟踪。risk_mode 为 off 时不运行检测。

| 开关 | 作用 |
|---|---|
| risk_reputation | 对后台和访客登录，按动作、工程、站点、账号、IP、供应商、边缘指纹、浏览器和语言计算短期画像。无浏览器信息且无边缘指纹时跳过。当前与前一个 15 分钟段中，失败至少 4 次且超过成功次数两倍，记录 device_failures，历史分 45。成功按登录 2xx 统计。共享出口和设备变更会影响关联，不能用来证明身份。 |
| risk_windows | 在当前分钟之外，按来源和主体关联此前四个自然分钟。由近及远按 1、0.75、0.5、0.25 加权，等效失败至少 1 次才记录 window_failures，每次 15 分，取整。 |
| risk_correlation | 同分钟同来源至少 3 个主体失败且共失败至少 5 次记 source_accounts。同账号至少 2 个 IP 共失败至少 3 次且当前来源该主体也失败过记 account_networks。各对应历史分 45。 |
| risk_scoring | 开启评分与建议。当前分钟同来源同主体每次失败 15 分，记 actor_retries。与已开启的其他历史项取最大值，上限 60。当前请求有可信边缘高风险或严重 CRS 信号加 25 分，同主体本分钟第 12 次起加 15 分。分值为 0–100，不代表概率，也不自动封禁。 |
| risk_adaptive | 将后台固定 Turnstile 切为按风险触发。要求 risk_scoring、完整 Turnstile 和 login 或 enforce 模式。访客挑战由独立开关控制，订单不弹出挑战。 |
| risk_feedback | 在流量限制页复核异常，默认保留当前实例最近 64 条，记录误伤、确认恶意或撤销，显示复核人、时间和保留事件中的分类总数。要求超级管理员和安全设置写权限，提交校验 CSRF 和事件版本。过期或并发冲突返回 409。反馈不自动放行或封禁。 |

现有硬限流优先。后台登录、访客登录和注册的历史分至少 45 且本次有独立的边缘或 CRS 证据才建议挑战，单次高风险评级、共享 IP 或普通输错密码均不足以触发。自适应模式缺少有效来源或检查上下文时保留挑战。每次提交重新判定，缺少必要回执返回 428，不消费图形题、不建立会话、不增加失败数。用户完成挑战后手动提交，已提交的令牌仍校验。原图形题、账号密码、动态码和权限检查独立执行。

先用 observe 观察信号与建议，按正常登录和业务成功率复核，抽查误伤与恶意标记。默认复核保留在本机内存，重启或事件被覆盖后消失，多实例需要将复核请求发回原实例。样本只覆盖近期异常，不能直接推算全站误伤率。验证通过再选择是否由固定挑战切换到自适应。关闭 risk_adaptive 且保留 Turnstile 配置可恢复固定挑战。退回 observe 前需同时关闭 risk_adaptive、risk_site_login 和 risk_register。

开启窗口或信誉后，本机历史最多保留 32 × 512 个摘要槽位，过期时间段不再参与查询，旧槽按容量轮换。使用 risk_shared 时，窗口键与信誉键分别设置 300 秒与 1800 秒过期时间，同一工程、站点和动作的历史键固定在同一个 Redis 槽。回执仍按分钟隔离。切换历史开关可能改变计数键，应统一切流，避免混合配置分摊计数。上线前检查 Redis 内存和热点槽负载。

### 跨日信誉和持久化复核

- `risk_reputation_days` 为 0 时仅使用原短期画像。设置 1–30 时须开启 risk_reputation 与 risk_shared。建议先试 7 天。只为有账号且有画像的后台及访客登录增加按日计数，包括当日的 N 个 UTC 自然日。摘要按天轮换，按动作、工程、站点隔离。每个范围每天最多 32768 个画像，容量满时不写入新画像并上报共享异常。一次 Redis 脚本读取所选天数，按天数增加脚本工作量，不在静态访问中执行。Redis 异常仅使用本机有限镜像，不能保证历史完整。
- 每日成功和失败各按最多 8 次参与评分，今天权重 1，每往前一天递减 1/N。加权失败至少 4 且大于加权成功的两倍，记录 device_history，历史分 30。当前分钟同主体也有失败时提高到 45。历史分仍取各项最大值，不单独封禁。修改天数改变读取范围，不会补回已过期数据。
- 发布前按[受控数据库升级流程](quickstart.md)同步[平台复核表](../public/schema/tables/sys_security_reviews.sql)和词条。即使关闭新采集，后台仍会清理已到期记录。开启 risk_feedback 且 `risk_feedback_days` 为 1–90 后，全局安全模块把异常异步写入 PostgreSQL，所有实例读取同一份记录，每页 20 条。保留事件发生时的评分、信号、动作、决策、响应状态、短期摘要及最新复核结论、复核人和时间。原始 IP、账号、请求 ID 和追踪 ID 不写入该表。只有超级管理员可访问。
- 复核写入使用版本校验。到期即不可读写，清理任务分批回收。缩短留存天数只影响新记录。设置为 0 恢复本机模式，既有持久化记录仍按原期限清理。本机与数据库模式之间不搬迁旧记录。默认内存队列每实例容量 1024，满载、异常退出或重试失败可能丢失尚未入库的异常。检查流量限制页的待写、失败及丢弃计数。复核记录不承担完整审计日志职责。

### 可选的本机持久队列

默认 `server.security_spool_dir` 为空。需要跨进程重启恢复时，为每个实例配置独占的持久卷目录，如 `/var/lib/gowp/instance-a/security`。使用规范绝对路径，目录权限 0700，文件权限 0600，与上传、发布和公共目录隔离。目录不可用、被占用或容量不符时启动失败。文件包含敏感事件，按数据库同等级保护。启用队列不会自动开启复核采集或改变拦截策略。

- `server.security_spool_mb` 默认 256，范围 8–4096 MiB。WAF 事件和需写入 PostgreSQL 的复核记录分别使用 events.db 和 reviews.db，各占一半预算。每个文件按约三分之一容量限制记录及开销，余量用于页分裂、回收和确认事务。仅需记录的请求等待本机同步提交，并发时合并写入。正常静态访问不写队列。
- 每秒每类最多处理 1024 条，每批最多 128 条。写库失败保留待确认批次，重启继续重放。数据库已成功而本机尚未确认时按原主键去重，保留人工判定。已过留存期的记录不再入库。设置页查看 WAF 队列，流量限制页查看复核队列。失败计数可能重复包含同一条，丢弃计数反映未能入队的记录。
- 满载或磁盘故障会拒绝新记录，不阻断业务请求。监控积压、丢弃量和磁盘可用空间。该机制不覆盖提交前退出、卷损坏或卷丢失。停用、换目录或缩容前先切走流量，等待两类待写归零，再停机调整。未排空时保留原目录并由单个实例恢复，禁止复制运行中的文件。

### 访客按需验证

1. 在 Cloudflare 为访客站点配置独立组件，设置 `visitor_turnstile_site_key` 和 `visitor_turnstile_hosts`，通过密钥管理注入 `GOWP_VISITOR_TURNSTILE_SECRET`。只填站点实际访问主机名，不含协议、路径和端口。每个别名单独列出，国际化域名使用 Punycode。未列出的域名保持原流程，部署时核对所有对外域名。应用仅在经 Host 快照核验且启用挑战的站点发布链放行挑战脚本和帧来源。
2. 部署前重新发布含账号表单的页面，刷新 CDN 缓存，确认错误响应保留 HTTP 428 和 X-Gowp-Challenge-Key。开启 Redis 与评分，`risk_site_login` 要求 login 或 enforce，`risk_register` 要求 enforce。两个开关独立于后台。边缘规则避免为这些 POST 返回交互页面。
3. 表单与 JSON 数据消费者均以标准表单提交。收到 428 时使用响应头中的公开站点键按需加载挑战，登录动作 site_login，注册动作 register。用户确认后再次提交，字段名 challenge_token。服务端校验当前可信站点、动作及单次消费记录。页面不自动重放密码。无效令牌返回 403，供应商或防重放存储故障返回 503。关闭对应开关并刷新已打开页面即可恢复原业务校验。

### 双 CDN 接入与回退

建议两家并列回源，每条链路由独立网关验证本站来源身份、限制回源网络并清洗请求头。Go 按直连对端 CIDR 选择供应商，不会校验外部网关的证书配置。禁止把共享代理或未经身份核验的公共 CDN 地址段直接当作专用网关。两家共用同一个出口地址时先拆分可信对端。普通反代继续按 `server.trusted_proxies` 解析 XFF。

```yaml
server:
  risk_mode: observe
  risk_shared: false
  risk_reputation: false
  risk_reputation_days: 0
  risk_windows: false
  risk_correlation: false
  risk_scoring: false
  risk_adaptive: false
  risk_feedback: false
  risk_feedback_days: 0
  risk_site_login: false
  risk_register: false
  visitor_turnstile_site_key: ""
  visitor_turnstile_hosts: []
  admin_totp: false
  turnstile_site_key: ""
  turnstile_hostname: ""
  cloudflare_peers: []
  edgeone_peers: []
  edge_static_offload: false
```

- 两组 CIDR 必须规范、非全网且互不重叠。网关须移除客户端自带信号，仅转发由当前服务商生成的单值。来源 IP 缺失、重复或非法时丢弃边缘信号，回退直连地址，不继续信任 XFF。此时多个用户可能共享原有 IP 限流额度，先修复回源配置。
- Cloudflare 使用 `CF-Connecting-IP`、`CF-Ray`。将可用的 JA4 和 Bot Score 由可信规则或网关覆盖到项目自定义头 `X-Gowp-JA4`、`X-Gowp-Bot-Score`。参考 [Bot 字段](https://developers.cloudflare.com/bots/reference/bot-management-variables/) 与[区域级回源认证](https://developers.cloudflare.com/ssl/origin-configuration/authenticated-origin-pull/set-up/zone-level/)。
- EdgeOne 使用 `EO-Connecting-IP`、`EO-LOG-UUID`、`EO-Bot-Fingerprint`（优先 JA4，其次 JA3）及 `EO-Bot-Intelligence`。只解析已支持的引号字典子集，未知或重复成员不参与判定。参考[防护结果回源](https://cloud.tencent.com/document/product/1552/138736)与[回源双向认证](https://cloud.tencent.com/document/product/1552/123469)。按实际套餐核验可用字段，缺失评级视为未知。
- `edge_static_offload` 默认为 false。仅在两个已配置入口均完成身份验证并启用边缘 WAF 后再考虑开启。可信来源的发布页 GET/HEAD 无查询、无正文、无升级和 Authorization 头时跳过本地 CRS，减少开销，也会减少本地头部与路径观察记录。仅覆盖显式站点读取和根域访客兜底，动态端点不按后缀豁免。Host、访问守卫和发布空间校验仍执行。静态资产、存储与探针沿用原快速路径。
- 发布前按[词库升级流程](i18n-l10n-upgrade.md)核对双语种子摘要，并按下述流程升级复核表。先全实例观察，核验真实回源地址、登录失败、正常结账、共享出口、误报与业务成功率，再分阶段切换 login 和 enforce。出现误伤将模式恢复为 observe 并滚动重启。若边缘链异常，关闭代检并修复或清空对应可信网段，核实原有限流仍按实际客户端计数。后台 CRS 开关不改变启动模式。

## 多实例与后台登录保护

共享计数、管理员动态码和 Turnstile 均默认关闭。启用这三者中的任一项必须配置 `redis.enabled: true`。同一部署的实例共用 Redis 和配置，不同系统、测试与生产隔离 Redis。限制网络和账号权限，预留容量并监测驱逐、故障切换与时钟偏差。Redis 丢失已消费记录会削弱防重放保障。认证开关变更时先在隔离环境演练，用统一切流避免部分实例仍按旧规则接受登录。已有会话不会自动撤销，要求重新认证时另行撤销会话。

### Redis Cluster 联调

`redis.addrs` 提供多个节点时使用集群并要求 `db: 0`。单地址按单机处理。会话多键读取和注销删除在集群中按节点分发，不提供跨槽原子性。受控切换成功也不能保证突发故障下无数据损失。

在安装 redis-server 和 redis-cli 的隔离环境运行 `go test -tags rediscluster -race -count=1 -run '^TestSecurityRedisCluster$' -v ./pkg/captcha`。测试启动本机三主三从，覆盖跨槽会话、共享信誉、验证码与动态码、防重放、主从切换和节点停顿恢复。此项人机回执使用模拟上游。

### 共享计数和图形验证码

开启 `server.risk_shared` 前，在所有实例配置相同的高熵 `app.secret`，至少 32 字节。不同用途的摘要隔离。动作、工程、站点和 UTC 分钟划分计数范围。Redis 同槽脚本按回执去重，每个范围最多 32768 条回执，键过期时间 90 秒。每个适配器最多 64 次在途操作，单次等待上限 100 毫秒。满载、超时或异常时沿用本机同步维护的计数，可能少计其他实例流量。后台流量限制页可查共享状态和异常次数，运行计数按实例展示，异常列表可选 PostgreSQL 共享。静态读取不访问行为计数。

该开关还让后台图形验证码能跨实例核销，即使 risk_mode 为 off 也生效。需要 Redis 6.2 或更新版本的 GETDEL。只保存答案摘要，答错也消费题号。关闭共享时图形题仍在本机，多实例需保持登录页、验证码刷新与提交的会话亲和。切换后重新加载登录页。共享图形题、人机回执与动态码的存储异常返回 503，不自动跳过验证。

### Turnstile 外网联调

安装 Chrome 与 Python Playwright 后运行 `go test -tags turnstilelive ./pkg/captcha -run '^TestTurnstileLive$' -count=1 -v`。仅使用[官方公开测试凭据](https://developers.cloudflare.com/turnstile/troubleshooting/testing/)和本机独立页面。正式应用拒绝公开测试键。测试成功回执可能缺少 action，正式校验仍要求主机和动作匹配。上线前用自有站点配置验收后台登录、访客登录和注册。

若开发机 DNS 返回代理模拟地址，应用出站保护会拒绝连接。仅联调进程可设置 `GOWP_TURNSTILE_TEST_IP` 为独立核实的当前官方公网解析，保留出站检查与 TLS 域名认证。此时仍须单独确认部署环境 DNS。

### 选择人机挑战

- 应用内使用 Cloudflare Turnstile 时，在控制台限定后台域名，同时填写公开站点键与单个后台主机名（不含协议、端口、路径），通过密钥管理注入 `GOWP_TURNSTILE_SECRET`。后台只在登录页放行对应 CSP 来源。默认使用固定挑战，自适应模式收到 428 后才加载挑战脚本。后台提交字段为 challenge_token，服务端使用全球 [Siteverify](https://developers.cloudflare.com/turnstile/get-started/server-side-validation/) 校验主机与 admin_login 动作，最长等待 3 秒，Redis 额外做 5 分钟单次消费。无效回执返回 403，上游不可用返回 503。参考 [CSP 要求](https://developers.cloudflare.com/turnstile/reference/content-security-policy/)。上线前从实际访问地区验证脚本、嵌入帧和回源连通性。
- 使用腾讯 [EdgeOne 托管挑战](https://cloud.tencent.com/document/product/1552/93135) 时，在控制台按风险对浏览器 GET /admin/login 配置挑战。避免对 JSON、表单提交、支付回调和静态资产返回交互页面。该规则只作用于经过该入口的流量，需限制直连回源。应用不接受自报挑战通过头。双 CDN 场景优先选择一层人机挑战，避免重复打扰用户。
- 关闭后台应用挑战需关闭 risk_adaptive、将两项后台公开配置同时清空并重启。上游故障时先核实原因，再由授权运维决定是否回退。边缘规则单独管理。

### 管理员认证器

1. 确认启用中的超级管理员 ID，给每个需登录的管理员单独运行 `go run ./pkg/auth/cmd/totp-enroll -id 123 -out /受控目录/新子目录`。工具创建私有目录，不覆盖旧目录。仅让对应本人安全扫描 qr.png，binding.json 与二维码均须按密钥保管，不发到日志、仓库或工单。
2. 合并各 binding.json 为一个以账号 ID 字符串为键、独立无填充 Base32 密钥为值的 JSON 对象。用密钥管理注入 `GOWP_ADMIN_TOTP_SECRETS`，做好加密备份，安全清理临时材料。校准各实例时间。配置 `server.admin_totp: true` 后启动时检查超管绑定，未绑定管理员不能登录。新增账号或设备丢失时核验本人身份、重新签发并同步替换绑定，重启生效。
3. 后台登录依次检查风控、图形题、可选人机挑战、账户与密码、可选 [TOTP](https://www.rfc-editor.org/rfc/rfc6238.html)，全部通过才建立会话。otp 为六位数字，每 30 秒更新，允许前后一个时间步，已用及更早时间步拒绝。每账号首次失败后 60 秒内最多试错 5 次。启用任一后台额外认证层即关闭开发快捷登录。访客登录不要求管理员动态码。
4. 切流前确认正常登录、错码、重放、跨实例提交、Redis 中断和恢复，保留独立运维恢复通道。紧急回退可由授权运维关闭 admin_totp 并统一重启，不提供网页登录旁路。

## CRS 策略与事件

出厂配置为启用观察、正文预算 1 MiB、CRS PL1。页面分别显示已保存的策略和本实例真正生效的版本、启用状态、预算及等级，便于识别多实例刷新延迟或异常。

JSON 和 URL 编码表单在 64 KiB 至 2 MiB 的预算内检查，下游继续读取原始字节。超过预算、未支持正文类型、读取异常均明确标注范围。multipart 上传只检查头与查询参数，不预读文件；原上传类型、大小和内容校验继续执行。编辑器 HTML 可以产生观察命中，不改变保存结果。SSE 和 WebSocket 的响应不检查、不缓冲、不包装。

每次请求只读本实例引擎快照，观察事件通过有界队列异步批量落库，不在访客请求中查询控制面。正常且正文检查完整的请求不逐条保存；命中、范围受限与检查异常记录请求 ID、注册路由模式、方法、可信客户端 IP、规则编号/严重度和时间。未匹配路由固定记为 `__unmatched__`，不保存实际 URL、路径参数、查询值、请求头、正文或规则命中原文。记录命中不等于确认攻击。

统计范围固定为 UTC 今日或含今日的近 7 个 UTC 日，默认近 7 日；上界为本次查询时刻，采用 `[from, until)`。service 补齐没有事件的日期为零，不由模板补算。期间与今日分别给出总事件数、命中事件数、检查范围受限事件数、检查异常事件数和规则命中次数：一条事件同时命中多条规则，命中事件仍只计一次，规则命中次数按数组条目计数；同条规则重复时，规则 Top 同时交付涉及事件数与匹配次数。受限指正文范围不是 `none` 或 `full`，可与命中、异常重叠，不能相加成总量。

规则、客户端 IP、注册路由和检查范围的 Top 最多各 10 项，汇总与趋势始终按完整时间范围聚合，不以 Top 或列表页代替总量。所有聚合 SQL 在 service 开启的只读 Repeatable Read 事务内执行；中途落库的旧事件在下次查询才进入统计，保证同次总量、趋势、国家分组相互一致。持久观察事件不是全量请求日志，不推算 UV、PV、QPS、拦截率或攻击率。

防护地图仅使用本地离线 GeoIP 返回的国家代码，持久化在 `sys_security_events.country_code`；空代码表示未配置定位库、地址不可定位或历史记录。国家分组输出完整已定位结果，另交付未定位事件数，不猜测坐标、不追溯补写历史国家。无定位库时明确显示不可定位状态与未知数量，地图不能称作已拦截攻击来源。

离线定位通过顶层 `geoip.database_path` 或 `GOWP_GEOIP_DATABASE_PATH` 指向本地 MMDB 国家/城市库，路径相对进程工作目录。空路径表示停用；显式配置却不能读取或类型不合适时启动失败，不联网查询、不自动下载。地图边界资产和定位数据的来源、授权与安装见 [地图与离线定位数据](security-map-data.md)。后台仅显示数据库类型、构建时间、就绪状态和错误计数，不泄露本机路径。

设置先编译候选策略，再以版本号比较交换持久化，成功后原子切换本实例。其他实例每 15 秒刷新新版本。刷新失败保留上次有效策略并计数。默认内存事件队列容量 1024，单批 128，写入失败或队列满会丢弃观察记录并在后台显示计数。观察记录保留 7 天，按 100000 条水位分批清理。这些事件不能替代业务操作审计。

首次安装使用 `public/schema` 的唯一结构源和默认观察设置。已有环境需按仓库既有 schema 摘要升级流程准备新结构，禁止只刷新水位或在服务启动时自动建表。本次实现不直接更改现存业务库。

观察命中后先核实正常业务样例与字段，再调整策略。规则升级必须覆盖编辑器、上传和 SSE 定向回归。外围 DDoS 与 CC 防护不在本模块范围。

## 实现归属

| 层 | 文件范围 | 本次职责 |
|---|---|---|
| 基础设施 | `pkg/waf/` | 固定观察引擎、内嵌规则、有限正文检查与原请求恢复 |
| Service / Model | `internal/module/security/{service,model}/` | 超级管理员资格、策略版本、运行快照、批量事件与清理、完整统计与连续日趋势 |
| HTTP | `internal/module/security/inbound/http/` | 已匹配请求的观察编排、DTO 绑定、固定视图和 Action 出口 |
| 视图 | `internal/templates/admin/security/security.html` | 原生设置表单、真实运行状态、事件筛选和公共分页 |
| 数据唯一源 | `public/schema/tables/sys_security_{settings,events,reviews}.sql` | 平台单例策略、脱敏观察事件与人工复核表，事件国家代码为空或两位大写字母 |
| 词库 | `public/lang/{zh-CN,en-US}/security.json` | 安全模块双语界面与业务消息 |
| 装配 / 授权 | `internal/routers/`、`sys_resource` / `sys_casbin_rule` | 提前挂观察器、接入成品服务、生命周期、菜单和读写权限种子 |

权限资源为 `GET /admin/security`（`security:view`）和 `POST /admin/security/settings`（`security:settings_save`），默认超级管理员角色授权。service 再次核验超管，误授路由权限也不能读取平台全局记录。新增结构与权限只进入仓库唯一来源；本次未升级任何现存业务数据库。

## 定向验证

- `GOWP_ACCOUNT_BROWSER=1 go test ./public/test/feature -run '^TestPublishedAccountBrowser$' -count=1` 验证真实发布页、登录与注册、低风险按需加载和 428 触发。挑战脚本由本地夹具替代。
- `GOWP_REQUIRE_PG=1 go test ./public/test/security/feature -run TestReviewRetentionAcrossInstances -count=1` 检查多实例复核、版本冲突和过期。

- `go test -race ./pkg/risk ./pkg/web ./internal/module/security/service` 检查行为窗口、来源隔离与最终状态反馈。
- `go test ./internal/routers -run TestSecurity -bench BenchmarkSecurityRead -benchmem` 对比静态资产和发布页的路由与安全链开销，不包含网络、文件读取或渲染。
- `node --test public/test/security/viewtest/security_browser.test.cjs` 回放 Jet 页面验证异常明细、窄屏、地图和按需加载。

- `go test ./internal/module/security/... -count=1`：策略保存失败/冲突不切换运行态、普通管理员拒绝、刷新版本、有界冲刷和丢弃计数。
- `go test ./pkg/database -run '^TestWithTx' -count=1`：只读与隔离级别选项透传；未知外层事务内不能重新声明快照级别。
- `go test ./internal/module/security/service -race -run 'TestSecuritySettings|TestSecurityOnly|TestSecurityFlush|TestSecurityQueue' -count=1`：安全服务定向竞态检查。
- `go run ./cmd/jetcheck -file internal/templates/admin/security/security.html`：新页面真实 Jet 编译。
- `go test ./public/test/security/viewtest -count=1`：实际模板展开、唯一保存按钮、CSRF、权限与元信息转义。
- `GOWP_REQUIRE_PG=1 go test ./public/test/security/feature -count=1`：隔离 PostgreSQL 夹具，覆盖真实装配、会话/CSRF/超管拒绝、Action、事件脱敏落库、持久化策略、多实例读取、筛选分页、过期与数量清理，以及多规则事件去重、UTC 时间边界、零日期、Top 与完整总量、国家/未定位口径和查询之间并发提交的一致快照。

测试使用 `public/schema` 构造的隔离数据库，不重写业务库，不运行全量测试。
