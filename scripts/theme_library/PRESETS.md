# 原生样式提取与导入

本工具静态分析已下载主题中的实际设计值，生成可复用的原生样式样张。样张布局由本项目独立制作，**不代表来源演示网站的页面还原**。不执行来源 PHP、JavaScript 或私有主题 DSL，不读取演示账号，不下载音乐或视频。

## 当前支持范围

- FSE `theme.json` 和 `styles/*.json`：实际定义的 palette、fontFamilies、fontSizes、spacingSizes、shadow presets；可解析本文件的 `var:preset|…` 和 `var(--wp--preset--…)` 引用。
- 能直接映射的正文与标题排版、文字和背景色、链接与悬停色、按钮颜色/圆角/字重/边框/悬停，以及上下、左右分别相等的按钮内边距。
- CSS 中 `:root` 或 `html` 的明确语义变量，例如 `--primary-color`、`--body-font-family`、`--button-padding-x`。只读实际定义，可解析简单本地变量引用；不按主题名猜配色。
- CSS 路径或文件名中明确以独立词段标识 `admin/backend/editor/editors/customizer/customize` 的后台、编辑器、定制器样式会排除，并在 `unsupported` 保留来源路径、文件 SHA256 和用途原因。不按整个插件目录排除；前台插件 CSS、`theme.css/theme-rtl.css` 及 `templates-gutenberg/theme.json` 仍可提取。
- 已有原生 `ThemeSettings` 的本工具白名单子集。颜色、字体、尺寸、选项先做严格预检，原生 Go 校验仍是最终准入依据。

没有实际命中的文件记录 `unsupported` 和原因。未实现 FSE 跨文件继承、任意 CSS 选择器层叠、复杂 `calc()/clamp()` 值、第三方组件、PHP/LESS 求值、私有主题选项 DSL 或字体文件打包。字体族缺少本地字体时按声明中的系统字体回退。The7 的专用画册和语义配色由 `the7.py` 另行处理。

## 生成物和真实导入入口

每个样张目录包含：

|文件|用途与真实入口|
|---|---|
|`presets/<key>.json`|纯 `ThemeSettings`，在「主题管理 → 主题设置 → 导入主题 JSON」文本框粘贴并覆盖，或经现有 `POST /admin/themes/import` 表单提交 `id` 和 `settings`。不是新的文件上传格式。|
|`theme.json`|既有 `format=go-wp-site-theme-v1` 整站包。在「主题管理 → 导入整站主题」选择该文件。包含一个样式展示页面、原生页眉和页脚模板以及正文样张区块。不会自动切换站点或发布。|
|`mapping.json`|逐字段来源、来源文本 SHA256、具体表达式和转换限制。仅为审查资料，不交给主题导入器。|

站点样式支持 `colors/typography/button/surface/motion/images` 等既有字段。本工具不发明 `tokens.spacing`、任意卡片字典或自定义导入 `format`。间距采用已有 `button.paddingX/Y`、`surface.density` 和原生节点的 `advanced.padding/margin`、`layout` 配置。

编辑器 `LocalPreset={document:[Node]}` 是内置组合区块的静态注册形状；业务预设的 `presetKey/presetVersion` 也必须事先编译注册。本工具不会将独立 AST 文件冒称可上传的“区块预设”。目前以可导入整站包承载原生区块，不新增主仓 UI 入口。

## 命令与程序接口

从仓库根目录执行：

```bash
python3 scripts/theme_library/presets.py source/theme.json /绝对路径/样张 --name '来源名称' --slug source-style
python3 scripts/theme_library/presets.py source/style.css /绝对路径/样张 --name '来源名称' --slug source-style
python3 scripts/theme_library/presets.py --inspection tmp/theme-library/inspections/<sha256>.json
```

专用适配器可调用稳定接口：

```python
settings, evidence = tokens_from_json(data, source_relative_path, raw_text)
settings, evidence = tokens_from_css(raw_text, source_relative_path)
package = export_library(output, name, slug, settings, evidence)
```

`evidence` 每项包含 `source/sha256/expression/target/value`，每个输出样式值都需要匹配的来源证据。原包路径和逐字段元数据只进入单独 `mapping.json`，不污染原生主题白名单。

## 后台消费者

待下载服务载入最新代码并保持运行后，可启动独立消费者；不重启或改动下载服务：

```bash
systemd-run --user --unit=atelier-theme-presets --collect \
  --working-directory=/home/sky/project/go/wp \
  /home/sky/.vfox/sdks/python/bin/python3 scripts/theme_library/presets.py \
  --watch-work /home/sky/project/go/wp/tmp/theme-library \
  --producer-unit atelier-theme-library.service
```

消费者逐个读取 `inspections/*.json` 的 `staticDirectory`，静态目录必须位于工作根的 `static/` 内。以来源 SHA256 和工具文件 SHA256 断点记账，生成于 `native/static-<来源>-<sha12>/`，不覆盖 The7 专用目录。相同工具版本的已处理项（包括错误）不循环重跑；修复工具后版本变化会重做，单份来源也可用 `--inspection` 定向复核。

工具版本在模块加载时固定。修改代码后须由主代理重启消费者；旧进程继续使用已加载版本的标记，不能把新文件的哈希写成旧逻辑的处理结果。

工具更新后，不再符合前台来源规则的样式将从新一轮 `mapped` 和点击清单中排除，源文件和排除证据继续保留。旧生成文件不靠人工删除冒充重新验收，数量以当前工具版本台账为准。

- 点击清单：`tmp/theme-library/native/index.html`，链接纯样式、整站包、逐字段映射和实际来源文件。
- 总台账：`tmp/theme-library/native/state.json`。
- 各包结果：对应 `static-*` 目录下的 `mapping.json`，状态为 `mapped/unsupported/error`。
- 消费者有独立文件锁。下载服务结束后再次扫描现有检查结果，再退出；下载服务 `failed`、源文件分析错误或完全没有检查结果时返回非零，并保留失败事实。它只消费已经完成静态检查的包，不据此声称全部来源已下载。

## 支持、生成与验证的区别

- **supported**：来源使用工具能识别的 FSE/CSS/原生 JSON 结构，且有实际值可映射。
- **mapped / generated**：已生成白名单样式与原生样张，并留逐字段来源；后台清单显式标为 `generated`，不代表逐套真实导入或原站还原。
- **verified**：需要额外通过真实隔离安装、回读对账、发布模式编译和必要的桌面/手机操作。不能由静态提取数量推导。`generic-check` 的代表样本只证明该样本及通用结构契约。

回归：

```bash
python3 -m unittest discover -s scripts/theme_library -p presets_test.py -v
```

真实样本可复用 `the7_check.gotxt` 的隔离测试 overlay；`THE7_OUTPUT` 指向含 `theme.json` 和 `presets/*.json` 的绝对目录。该测试会实际安装新草稿、回读页面和模板、执行样式导入/导出以及发布模式编译，检查站点外观与发布状态没有改变。
