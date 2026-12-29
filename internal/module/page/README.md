# page 模块 · 页面文档与发布

编辑链路从[页面文档](service/page_document.go)到[节点操作](service/page_node_ops.go)。发布链路从[编译](service/page_compile.go)到[发布](service/page_publish.go)与[回执](service/page_publish_receipts.go)，地址变化另查[重定向](service/page_publish_redirect.go)。

[HTTP 路由](http/page_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/page/) · [相关测试](../../../public/test/page/feature/)

## 页面发布的移动端性能门槛

[画布操作](../workbench/README.md)使用 [Lighthouse](../../../pkg/lighthouse/) 的移动端 Performance 分类分，按百分制取整，80 分及以上且必要资源加载完整才能发布。80 是本站发布要求。检测的是本次编译的页面，网络环境、服务器和 CDN 与线上不同，分数可能与 [PageSpeed Insights](https://developers.google.com/speed/docs/insights/v5/about) 不同。访客实测另见 [Core Web Vitals](../analytics/README.md)。

- 手动检查向 `POST /api/page/build` 发送 `performance=true`、当前页、语种、草稿版本和 `auditDocument`。服务端校验版本与文档，沿正式编译链路渲染，跳过草稿保存、媒体引用同步、产物归档及暂存。手动报告不能授权发布。
- 正式构建不带 `auditDocument`。传入 `performance=true` 时返回暂存产物的分数、指标和问题。即使构建成功，仍要检查 `performance.passed`。拒绝发布时可以保留草稿和暂存产物，当前上线版本不变。
- [发布服务](service/page_performance.go)在激活前核验实际产物。一次正式构建的结论仅可在同一进程中复用一次，有效期 60 秒。工程、站点、页面、语种、路径、产物哈希、草稿版本和输入版本必须全部一致。没有匹配结论时现场检测，直接调用发布接口、批量和多语种发布也逐页逐语种检查。恢复历史版本、移动已发布地址、模板及区块保存不走这条检查。
- 低分或必要资源加载失败时，直接发布返回 409。检测器忙、超时或环境不可用时返回 503。检测异常可查 `publication` 日志。检测在发布事务和路径锁之前执行。

### 部署和自检

每个执行页面构建检测或发布的服务进程都需要用非 root 用户运行在可创建用户、网络、PID 和挂载命名空间的 Linux 环境中。服务用户的 PATH 需要有 `google-chrome`、`node`、`lighthouse`、`unshare`、`ip`、`setpriv`、`socat`。本次验证版本为 Node 24.19.0、Lighthouse CLI 13.4.1 和 Google Chrome 158。可用 `npm install -g lighthouse@13.4.1` 安装对应 CLI。TMPDIR 应为可写的短路径，供临时浏览器目录和 Unix 套接字使用。部署前用服务用户和实际容器权限验证，不能通过禁用 Chrome 沙箱解决环境问题。

[检测进程](../../../pkg/lighthouse/measure.go)最多运行 45 秒，每个 Go 进程同时运行一项。反向代理超时应覆盖编译与检测，多页和多语言按实际检测次数预留时间。HTML 上限 8 MiB，原始报告上限 24 MiB，最多 512 次本地请求，单个资源上限 32 MiB，累计上限 128 MiB。

检测浏览器只能访问本次页面、内嵌静态文件、共享运行时和本地媒体。配置的上传基址会映射回本地媒体目录，需保证本地文件可读。不会将草稿上传给 Google，也不会连接任意外部站点。外链图片、样式、脚本和字体请求失败会导致报告不完整，应先将所需资源转存到站内。检测不会写入访客统计，原始截图和页面片段不返回给编辑器。

在已配置隔离测试模板库的开发环境中执行以下验证，第二条会实际启动浏览器并检测发布产物。

```sh
go test -count=1 ./pkg/lighthouse
GOWP_REQUIRE_PG=1 GOWP_LIGHTHOUSE=1 go test -count=1 -v ./public/test/page/feature -run '^TestMobileAudit'
```
