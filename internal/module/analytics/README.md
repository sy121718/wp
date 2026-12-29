# analytics 模块 · 访问采集与分析

从[采集](service/analytics_collect.go)到[缓冲](service/analytics_buffer.go)跟踪访问数据写入。统计读取查[查询](service/analytics_query.go)，访问路径查[路径分析](service/analytics_path_views.go)。

[HTTP 路由](http/analytics_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [SEO 控制台](../../templates/admin/analytics/seo.html) · [流量报告归属](../seo/README.md) · [相关测试](../../../public/test/analytics/feature/)

## 真实访客性能

在「流量总览 → 访客性能」打开 `/admin/traffic?view=vitals`。沿用流量读取权限，可选工程、站点。设备概览显示最近 28 个 UTC 自然日（含当天）的全部设备。下方明细可按设备和原始 URL 编码的部分路径筛选，按访问样本数显示前 20 组。选择全部站点时同一路径、同一设备合并。

[发布脚本](../../templates/src/js/track.ts)使用本地打包的 [web-vitals](https://github.com/GoogleChrome/web-vitals) 6.2.2。已配置统计的正式顶层页面在隐藏或离开时把发生变化的指标合并为一次 `kind=vitals` 表单，复用 `POST /analytics/collect`。往返缓存恢复后开启新访问。预览、嵌入页不采集性能。浏览器不支持某项、没有交互或离页发送失败均可能缺样。服务端按可信 Host 确定工程与站点，过滤常见机器人。204 仅表示处理器已响应。

[性能表](../../../public/schema/tables/page_vitals.sql)按工程、站点和单次访问随机标识去重，高序号快照替换旧值，保留缺报项的已有值。按首份入库快照归属日期，定时清理窗口外记录。保留设备类别、路径和指标，不存 IP、完整 UA、访客或会话标识、查询串和片段。路径上限为 512 字节，业务 URL 应避免在路径段中放置个人信息。

[统计查询](model/analytics_vitals_model.go)分别对每项有效观测计算离散 P75，缺失值不参与，零值参与。参照 [Google 体验指标](https://web.dev/articles/vitals?hl=zh-cn)，良好区间为 LCP ≤ 2500 ms、INP ≤ 200 ms、CLS ≤ 0.1。样本来源与 CrUX 有差异，少量样本不足以代表线上整体表现。

## 已有站点启用

1. 先备份并在隔离副本上演练。按 [page_vitals.sql](../../../public/schema/tables/page_vitals.sql) 的增量创建新表、约束、索引、外键和 RLS 策略，核对应用角色权限。按[结构接入流程](../../../scripts/README.md)核验后更新基线，不重放整库。
2. 构建资产和服务，按[词库升级说明](../../../docs/i18n-l10n-upgrade.md)同步 analytics、workbench 默认词条并保留定制翻译。部署后重新发布需要采样的页面，旧静态产物仍引用旧脚本。
3. 在支持性能观测的浏览器中访问正式页、点击后切走，再打开流量报告核对设备、路径与各项样本数。确认性能快照没有增加 PV。回滚时可先切回旧发布产物与服务，保留表和数据，并按目标版本核对基线。
