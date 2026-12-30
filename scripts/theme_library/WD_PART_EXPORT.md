# WD 独立原生页眉与页脚导出

`wd_part_export.py` 从各站已准备的 `source.json`、`catalog.json` 和同版来源扫描独立生成部件，调用 `Theme.source_part('header'|'footer')`，不调用首页构造。因此首页某个组件尚不支持时，已可表达的页眉、页脚仍可单独导出；来源身份、字体或部件本身缺能力时则明确失败，不用通用版式代替。

```bash
python3 scripts/theme_library/wd_part_export.py tmp/wd-universal/component-input \
  --scan tmp/wd-universal/source-scan.json \
  --output tmp/wd-universal/parts-native-v1
```

不传 `--slugs` 时逐站读取扫描清单；可用 `--slugs corporate camping` 定向。`--roles header footer` 默认导出两种部件。`--scan` 可指完整扫描 JSON、含 `source-scan.json` 的目录，或含独立主题扫描记录的目录。本入口不获取资源、不执行主题脚本、不连接业务数据库、不发布上线。

输出必须是独立新目录，不能覆盖输入、旧批次或旧结构验收目录。非空目录须带本工具标记才可续跑，同一输出目录有进程锁。使用 `--slugs` / `--roles` 局部重跑只替换选中站点/角色的 manifest 项，其他站点与同站未选角色保持不变。字体输入复制到输出目录的私有暂存区后再调用映射器，旧字体缓存不写入。每站、每个角色分别记录失败；新版失败会移走旧活动候选并保存在 `history/`，避免把旧成功当成本轮结果。

## Wrapper 契约

每个已验证部件保存为 `<slug>/header.json` 或 `footer.json`，对应实际文档为 `header-document.json` 或 `footer-document.json`。

- `source`：主题 slug、真实 `recordId`、来源文件摘要、版本、角色和对应字段。多个页眉时只取实际 recordId 对应的字段。CMS 页脚保留真实记录号；扫描明确为 widgets 模式且提供 `footerWidgets` 列表的页脚使用 `recordId="widgets"`，同时保存 `footerMode` 与该列表。
- `template`：原生模板及 `draftDocument`。隐藏或缺失页脚只记录 hidden 状态，不生成空预设。扫描明确 `footerMode=hidden` 时，不会把仍可见的独立预页脚误导出为 footer；预页脚来源保留在 hidden 状态记录中。
- `media`、`settings`、`fontLicenses`：部件与设置实际引用的完整原生媒体、样式和许可；缺失媒体不授予通过。
- `dependencies`、`sourceTrace`：链接、实体引用、站点模板投放、源绑定、已消费字段、媒体 SHA 和字体证据。有效静态链接不等于已在目标工程绑定。
- `validated=true` 和 `verification`：只证明 `builder.ParsePage`、`builder.ValidatePage` 已校验对应文档字节。`inputSHA256` 为 canonical template 摘要，`documentFile` 与 `documentSHA256` 对应实际文件。整站技术、结构和真实绑定通过均为 false。

`wd_part_check.go` 带 `//go:build ignore`，只显式构建为独立校验器；使用仓内 JSON 和原生组件注册，不导入站点或写业务库。导出器按代码指纹缓存工具，并核对回执文档 SHA。必要时可独立构建后供资料库再次验证：

```bash
go build -o tmp/wd-universal/wd-part-check scripts/theme_library/wd_part_check.go
python3 scripts/theme_library/wd_parts.py \
  --source-scan tmp/wd-universal/source-scan.json \
  --validated-parts tmp/wd-universal/parts-native-v1 \
  --validator tmp/wd-universal/wd-part-check \
  --output tmp/wd-universal/parts-library-v1
```

精确去重、内容变体与骨架分组由 `wd_parts.py` 独立完成。本导出器保留逐来源候选及追溯，不以近似为理由删除实例。

## 验证

```bash
python3 -m unittest discover -s scripts/theme_library -p 'wd_part_export_test.py' -v
```

已定向实测 Corporate、Camping 两站四份部件的 Go 原生校验，并由 `wd_parts.validated_wrapper` 再次验证回读；含 widgets 与 CMS 两类页脚。该结果不代表全部来源已完成，也不代替真实画布编辑、目标工程链接与业务绑定验收。
