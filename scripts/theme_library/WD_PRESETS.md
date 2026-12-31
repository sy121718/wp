# 去重部件接入后台预设

`wd_preset_build.py` 消费 `wd_parts.py` 的原生去重索引和 `wd_part_export.py` 导出的独立部件。它只构建已验证页眉/页脚的受控预设，不安装整站，不写业务数据库。

先在独立输出目录完成部件导出与去重。以下示例使用本轮本地路径，要求该目录只有一个对应本轮的校验程序。随后从仓库根重建候选并接入源码。

```bash
validators=(tmp/wd-next/parts-export/.tools/*-check)
test "${#validators[@]}" -eq 1 || exit 1
validator=$(realpath "${validators[0]}") || exit 1
test -x "$validator" || exit 1
python3 scripts/theme_library/wd_preset_build.py \
  --parts tmp/wd-next/parts-final \
  --exports tmp/wd-next/parts-export \
  --validator "$validator" \
  --output tmp/wd-next/presets/build \
  --install .
flock /tmp/gowp-wd-universal-assets.lock go run ./cmd/assetbuild
```

`--parts` 和 `--exports` 必须是同一轮输入。工具逐项核对 wrapper SHA、来源回指、模板与独立文档 SHA，再调用指定的真实 Go 文档验证程序；修改原生契约后先重建该验证程序。旧索引不能凭 `validated` 布尔冒充新输入。失败非零退出，校验全部完成后才安装到源码。省略 `--install` 只生成候选。

生成位置：

- `internal/builder/extensions/presets/structure-library/catalog.json`：受控目录和原生文档，Go 内嵌；一次解码缓存，元信息和文档返回副本。
- `internal/templates/static/presets/wd/<sha256>.<ext>`：仅文档实际引用的图片，按字节去重；继续走既有 `/static` 出口，不新增上传端点或媒体库写入口。
- 输出目录中的 `mapping.json`：索引/验证程序摘要、每个部件来源与文档摘要、链接改写记录；`validation/` 是本轮 Go 校验输入，不复制到公共静态目录。

工具重新生成全部目录，安装时只清理自己管理的 `static/presets/wd/` 中不再被引用的文件，不改输入包或其它公共媒体。图片要求 PNG/JPEG/WebP 的真实签名和 MIME 对应，单项上限 2 MiB、总预算 24 MiB；缺媒体、外部资源、不可移植实体 ID、不安全链接直接拒绝，款式不会因预算而被截断。

独立部件默认继承目标站的字体家族，不携带来源主题设置、全站模板绑定与字体文件。字号、字重、布局等组件样式保留；源节点 ID 与动作目标按角色重新命名，避免组合不同页眉页脚时冲突。源 `/wd-<slug>` 改为 `/`，同站子路径去掉演示前缀，源商品详情默认指向 `/products`；可加 `--links <JSON文件>` 指定准确目标路径。安全的独立外部导航仍可保留；演示厂商站点地址改为首页。通用路径不代表目标站已有对应页面，创建后应按本站导航确认。

后台实际入口是「内容模板 → 新建模板」，选择「页眉」或「页脚」后，按骨架分组选择全部样式变体。主题设置的页眉/页脚槽也提供「从预设新建」。创建仍走现有内容模板权限、工程与版本服务；创建后可在现有主题槽位候选中选择，进入工作台继续编辑。预设键、版本、角色和 `detail` 语义由服务端严格校验，不能跨角色使用，也不能同时启用「按字段生成骨架」。

验证命令：

```bash
PYTHONPATH=scripts/theme_library python3 -m unittest wd_preset_build_test -q
GOWP_EDITOR_BROWSER=1 go test ./internal/builder/extensions/presets ./internal/module/contenttemplate/... ./pkg/builder/components/dialog
GOWP_REQUIRE_PG=1 go test ./public/test/contenttemplate/feature -run '^TestStructurePresetsCreateReopenAndThemeOptions$' -count=1 -v
GOWP_EDITOR_BROWSER=1 go test ./public/test/viewtest/templates -run '^TestStructurePresetFormBrowser$' -count=1 -v
```

PG 用例只使用既有迁移模板的隔离克隆，逐预设创建、版本回读、发布文档重读与编译，并核对主题候选、绑定回读及跨工程拒绝。浏览器用例验证真实 Jet 表单和共享条件控件，隐藏的另一角色预设不随表单提交。组件/技术验证不等于所有来源整站结构与业务绑定通过。
