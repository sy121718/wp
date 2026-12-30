# The7 v15.3.1 样式样板与原生预设

在本项目仓库根目录运行。原 ZIP、导出的样板和演示目录仅在本地授权范围内使用，不提交原件或公开分发。转换只读 ZIP 内的 JSON、HTML 及 PHP 文本，不执行第三方代码，不调用授权或下载接口。

## 产物和导入

- `theme.json` 是 `go-wp-site-theme-v1` 样板包。通过站点的完整主题导入功能创建 8 份原生页面草稿和 2 个全局模板。首页路径为 `/seven`。安装本身不启用主题或对外发布。
- `presets/*.json` 每个文件是一份独立 `ThemeSettings`。在目标主题的样式导入框内粘贴一份完整 JSON。样式导入会覆盖对应主题的设置，使用前可先导出旧样式。
- `mapping.json` 记录归档及来源文件 SHA-256、字段路径或行号、原始值、解析值、去重指向、原组件顺序和版式调整。`demos.json` 只列官方公开演示资料。`verification.json` 的 `state` 为 `passed` 且散列匹配时，才表示当前版本通过验证。
- `preview/index.html` 是原生编译结果的离线入口。预览仅将站内地址转换为相对路径，并限制外部连接。截图在同目录。

## 转换范围

这一版本含 47 份配置源，其中有 5 份 FSE 基础主题、20 份 FSE 完整样式、15 份传统 skin 和 7 份 wizard。按原生字段值去重后输出 31 份样式。仅有调色板或排版片段的子文件不另算完整来源。原始配置即使有其他差异，也可能得到相同的原生样式。

支持语义色、标题与正文排版、链接、按钮和圆角等白名单属性。保留可解析的字体声明，不加载第三方字体，未安装时浏览器使用回落字体。传统渐变取首个颜色并在证据中标明，非对称内边距只导出两侧相等的轴。无定义的变量与无法映射的选项不推测补值。

| FSE v5 来源 | 原生适配结果 |
|---|---|
| `parts/header.html` | 保留宽版页眉、最小高度、左右排列和导航样式，标志与站内导航换成样板内容 |
| `patterns/hidden-footer.php` | 保留底色、版心、内边距、站点名和导航，去掉依赖原站的社交、搜索及联系信息 |
| `patterns/hidden-index.php` | 按来源标题色、字号、间距和最小列宽建立文章索引版式，改用 6 份真实配色的可点击静态样张 |
| `patterns/hidden-single.php` | 按单篇标题栏和正文布局生成 6 页，展示色板、字号及字体名，提供前后切换 |
| `patterns/hidden-404.php` | 映射最小高度、两级标题和返回按钮，页面类型使用项目真实枚举 `notFound` |

五类版式共用原生组件。流体间距按桌面和移动端拆分，几何封面、中文文案和微交互为新增设计。原站动态查询、评论、插件功能及演示内容未迁移。官方公开清单本次有 80 条资料，包内没有相应整站数据，本轮只转换模板和样式预设，未请求演示下载，目录状态记为 `not-fetched`。

## 复验

依赖同目录的 `presets.py`、项目 Go 测试环境、隔离 PostgreSQL 模板库、Python Playwright 和 Chrome。可用 `GOWP_CHROME` 指定浏览器。公开目录可选，省略 `--demo-list` 时只保留官方目录来源和状态。

```bash
d=tmp/theme-library/the7
mkdir -p "$d"
curl -fsS --max-time 30 --max-filesize 4194304 https://repo.the7.io/demo-content/list.json -o "$d/demo-list.json"
python3 scripts/theme_library/the7.py tmp/theme-library/packages/The7/dt-the7-v15.3.1.zip "$d/output" --demo-list "$d/demo-list.json"
python3 -m unittest discover -s scripts/theme_library -p the7_test.py -v
python3 scripts/theme_library/the7_verify.py "$d/output"
```

验证脚本通过 Go overlay 复用现有隔离库夹具，在真实服务内安装并重开页面及模板，核对交互配置、全局绑定、站点外观和每份预设的导入导出，随后用发布模式编译并在 1440 和 390 像素宽度下检查全部页面、滚动、跳转、横向溢出、资源和控制台错误。它不会向业务库写入或部署站点。
