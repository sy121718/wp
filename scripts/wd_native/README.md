# WD 来源结构转换与校准

当前入口只处理已核对过结构的 Furniture2 和 Keyboards。两套均以 WD 8.6.11 的 Elementor 数据为准，产出可编辑的原生页面、页眉、页脚和商品目录。仍需逐项验收样式、交互和跨工程商品绑定。旧批次看板只保留历史技术记录，不能依据过去的通过数对外宣称已按原版还原。

## 输入和边界

- `source_layout.py` 从主题目录与对应基础包的 WXR 取记录和分类，按真实 `menu_order` 排序。选项必须匹配同一目录的 `options-elementor.json`。页面的 `_woodmart_whb_header` 优先，空值或 `none` 使用 `default_header` 匹配 WHB 文件内部 ID。首页、页眉、页脚无法唯一定位时停止。
- `whb.py` 映射桌面与移动行列。`sections.py`、`widgets.py` 顺序遍历首页树，处理引用的幻灯片、分类、文章和 CMS 区块。缺图、未知部件或未适配主题会报错。适配边界、交互差异和资源来源保存在 `mapping.json`。页眉、页脚分别按原图角色选自有横标、反白横标或独立图标。
- `seed` 必须是可信的原生商店包。仅复用商品列表字段和新增的商品详情、账户、购物车、结算等支持页与模板。它不提供来源首页、页眉或页脚。源商店详情尚未逐版还原。支持项见 `supportPages`、`supportTemplates` 和 `additionalPages`。
- 不执行来源 PHP 或外站脚本，不播放音视频，不发布到公网。仅在已授权的本地资料、专用缓存和隔离测试环境中运行。演示币种 USD。离线站点禁用实际账户与支付提交。

## 在独立目录运行

从仓库根目录执行。使用项目 Go 环境及隔离 PostgreSQL 测试模板，Python 需要 requests、lxml、Pillow、Playwright 和 Chromium。交互验证默认使用 Google Chrome，可用 `GOWP_CHROME` 指定。图标光栅化需要系统 `/usr/bin/python3` 支持 PyGObject 和 librsvg 2.0。标志排印使用 Noto Sans CJK SC 与 Noto Serif CJK SC。

准备新的工作根目录，避免复用旧版的状态、产物和 `raw.json`。将以下配置保存为该目录下的 `config.json`，路径替换成本机绝对路径。版本表的键是来源目录名，每项含 `type` 为 `version`、`base` 和 `title`。来源目录应包含 `content-elementor.xml`、`options-elementor.json`、`header-*-elementor.json` 和对应媒体索引。

```json
{
  "data": "/path/to/woodmart/inc/admin/modules/import/dummy-data",
  "versions": "/path/to/versions.json",
  "seed": "/path/to/native/shop-chair.json",
  "output": "/path/to/new-workspace/output",
  "accepted": {}
}
```

```bash
root=/path/to/new-workspace
go run ./cmd/assetbuild
python3 scripts/wd_native/fetch_fonts.py "$root/fonts"
python3 scripts/wd_native/run.py "$root/config.json" furniture2
python3 scripts/wd_native/run.py "$root/config.json" keyboards
```

`fetch_fonts.py` 按仓内 `fonts.json` 下载并校验 Work Sans、Urbanist、Albert Sans 和 Tiny5 的拉丁字型及 OFL 许可。已存在且摘要相符的文件直接复用。转换时再核对摘要，字体随包导入，访问页无需请求外部字体站点。可选配置 `existing` 指向有来源、文件名和摘要的本地资源目录。`accepted` 中的主题受保护，强制重跑也不会覆盖。

`run.py` 默认只处理白名单。未适配的显式参数被拒绝。它会按需调用 `sources.py` 采集图片和原始记录，再串联品牌、商品、页面和验证。失败后先检查 `work/<slug>/status.json` 与各阶段日志，按原命令加 `--retry`。要重新生成已完成的版本须显式指定主题并加 `--force`。输出根的各版本目录独立保留。不要将旧站点目录作为本轮工作目录。

## 单站重编与核验

当工作目录已有同版 `source.json`、`catalog.json`、`branding` 及完整资源时，可单独重编，不操作业务数据库。默认字体目录位于工作目录上两级的 `fonts`，也可以在来源记录设置 `fontDirectory`。

```bash
work="$root/work/furniture2"
python3 scripts/wd_native/convert.py "$work"
python3 scripts/wd_native/verify.py "$work"
python3 -m unittest discover -s scripts/wd_native -p '*_test.py'
GOWP_JET_BROWSER=1 go test ./internal/builder/extensions/productlist
```

`verify.py` 在隔离模板库安装并回读页面、模板、商品、变体与媒体，按发布方式逐页编译。验证器回读所有页面并在 1440×1000 与 390×1000 视口检查溢出，抽查轮播、目录筛选和排序、快览、规格选择、清单、滚动入场和减少动效。技术结果在 `proof.json`，预览入口为 `site/index.html`。正式测试导入使用 `theme.json`，不导入离线演示脚本。

对照审查需要单独的来源采样目录，包含 `sections.json` 中的 `nodeID`、`sourceField` 根顺序，以及 `browser-evidence.json` 中的公开样本地址和双端 `widths` 下页眉、章节几何数据。当前两套的公开样本为 8.6.4 Gutenberg，章节对应关系仅适用于这份参考版本。换来源前重新核对映射。

```bash
python3 scripts/wd_native/structure_proof.py "$work" "$root/source-audit/furniture2"
```

`structure-proof.json` 记录来源根节点、实际编译节点、字体加载、页眉行高、参考几何差、图片位置、快照范围和未完成项。首屏图为 `home-1440.jpg`、`home-390.jpg`，全页图为 `full-1440.jpg`、`full-390.jpg`。脚本不会自动赋予结构或绑定通过状态。

## 尚待核对

- Furniture2 的 10 项精选、3 项周选和 27 个热点保留来源 ID 及原序，使用静态快照与详情链接。便携整站包不能直接携带来源 `pickedIds`、`productId` 或 `panelBlockId`。需补导入后动态关联和价格更新验证。文末按段展开与源渐隐截断仍有差异。手机隐藏叠加箭头是防遮挡调整。
- Keyboards 四组商品轮播的原始数据没有明确分类条件，不能从相邻标题推断筛选。分类卡片数量来自导入时的商品分类关系，属于快照。首页末尾和预页脚 47 号区块均有社区内容。第三张横幅在本版来源使用第一张图片，与公开样本不同。
- 其他主题需要逐套检查真实来源、增加适配和验证后再加入白名单。技术记录 `state`、`counts` 与结构状态 `structureState`、`structureCounts` 分开解释。
