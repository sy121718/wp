# WD 通用来源转换与独立验收

`run.py` 是唯一执行入口，按当前授权包的真实注册表、来源闭包和能力声明处理主题，不按主题 slug 设置转换白名单。历史 `tmp/wd-batch`、`tmp/wd-fidelity/releases` 和既有包不作为执行输出，旧看板只读取历史技术事实。旧配置会被明确拒绝，不能回落到旧通用版式队列。

来源、转换、技术、结构和业务绑定必须分清。组件类型已登记，仅表示有某种映射能力；字段、媒体、条件、引用和三端几何仍需验证。没有处理器的活动组件、布局选项、菜单面板、来源条件模板等会记录具体来源节点和字段并阻断。资料库中没有实际选中的组件不算首页缺口。

## 新批次配置

在仓库根目录运行，Python 需要 requests、lxml、Pillow、Playwright 与 Chromium；实际隔离验证还需要项目 Go 环境和隔离 PostgreSQL 测试模板。系统 `/usr/bin/python3` 的 PyGObject/librsvg 用于安全 SVG 光栅化。

本轮目录为 `tmp/wd-universal`，来源为授权的 WD 8.6.11 Elementor 包。版本表由 `source_defaults.source_versions(theme_root(data))` 静态读取包内 `versions.php`，不执行 PHP；本版真实注册 100 套，包括旧版本表未列出的 Books 2。其他版本必须重建来源扫描，不能补名凑数。

```json
{
  "pipeline": "wd-universal-v1",
  "sourceVersion": "8.6.11 Elementor",
  "data": "/path/to/woodmart/inc/admin/modules/import/dummy-data",
  "versions": "/path/to/new-work/versions.json",
  "seed": "/path/to/native/shop-chair.json",
  "output": "/path/to/new-work/output",
  "fonts": "/path/to/new-work/fonts",
  "cache": "/path/to/new-work/cache",
  "cacheRoots": ["/path/to/old-work", "/path/to/old-cache", "/path/to/local-resources"],
  "readOnlyRoots": ["/path/to/old-work"]
}
```

输出必须位于新批次根目录内。工作目录及输出目录不能通过符号链接指向旧目录。旧样本的 slug 仍参与新批次分析、独立生成和回归，但不会继承历史 `accepted`、结构或绑定通过状态。

`cacheRoots` 只读复用有 URL/摘要的媒体清单、资源 CSV 与原下载缓存；来源 WXR、选项和替换表重新解析。默认只读复用缓存。显式 `--phase fetch-missing` 或 `--fetch-missing` 才允许调用既有 `sources.Store` 的域名白名单、类型/大小校验和有界重试补齐静态图片及字体，新增文件只写新 `cache`。旧缓存不写入；音视频、JS/PHP等活动源码不下载或执行。相同 URL 的获取有跨worker锁，最多同时两项网络获取。字体输入复制到每站 `work/<slug>/fonts` 再解析与补齐，不修改旧字体缓存。不要生成替代图、替代字段或虚构价格。

可选 `brands` 的形状为 `{slug:{name,latin,symbol}}`，用于明确的品牌配置；实际源商品名、价格和变体仍按来源处理。种子只可用于明确标识的原生技术支持页，不能用种子替换来源首页、页眉、页脚或来源模板。

## 阶段与范围

```bash
python3 scripts/wd_native/run.py /path/to/new-work/config.json --phase analyze
python3 scripts/wd_native/run.py /path/to/new-work/config.json jewellery-2 --phase fetch-missing --scope structure --retry
python3 scripts/wd_native/run.py /path/to/new-work/config.json --phase convert --scope structure --fetch-missing --workers 4
python3 scripts/wd_native/run.py /path/to/new-work/config.json --phase convert --scope full
python3 scripts/wd_native/run.py /path/to/new-work/config.json some-theme --phase verify --scope full --retry
```

