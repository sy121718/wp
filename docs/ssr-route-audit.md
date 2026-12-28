# 后台 JSON 与页面入口盘点

基线为 `55120c489`，结果取自相同装配条件下的路由导出。按方法和路径匹配鉴权目标，按已注册协议判断消费者类型。同一个授权目标只能说明这些请求依赖同一项权限，不能证明服务、输入和返回值等价。

| 实际协议 | 基线 | 收缩后 |
|---|---:|---:|
| JSON | 444 | 429 |
| 整页 / HTML 片段 / Action / 流 | 227 / 344 / 260 / 16 | 不变 |
| 全部注册路由 | 1291 | 1276 |
| 其中也被界面入口作为授权目标的 JSON 路由 | 140 | 125 |

## 本次决定

- [管理员模块](../internal/module/admin/inbound/http/admin_router.go)退役管理员、角色、数据规则各自的列表和增改删 JSON 入口，以及资源的三个 JSON 写入口。对应界面本来就有页面或表单，路径在模板中用于鉴权，未发现独立仓内数据请求。账户编辑旧路径使用 edit，页面提交使用 update。[已有库授权迁移](admin-authorization-upgrade.md)保留既有授权关系。无法从仓库证明站外没有私接调用，部署前需核对目标环境访问记录。
- 保留独立详情、资源树及角色、菜单授权读取。树结构与分页列表不同，详情权限不合并到编辑，保存授权的公共 HTML 片段也不能按 URL 前缀判为 JSON。登录、登出、个人资料另有 [CLI 契约](../cmd/wp/openapi.go)。
- 同一接收者只维护一份相同实现。基线[处理器门禁](../public/test/architecture/controller_duplication_test.go)找到 13 处重复方法，按签名与方法体核对。不同协议可以绑定同一方法，例如[翻译列表](../internal/module/l10n/inbound/http/translations_handle.go)。保留每条路由自己的命名、守卫和模板。不同接收者、输入编码、业务语义和响应形状需要单独判断。

## 125 个共享目标的复核顺序

下表按从上到下的顺序分组，每个目标只计一次。完整逐项清单由下方命令生成。其余 304 个 JSON 入口未见与界面共享同一主授权目标，其中包括独立开放接口、访客入口和编辑器接口。仍有可能存在按不同权限实现的相近操作。

| 范围 | 数量 | 保留依据与待核实点 |
|---|---:|---|
| 有开放接口代调 | 13 | 库存、采购、邮件等目标由开放接口代调。先核对令牌范围、角色策略与全部代调依赖，不能单凭后台没有发请求就移除权限。 |
| 另有引用线索 | 30 | [媒体选择器](../internal/templates/src/js/editor-app/methods/media.ts)、[邮件模板保存](../internal/templates/src/js/template/index.ts)、[站点导入](../scripts/wp-import/ipi_site.py)有实际数据调用。此组也含 Go 权限判定和工具文本，需逐个确认是否真正发请求。 |
| 动态路径 | 7 | 站点及域名路径包含变量。逐项核对 ID、域名归属、动态 URL 和 DELETE 与 POST 的差异。 |
| 多个界面入口 | 36 | 如库存原因的列表之外还有弹窗、单条提交和批量状态变更。[表单](../internal/module/inventory/inbound/http/inventory_reason_handle.go)与 [JSON](../internal/module/inventory/inbound/http/inventory_handle.go)使用不同请求结构。先分离授权复用与真正相同的业务动作。 |
| 单个界面入口 | 39 | 适合优先复核。检查[媒体](../internal/module/media/inbound/http/media_handle.go)删除的多 ID 与单条表单、更新字段范围，以及[邮件](../internal/module/mail/inbound/http/mail_handle.go)默认账号的查询参数、自动化状态的结构化输入。尚无足够证据批量退役。 |

## 复查

在仓库根目录使用隔离测试配置和已装载结构的测试库，确保连接环境变量也指向隔离环境。用同版本源码对照[实际导出](../internal/routers/routes_audit_test.go)。日志与 TSV 留在本机。

```bash
export GOWP_AUDIT_CONFIG=/absolute/path/to/isolated-config.yaml
audit_dir=$(mktemp -d)
WP_AUDIT_NO_SEED=1 WP_DUMP_ROUTES=1 go test ./internal/routers -run '^TestDumpRoutesForAudit$' -count=1 -v > "$audit_dir/routes.log" &&
python3 scripts/audit-ssr-routes.py "$audit_dir/routes.log" --shared > "$audit_dir/shared.tsv"
```

[盘点脚本](../scripts/audit-ssr-routes.py)去掉 `--shared` 可输出全部 JSON 路由和处理器。按 AUTHZ 与 RESOURCE 的目标方法和路径连接页面、片段及 Action，另列 DELEGATE。检索仓内应用、公共包、浏览器扩展、命令与脚本中的路径和命名路由字面量，剔除路由注册文件、打包资产和常见测试文件。模板内 canAccess、x-can 单列为授权线索。源码命中不区分同路径的所有请求方法，动态组装、附加守卫和外部客户端可能漏检。变更前再沿调用与策略核实，变更后运行 [权限对账](../scripts/check-permission-gaps.sh) 与[真实注册测试](../internal/module/admin/inbound/http/ssr_routes_test.go)。
