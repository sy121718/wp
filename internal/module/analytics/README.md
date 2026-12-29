# analytics 模块 · 访问采集与分析

从[采集](service/analytics_collect.go)到[缓冲](service/analytics_buffer.go)跟踪访问数据写入。统计读取查[查询](service/analytics_query.go)，访问路径查[路径分析](service/analytics_path_views.go)。

[HTTP 路由](http/analytics_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [SEO 控制台](../../templates/admin/analytics/seo.html) · [流量报告归属](../seo/README.md) · [相关测试](../../../public/test/analytics/feature/)

## 工程与站点日报

[每日汇总](model/analytics_rollup_model.go)用 PostgreSQL `GROUPING SETS` 同时计算工程总计、工程路径、站点总计和站点路径。日期按 UTC 划分，同工程同日的重算在事务内串行替换。工程访客数在整个工程内去重，同一个访客访问两个站点时，工程只计一次。

[日报表](../../../public/schema/tables/page_views_daily.sql)用空的 `site_id` 标识工程，`UNIQUE NULLS NOT DISTINCT` 也约束这一组。空日只写工程总计。若站点缺日报且当天还有该站明细，查询回读明细。明细已过期时，按日累计的访客人次和区间去重访客数须区分。见[隔离与汇总测试](../../../public/test/analytics/feature/analytics_daily_scope_test.go)。

## 真实访客性能

在「流量总览 → 访客性能」打开 `/admin/traffic?view=vitals`。沿用流量读取权限，可选工程、站点。设备概览显示最近 28 个 UTC 自然日（含当天）的全部设备。下方明细可按设备和 URL 编码的部分路径筛选，按访问样本数显示前 20 组。选择全部站点时同一路径、同一设备合并。

[发布脚本](../../templates/src/js/track.ts)使用本地打包的 [web-vitals](https://github.com/GoogleChrome/web-vitals) 6.2.2。已配置统计的正式顶层页面在隐藏或离开时把发生变化的指标合并为一次 `kind=vitals` 表单，复用 `POST /analytics/collect`。往返缓存恢复后开启新访问。预览、嵌入页不采集性能。浏览器不支持某项、没有交互或离页发送失败均可能缺样。服务端按可信 Host 确定工程与站点，过滤常见机器人。204 仅表示处理器已响应。

[性能表](../../../public/schema/tables/page_vitals.sql)按工程、站点和单次访问随机标识去重，高序号快照替换旧值，保留缺报项的已有值。按首份入库快照归属日期，定时清理窗口外记录。保留设备类别、路径、已核验的产物摘要和指标，不存 IP、完整 UA、访客或会话标识、查询串和片段。路径上限为 512 字节，业务 URL 应避免在路径段中放置个人信息。

[统计查询](model/analytics_vitals_model.go)分别对每项有效观测计算离散 P75，缺失值不参与，零值参与。参照 [Google 体验指标](https://web.dev/articles/vitals?hl=zh-cn)，良好区间为 LCP ≤ 2500 ms、INP ≤ 200 ms、CLS ≤ 0.1。样本来源与 CrUX 有差异，少量样本不足以代表线上整体表现。

## 对照发布版本

选择一个站点，在页面排行下方查看「发布版本对照」。每个路径和设备组合最多列出近 28 天里首次采样最晚的三个版本。两版都有有效观测、首采时间有先后时，差值为本行 P75 减同组下一行 P75。正数表示耗时或布局偏移增大。看板展示 UTC 首末采样时间，按访问的首份快照入库时间统计。缓存、回滚和延迟上报会使版本交叠，采样顺序不能精确还原发布顺序，诊断时需同时核对样本量、流量来源和发布时间。

[静态响应](../../middleware/builtin/site_vitals.go)从当前请求锁定的公开 HTML 产物目录取版本，普通页面、商品和文章详情等共用这条链路。版本为[发布清单和正文的 SHA-256 摘要](../../../pkg/publish/artifact.go)，同一产物重新激活仍属同一版本。看板显示摘要前 12 位，悬停可查完整摘要。签发不会修改发布文件、读取清单或查询控制库。

[签发与核验](service/analytics_version.go)使用已有的服务端密钥，以 HMAC 绑定工程、站点、路径和摘要。响应通过 `Server-Timing` 的 `gwpub` 项携带标记，脚本从当前文档的导航计时读取，随性能快照回传。路径去掉查询串、片段和非根路径末尾斜杠，统一百分号编码。数据库只保留通过核验的摘要，空值兼容历史数据。已公开的标记可被重复使用，签名不能证明访客身份或指标真实性。旧脚本、受保护页面、代理丢头、不支持该接口或验签失败的样本仍参与总体统计。

## 已有站点启用

1. 先备份并在隔离副本上演练。按 [page_vitals.sql](../../../public/schema/tables/page_vitals.sql) 的增量创建新表、约束、索引、外键和 RLS 策略，核对应用角色权限。若已有性能表，只需按该文件补充 `version` 列及约束，历史行保留默认空串，不能由当前线上版本回填。按[结构接入流程](../../../scripts/README.md)核验后更新基线，不重放整库。
2. 构建资产和服务，按[词库升级说明](../../../docs/i18n-l10n-upgrade.md)同步 analytics、seo、workbench 默认词条并保留定制翻译。多实例须共享应用密钥，CDN 须保留 `Server-Timing` 响应头。部署后重新发布需要采样的页面，旧静态产物仍引用旧脚本。
3. 在支持性能观测的浏览器中访问正式页、点击后切走，再打开流量报告核对设备、路径与各项样本数。再发布一个不同版本并重复访问，确认所选站点出现两行版本数据且性能快照没有增加 PV。回滚时可先切回旧发布产物与服务，保留表和数据，并按目标版本核对基线。
