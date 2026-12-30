# 主题资料下载与静态检查

本工具仅获取用户给定的 `https://down.cheshirex.com/WordPress/Themes/` 目录。固定 HTTPS 域名和路径白名单，拒绝凭据、外部跳转与越界路径。默认工作目录为仓库的 `tmp/theme-library`；原件不进入公开预览或 Git。

```bash
python3 scripts/theme_library/fetch.py inventory
python3 scripts/theme_library/fetch.py inventory --category The7
python3 scripts/theme_library/fetch.py download
python3 scripts/theme_library/fetch.py download --inventory-first --exclude-category The7
python3 scripts/theme_library/fetch.py inspect --archive /绝对路径/theme.zip --extract
```

索引从 h5ai 无 JavaScript 回落表读取主题、修改时间与来源大小，优先选择数字版本最高的版本目录或 ZIP；没有版本号时按索引修改时间选择。只递归所选版本及其插件子目录，不下载历史版本、独立音乐或视频。两个线程下载，网络失败单次任务最多尝试三次，最终失败明确记录；之后可重新运行相同命令续传，成功文件重新验证 SHA-256 和 ZIP CRC 后跳过。已有原件摘要变化会报错并保留文件，不覆盖。以上三次尝试属于 CLI 单次执行的网络重试策略。

本批下载后台单元名为 `atelier-theme-library.service`，与 WD 批次独立。本轮下载与转换两个临时 systemd 单元另配 `Restart=on-failure`、`RestartSec=5min`：批次进程失败退出后，五分钟后重新启动，已成功的包重新校验后跳过。这些临时单元不会跨电脑重启保留，重启电脑后需重新创建和启动；自动重试不代表下载或转换已经全部完成。The7 首包起初单独下载，其间后台排除了 The7 防止重复请求。首包现已校验、收编并完成静态检查，后台使用 `download` 统一处理 27 类索引，已完成包校验后跳过。核心主题按来源大小升序优先，能识别的插件或子主题附件后排。

```bash
systemctl --user status atelier-theme-library
journalctl --user -u atelier-theme-library
```

标准输出另存于 `tmp/theme-library/service.log`。`index.html` 是本地进度表，每十五秒刷新，区分已下载静态数据、尚未获取的外部演示线索与未完成转换的状态，不提供原包链接。

## 文件契约

- `inventory.json`：`themes[]` 含分类来源 URL、`mtime`、来源 `size` 字符串、所选版本、`packages[]` 和索引状态。每处理一个分类即保存。
- `download-state.json`：`entries[来源ZIP的URL]` 保存 `file`、已收字节、SHA-256、状态、检查结果或错误。正在下载的文件只使用 `.part`，服务完成前不会当作完整原件。
- `packages/<分类>/<包名>-v<版本>.zip`：通过 ZIP CRC 的原件。不同子目录同名包用来源 URL 摘要区分。
- `inspections/<SHA-256>.json`：文件统计、`dataFiles[{path,type,bytes,sha256}]`、`presetTypes`、嵌套 ZIP、被拒绝路径、跳过音视频、远程演示线索及包含授权检查标记的文件路径。
- `static/<摘要前16位>/`：允许的源码、静态数据、字体与图片。嵌套包最多展开三层。路径穿越、绝对路径、软链接与越界已有链接不会提取。设置文件数、单文件及累计解压体积上限。

`.php`、`.js` 等只以普通文件保留，工具不会执行、导入或修改第三方脚本，不调用主题注册或授权接口。授权标记只记录所在文件名，不输出许可证值。外部演示地址只作静态线索，不会自动获取。`structured-data` 包含一般 JSON 等候选文件，不能据此判定已具有可导入的预设；`converted` 始终为 `false`，转换和原生验证由独立适配器负责。

## 最小检查

```bash
python3 -m unittest discover -s scripts/theme_library -p fetch_test.py -v
```

依赖 Python 3.11+、`requests`、`lxml`。测试仅使用本地虚拟 ZIP 与响应，不连接外网。
