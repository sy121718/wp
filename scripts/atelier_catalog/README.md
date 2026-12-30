# Atelier 目录入口与真实站点封面同步

只生成本地目录发布文件，不登录后台、不操作远端、不修改商品或交易配置。根目录和 92 站目录的原始 HTML 放在 `tmp/atelier-live-audit/index-live.html`、`sites-live.html`。脚本从这些已审计入口读取域名，不从旧预览包渲染截图。

```bash
python3 scripts/atelier_catalog/refresh.py capture --only shop-coffee shop-chair shop-sound
python3 scripts/atelier_catalog/refresh.py capture
python3 scripts/atelier_catalog/refresh.py build --root-only
python3 scripts/atelier_catalog/verify.py --root-only
python3 scripts/atelier_catalog/refresh.py build
python3 scripts/atelier_catalog/verify.py
```

截图使用真实公开页面、1440×940 视口、正常动效，等待首屏可见图片完整解码后采集。全部非 GET/HEAD 请求及音视频请求在浏览器端阻止，不提交订单。根 20 站同时采集真实页眉和页脚。`--force` 可重新截取，默认跳过已完成的 `ready=true` 记录；失败留下明确记录，不用旧图补位。

`manifest.json` 保存目标和最终 URL、响应内容 SHA、截图 SHA、采集时间、真实标题、内容摘要命名的两档 WebP 及其尺寸。PNG 原始证据留在 `evidence/`，发布目录仅使用 `release/tiles/` 中的 WebP。

构建保留目录布局、搜索分类、页眉页脚切换、选包与下载功能。根卡片打开真实站点新窗口，避免生产站 `SAMEORIGIN` / `frame-ancestors 'self'` 策略拒绝跨域 iframe。旧 `preview/slug--key.html` 使用原页面 key 的精确公开路径，优先读取三套已验收主题的 `public-pages.json`；其余主题只读 `tmp/commerce92/allthemes/<slug>.json` 的 `pages[].draftPath` 作为路由台账，不读取或覆盖线上包内容。兼容页优先顶层导航，禁用脚本时有 `target=_top` 的明确链接，不把未知页面悄悄重定向首页。

`--root-only` 允许先产出根 20 站目录和 432 个历史入口。完整模式必须拥有全部 92 个有效截图，才输出 `/sites/index.html`。分工采集时应使用独立工作目录，由主代理合并 `manifest.entries`、`evidence/` 和 `release/tiles/` 后构建，避免并发覆盖清单。

`release/` 是唯一待发布目录；源文件、审计输入和截图原件不在发布范围。远端备份、上传与发布由主代理完成。部署时须同步重建变更 HTML 的 `.gz` / `.br` sidecar，不能只替换 HTML 主文件。构建还会在工作目录生成 `script-hashes.json`（不放公共 `release/`），按最终序列化 HTML 的原样 `script.text`、UTF-8 字节计算 SHA-256 / Base64，并记录 HTML 摘要。上线必须核对并同步 Nginx 对根目录和 `/sites/` 的严格 `script-src` 哈希白名单，再检查配置和重载；不能只换 HTML、`.gz`、`.br`，也不能用 `unsafe-inline` 放宽脚本策略。

最小检查：

```bash
python3 -m unittest discover -s scripts/atelier_catalog -p refresh_test.py -v
```

浏览器验证包含 390/1440 宽度、搜索、分类、行业、三种封面模式、选包命令、实际站点新窗口，以及缓存旧目录 iframe 的顶层跳转。验证只在本地临时 HTTP 服务运行，92 站状态读取使用输入 HTML 的原始公开状态作为夹具，不改线上 `status.json`。

本地 HTTP 验证为根目录和 `/sites/` 提供同样的严格脚本哈希 CSP，校验最终 HTML 与本次哈希清单一致，并监听脚本策略拒绝事件；缓存旧页夹具保留默认策略。单测含正确哈希执行与错误哈希被拒绝的浏览器正反例，可用 `GOWP_JET_BROWSER=1` 启用。
