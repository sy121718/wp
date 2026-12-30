# WD 旧通用布局重建工具与技术记录

这里保留旧批量方案的通用布局重建工具。它读取本地 8.5.2 版 Elementor 来源资料和一份原生电商主题骨架，产出可供技术检查的 go_wp 演示包。旧实现的页眉/页脚使用通用编排，首页重新组织章节，尚未按 WD 每套原版完成结构还原验收。运行时只使用构建器支持的组件和交互。外部 PHP、脚本、音频、视频均不下载或执行。工具不发布到公网，不操作业务站点，也不触发真实交易。

## 准备工作

在仓库根目录使用项目的 Go 环境和隔离 PostgreSQL 测试模板。Python 需要 requests、lxml、Pillow、Playwright 及 Chromium。交互测试默认使用本机 Google Chrome，可用环境变量 `GOWP_CHROME` 指定。横版标志采用 Noto Sans CJK SC 或 Noto Serif CJK SC，在本地导出透明 PNG 后随主题安装。

前端源改动后先运行 `go run ./cmd/assetbuild`。请将配置放在一个专用工作目录中，配置示例如下。各路径使用本机绝对路径。资料、缓存、导入后的二进制和生成结果都留在仓库跟踪范围之外。

```json
{
  "data": "/path/to/themes/woodmart/inc/admin/modules/import/dummy-data",
  "versions": "/path/to/versions.json",
  "seed": "/path/to/native/shop-chair.json",
  "existing": "/path/to/resource",
  "output": "/path/to/output",
  "accepted": {
    "pottery": "/path/to/WoodMart-Pottery.json",
    "plants": "/path/to/WoodMart-Plants.json"
  }
}
```

- `data` 含各版本和基础包的 `content-elementor*.xml`、`options-elementor.json`、`images-elementor.json` 等文件。缺失的商品图只在同一来源、同一商品及规格匹配时尝试其他编辑器的 WXR，补图写入 `substitutions.json`。
- `versions` 来自同一本地版本，格式为以目录名为键的对象，主题项必须含 `type: "version"`、`base` 和 `title`。现有 `branding.py` 覆盖 97 个批量主题，陶序、植间作为原有独立样本保留。
- `seed` 是已验收的 Atelier 家具整站 JSON，提供全局模板、账户、商品详情、购物车与结算流程骨架。旧流程围绕该通用骨架重新编排页面；复用骨架、替换图文或技术检查通过，都不表示 WD 原版页眉、布局与样式结构已还原。缺少必需节点时记录错误。不得用不受信任的包、下载缓存或其他用户的工作目录运行。
- `existing` 可选。已有资源 CSV 包含文件名、源文件和 SHA256 时可复用校验过的原件。下载器将 URL 作为缓存键，共用基础包不重复传输。
- `output` 只写入进度看板、技术验证通过的各版文件。请保存在本机。每个版本会保留原生包、静态页面、品牌素材、来源映射、截图及技术验收记录。

## 历史执行与重试

下面是旧工具的运行方法。本轮状态说明修正只重新导出看板，不重跑 97 套转换，不改原工作包或 `accepted` 标记。新的结构还原工作在 `tmp/wd-fidelity` 独立推进，先核对 Furniture2；当前未提供可点击的新看板入口。

```bash
python3 scripts/wd_native/run.py --workers 2 tmp/wd-batch/config.json
python3 scripts/wd_native/run.py --retry tmp/wd-batch/config.json
python3 scripts/wd_native/run.py --force tmp/wd-batch/config.json keyboards
```

首次运行会并行下载与处理，最多两套同时验收。已有单独下载任务时，处理器读取已完成的资源清单，下载中断后接手剩余部分。已通过的主题默认跳过。普通运行从未完成的步骤对应主题重新开始。修复失败原因后用 `--retry` 处理失败项，用 `--force` 明确指定需要重新生成的版本。即使强制重跑，也不能覆盖 `accepted` 指定的主题。任务并发锁由操作系统释放，无需手工删除锁文件。

打开输出目录下的 `index.html` 查看各套进度，点击刷新即可读取最新状态。脚本通过 `进度.json` 提供同一份数据：原 `state` / `counts` 继续记录技术事实，新增 `structureState` / `structureCounts` 独立记录原版结构状态。旧通用重建结果标为待重做，原有样本待单独核验。单套失败会继续处理其他主题，整批有未解决的失败时退出码非零。检查配置同级的 `work/<主题>/` 目录。

| 文件 | 用途 |
|---|---|
| `download.json`、`media.json` | 图片、字体、跳过的视频及下载错误 |
| `raw.json`、`source.json` | 来源记录、图片索引、选项及品牌 |
| `catalog-report.json` | 商品、规格、组合关系、缺失图片和原生字段限制 |
| `mapping.json` | 旧方案来源线索、重建章节、资源和降级说明；不能作为 WD 结构一致性证明 |
| `status.json`、`proof.json` | 阶段、尝试编号、导入回读、编译和浏览器检查结果 |

## 验收边界

旧批量结果属于通用布局重建。技术通过仅代表隔离导入、静态编译和交互检查通过，不能据此宣布 WD 结构转换完成。WD 原版页眉、布局、模块顺序和样式结构需要另行逐套映射与对照验收，目前尚未完成。

下载完成只代表来源资源就绪。导入夹具使用隔离模板库和美元交易配置。它调用真实主题安装与商品导入接口、回读文档和价格规格，在测试站点投放商品；编译器根据该快照渲染页面和详情。验证器在 390 与 1440 像素宽度下检查每个页面，同时抽查快览、筛选、排序、规格选择、清单、滚动入场和减少动态效果。失败结果不会加入交付入口。

本批技术通过的主题使用 USD 演示价格。正式导入测试站时，在交易主币种匹配的环境使用「导入整站主题」并核对演示商品投放。导入文件为 `theme.zip` 内的 `theme.json`。离线演示的 `demo.js` 只用于本地交互，不需要导入。来源没有独立变体图时保留有效规格并在报告中记录缺失；组合商品通过合集展示关联商品。库存、划线价等未被原生导入契约覆盖的字段保留在工作报告里。

共用基础包的主题保留来源示例商品，名称、分类和图片可能与行业不符。本轮核心待办是原版结构还原。除技术检查外，还需对照每套来源的页眉层级、页面布局、模块顺序与样式参数，再检查图文、动效和窄屏裁切。旧看板的技术通过数不能用作 WD 结构完成数。示例单测运行方式如下。

```bash
python3 -m unittest discover -s scripts/wd_native -p '*_test.py'
```
