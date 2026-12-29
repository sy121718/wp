---
name: i18n-and-copy
description: 修改或审查 go_wp 的界面取词、双语词库、业务错误和消息、动态事实取词、词条改名、种子同步或恢复默认时使用。
---

# 从消费者核对到词库

先分清用户录入的内容及译文、界面文案、业务错误。内容随业务数据传递，不能把商品名、文章正文当作界面 key。

## 定位取词点

- Jet 直接用 `t`、`t:attr` 或 `t(key, 中文兜底, args...)`。完整句用一个词条和具名占位，避免拼句。编辑器脚本查 [wbText 词源](../../../internal/templates/workbench/editor_texts.html)。请求语言只由 `pkg/view` 和 `pkg/view/jet` 的 `AttachScope`、`Inject` 注入。模块不传翻译函数、不在 `Prepare*View`、`TranslateFunc`、`templates.Translate` 提前取词，也不给按钮标题建 enums、`facing.Msg` 或 `facing.Labeled` 包装。
- 业务错误在 enums 声明完整 key 和状态码，沿 `enums.Err(key)` 到 `facing.WithStatus` 查调用。`facing.Msg` 允许保留消息事实的兜底。由 [共享出口](../../../pkg/response/) 的 `ResolveFailure`、`ResolveSuccess` 统一解析。错误模板只呈现安全消息与明细，缺词走统一兜底，不展示裸 key、编码明细或内部原文。
- 参数 400/422，未登录 401，无权限 403，不存在 404，冲突或版本 409，超限 413，限流 429，其余内部错误 500。按[路由协议](../binding-and-write-actions/SKILL.md)实测拒绝，换客户端头不能改变鉴权，局部失败不得跳转或返回登录页。

## 新增、改名与验证

1. 在 [public/lang](../../../public/lang/) 的 `{zh-CN,en-US}/<分片>.json` 维护唯一出厂值，模块分片对齐 [Manifest.I18nShards](../../../pkg/modulekit/modulekit.go) 的无后缀文件名，按 `(item_key, lang)` 唯一。分类写 category。完整语义 key 匹配 `^[A-Za-z][A-Za-z0-9]{0,14}$`，不用层级路径、动态拼接、机械截断、随机号或哈希。限制只针对词条本身，排除 Go 常量名、带参载荷、路由名、业务状态、SEO 检查项、内容字段路径与译文哈希。
2. 改名同步所有完整字面量、词库与门禁。用中英文真实请求核对命中、占位和转义。追到每处动态取词的事实来源，检查扫描产物 `.facts` 和 `.unresolved`。未识别的引用逐项处理，短 key 不可漏检，未整改项明确记录，禁止加别名或白名单。
3. 运行 `bash scripts/check-i18n-keys-seeded.sh` 与 `bash scripts/check-i18n-coverage.sh`。改扫描器再跑 `python3 scripts/test-i18n-keys-seeded.py`。

## 涉及存量库时

遵循[升级与恢复步骤](../../../docs/i18n-l10n-upgrade.md)。非空旧库无分类水位时须先做首次分类，空库由[同步事务](../../../pkg/i18n/sync.go)初始化水位。[首次初始化](../../../pkg/i18n/i18n.go)启用默认同步时，先执行 `SyncDefaults`，成功后才装载缓存。种子取自内嵌 JSON，结构 SQL 不写词条。部署记录接受的 manifest 摘要，实例摘要不符停止同步并阻止写服务就绪。同步、首次分类与运营写入共用 `pg_advisory_xact_lock(hashtextextended('sys_i18n:sync', 0))`。

目录迁移要同步检查 `remark` 来源路径。即使只改备注也会改变出厂词库摘要，按[存量库核验步骤](../../../docs/i18n-l10n-upgrade.md#模块目录迁移后的词库核验)检查。区分 `lang-digest` 的内嵌摘要、库内水位和 `lang-seed --verify` 的行差异，不能只看退出码。

验证改名冲突整批回滚、重复同步不复活退役 key。`customized` 仅保护运营修改的 `item_value`，`scope/http_code/category/remark` 随种子同步。退出种子只清理 `seeded && !customized` 的受管行，已定制的受管行改为 `seeded=false`，保留自定义译文、额外语言与运营自建 key。恢复默认直接回读内嵌出厂值。
