# seo 模块 · 搜索优化与报告

[连接](service/seo_conn.go)与[站点绑定](service/seo_bindings.go)决定数据来源。抓取查[爬取引擎](service/seo_crawl_engine.go)，同步查[同步服务](service/seo_sync.go)，报表查[报告目录](service/report_catalog.go)和[运行记录](service/report_run.go)。

[HTTP 路由](http/seo_router.go) · [后台任务](tasks/) · [流量与报告模板](../../templates/admin/traffic/) · [相关测试](../../../public/test/seo/feature/)

## 线上抓取与页面体检

从有权限的[画布体检报告](../workbench/README.md)进入「工程抓取与收录」，或访问 `/admin/traffic/indexing`。检查 robots.txt 和 Sitemap，并在既有抓取权限范围内选择公开站点启动抓取。按工程和抓取批次查看[页面响应证据](../../templates/admin/traffic/components/crawl_findings.html)，包括最终地址、是否使用 HTTPS、HTTP 状态和响应耗时。响应耗时是抓取请求的耗时，实际访客加载体验另见[访客性能](../analytics/README.md)。

[缓存证据](service/seo_crawl_response.go)从最终响应中选取可识别的 Cache-Control 指令和 CF-Cache-Status、X-Cache 信号。地址展示移除认证信息、查询参数和片段。未返回相关响应头、历史批次未记录或无法辨认时，不推断 CDN 命中情况。抓取批次属于工程，查看时请核对结果域名。发布前的隔离草稿检查不验证真实域名和 CDN。

抓取表只对本表成功的 2xx 响应汇总。优先使用已识别的 CF-Cache-Status，缺失时使用 X-Cache。命中率只以明确的 HIT、TCP_HIT 和 MISS、TCP_MISS 为分母，其他状态或无线索的样本单列。两组中位数是抓取端观测的总耗时，包含重定向和读取正文。它们不能用于推断全站命中率或纯回源耗时。

[Cloudflare 刷新器](../../../pkg/publish/cloudflare_purge.go)在 `cdn` 日志记录区域、网址数量（全区刷新为 -1）、尝试次数、HTTP 状态和累计耗时。只有 2xx 且回执 `success=true` 才记为已受理。发布或回滚后应核对目标域名的实际响应、内容版本与访问策略，API 回执不能证明各边缘节点已经生效。
