# product 模块

- 入口：`inbound/http/product_router.go`（`NewProductModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`basic.go`、`catalog_product.go`、`catalog_scope.go`、`catalog_taxonomy.go`、`data_source.go`、`dependency.go` 等 20 个文件
- `dto/`：`catalog_product_resp.go`、`catalog_taxonomy_req.go`、`catalog_taxonomy_resp.go`、`product_attribute_req.go`、`product_attribute_resp.go`、`product_basic_resp.go` 等 38 个文件
- `enums/`：`permission_codes.go`、`product_detail_template_enums.go`、`product_enums.go`、`product_err_detail.go`、`product_err_factory.go`、`product_err_status.go` 等 10 个文件
- `model/`：`l10n_category_directory_model.go`、`l10n_directory_model.go`、`product_attribute_model.go`、`product_basic_model.go`、`product_brand_model.go`、`product_bulk_model.go` 等 25 个文件
- `service/`：`l10n.go`、`product.go`、`product_attribute.go`、`product_basic.go`、`product_bulk.go`、`product_category.go` 等 23 个文件
