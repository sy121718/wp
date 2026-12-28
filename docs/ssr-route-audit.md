# 后台 JSON 与页面入口盘点

本轮逐项核对了 [125 个共享授权的 JSON 入口](ssr-route-inventory.md)。退役 54 个，保留 71 个。旧盘点列为单个界面入口的 39 个目标中，退役 21 个，保留 18 个。按请求方法和路径区分授权，按注册协议区分响应。

| 实际协议 | 首轮前 `55120c489` | 首轮后 | 本轮后 |
|---|---:|---:|---:|
| JSON | 444 | 429 | 375 |
| 整页 / HTML 片段 / Action / 流 | 227 / 344 / 260 / 16 | 不变 | 不变 |
| 所有注册路由 | 1291 | 1276 | 1222 |
| 其中也被界面入口作为主授权目标的 JSON 路由 | 140 | 125 | 71 |

## 退役依据

- 沿真实请求检查模板、浏览器脚本、导入工具、命令和动态地址。对比绑定参数、所有者范围、业务调用和返回数据。仅有授权引用且已有相同业务动作的入口，授权移到实际页面、抽屉或提交地址。查询、修改和事件读取仍然各自校验。
- 用户界面只调用表单，仍可能需要保留独立数据能力。例如[媒体](../internal/module/media/inbound/http/media_handle.go)支持批量删除和局部修改，[站点](../internal/module/project/inbound/http/site_handle.go)能直接接收自定义外观。另有[编辑器](../internal/templates/src/js/editor-app/host.ts)和[站点导入工具](../scripts/wp-import/ipi_site.py)实际请求的 JSON 接口。
- 首轮[管理员授权迁移](admin-authorization-upgrade.md)覆盖 15 个目标。本轮[授权迁移](ssr-authorization-upgrade.md)包括管理员角色和菜单分配抽屉、域名解绑等。旧 DELETE 到新 POST 同时迁移方法与路径。仓库无法覆盖站外私接调用，部署前还需核对访问记录。

## 分组与授权依赖

旧脚本依次识别代调、引用、动态路径、多界面和单界面，命中后即归组。下表沿用该口径以便跟踪原 39 项。完整装配还要计入 OpenAPI 的 ActingAs。125 个目标中有 42 个被代调依赖，其中 11 个随本轮迁移授权，开放接口继续保留。附加鉴权与主授权分列，不能把代调或权限检查当成数据请求。

| 旧分组 | 复核数 | 退役 | 保留 |
|---|---:|---:|---:|
| 单个界面入口 | 39 | 21 | 18 |
| 多个界面入口 | 36 | 20 | 16 |
| 动态路径 | 7 | 6 | 1 |
| 另有引用线索 | 30 | 2 | 28 |
| 代调依赖 | 13 | 5 | 8 |

## 复查

在仓库根目录使用隔离测试配置和已装载结构的测试库，确保连接环境变量也指向隔离环境。用同版本源码对照[实际导出](../internal/routers/routes_audit_test.go)。日志与 TSV 留在本机。

```bash
export GOWP_AUDIT_CONFIG=/absolute/path/to/isolated-config.yaml
audit_dir=$(mktemp -d)
WP_AUDIT_NO_SEED=1 WP_DUMP_ROUTES=1 go test ./internal/routers -run '^TestDumpRoutesForAudit$' -count=1 -v > "$audit_dir/routes.log" &&
python3 scripts/audit-ssr-routes.py "$audit_dir/routes.log" --shared > "$audit_dir/shared.tsv"
```

[盘点脚本](../scripts/audit-ssr-routes.py)去掉 `--shared` 可列出所有 JSON 处理器。AUTHZ 和 RESOURCE 对应主授权，DELEGATE 和 ACTING_AS 对应代调，ADDITIONAL 对应附加检查。路径命中仅供追踪，动态拼接和同路径不同方法须回到源码确认。复查时运行[权限对账](../scripts/check-permission-gaps.sh)、[实际注册与多重授权测试](../internal/routers/routes_audit_test.go)和[迁移回归](../public/test/feature/ssr_grants_test.go)。