- `analyze` 扫描完整版本表，再按选中页面、全局页眉/页脚、来源条件模板和业务引用分层列出能力。库存资料只作资料统计；全局条件模板单列，不能混成首页已覆盖。
- `fetch-missing` 单独准备来源资源、本站字体和资源快照；不运行商品/页面转换或数据库验证。它可以在布局能力仍阻断时补齐资料，不能因此升级能力或验收状态。
- `convert` 默认不下载、不连接数据库。显式 `--fetch-missing` 可补缺口；无该开关时缺资源明确失败。每站串联来源准备、商品转换和原生生成；一站失败后继续其他站。`full` 的活动闭包必须满足能力门槛才尝试，未支持的活动字段不会清空或用统一版式代替。
- 显式 `--scope structure` 只产首页、页眉和页脚布局候选 `layout-candidate.json`。其目录、来源模板、业务仍标记未完成，不进入完整隔离导入，不输出整站 ZIP。生成后会复用 `validation.gotxt` 做独立原生文档校验；每个编译指纹只构建一次共享校验器并加锁，失败保留节点诊断。`layout-validation.json` 只表示文档合法，不是整站技术通过。结构范围也不能绕过首页/全局未知组件或菜单面板阻断。
- `verify --scope full` 才进行真实隔离导入、实体回读、发布方式编译、离线导出和 1440/768/390 三端布局/交互检查。文件名、页面/模板/商品节点、规格、媒体顺序和金额严格回读；数据库测试被跳过或证据缺失不算通过。

`--retry` 重跑失败阶段，已有成功依赖需同时匹配输入、代码、阶段依赖和输出字节才能复用。`--force` 必须明确指定主题。任意来源、种子、能力声明、转换器或原生编译运行时变化都会使相应旧结果失效。获取资源完成后，`resources.json` 只冻结本站实际引用的媒体、品牌与 `font_snapshot` 对应 face/许可字节，再计算 effective 输入指纹；其他站新增缓存和无关字体族不使本站失效。本站已引用文件变化才会触发资源重验。代码指纹按稳定路径与内容构造，包含 `pkg/builder`、`internal/builder`、运行时 UI/增强资源、实体服务和词库/schema 快照；不使用 mtime，不包含测试、报告或工作产物。处理中代码或资源变化会停止该站的通过判定，保留诊断后重试。

## 证据与看板

- `source-scan.json` 保存来源版本、文件摘要、活动与库存文档和来源定位。
- `plan.json` 保存全版本表的 full/structure 能力计划、代码分组摘要、资源摘要和阻断节点。
- `work/<slug>/analysis.json`、`status.json` 保存具体来源字段、source/effective 输入 SHA、本站资源 SHA、阶段输出摘要与重试状态；旧指纹的状态和诊断位于该站 `history/`，阶段日志文件名包含输入指纹，避免覆盖旧失败记录。
- `mapping.json` 的 `sourceBindings`、`templateMappings`、`issues`、`fieldMappings` 保留引用、遗漏与已消费字段证据。消费过一个键不等于视觉完全一致。
- `structure-proof.json` 按来源首页根顺序、页眉选择、三端实际几何、字体、未消费设置和绑定缺口采样。公开站几何对照只能通过可选 `--reference <json>` 提供同版配置，不按 Furniture2/Keyboards 名字硬编码。缺对照会明确标注。
- `output/index.html` 和 `进度.json` 分别展示技术、结构、真实绑定三个状态轴。技术验证不会自动写入 `structurePassed=true` 或 `bindingsPassed=true`。通过技术检查的 full 候选只导出 `candidate.zip`，附技术候选声明，不表示完整还原或业务绑定验收。

```bash
python3 scripts/wd_native/verify.py --candidate /path/to/new-work/work/some-theme
python3 scripts/wd_native/structure_proof.py /path/to/new-work/work/some-theme --reference /path/to/reference.json
python3 -m unittest discover -s scripts/wd_native -p '*_test.py'
uvx --offline ruff check scripts/wd_native/run.py scripts/wd_native/report.py scripts/wd_native/batch_plan.py scripts/wd_native/structure_proof.py scripts/wd_native/verify.py scripts/wd_native/verify_browser.py
```

本入口不创建线上站点，不执行实际账户、订单或支付表单。离线站点阻止网络写入与真实交易；结构审核、关联实体和发布上线需在各自边界继续完成，不能用技术通过数替代。

本轮首次布局尝试使用过临时 user unit `atelier-wd-universal-structure-first`，已停止；该轮发生代码变动的记录保持 `stale`。不自动恢复旧批次、不自动启动全批。源码冻结后由主代理统一选择阶段与站点重跑，支持 1/2/4 个独立站点 worker。
