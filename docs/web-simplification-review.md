# GoWP 网页开发简化实验复核

截至 76e4361c8，P0-A/B 已推进，P0-C 完成候选核对，P0-D 与 P1 保留现有做法。未实现代码减半，未开展整仓替换。后续幂等修复单独验收。

## 统计边界

按 git diff --numstat 的两个端点统计，包含新增文件。3759bed66 至 ff13d7704 共 14 个提交，29 个文件 +1205/-264。含 WordPress 导入修复、浏览器可靠性等，不能归为删减。ff13d7704 至 76e4361c8 的 8 个幂等相关提交 +1438/-133。文件有重叠。

合计 58 文件 +2633/-387，净增 2246。文件路径含 test 的测试及夹具（含 Python 导入测试和 CJS 环境）+1469/-54，docs 与 .gitignore +9/-0，其余实现与资源 +1155/-333，净增 822。局部样本按原实验口径，品牌 375→363→362，分类 579→569，不能外推全仓。

## P0-C 商品分类法

11 个候选删除 7 个，共 38 行。品牌、分类、属性移除非事务更新和删除，标签移除非事务更新。生产创建走 Tx。保留 CreateBrand、CreateCategory、CreateAttribute、CreateTag，public/test/rls/rls_product_taxonomy_scope_test.go 第 29 行取得真实 Model，第 40、47、54、61 行直接调用，rls_product_scope_test.go 第 47 行另有 CreateTag。用 Go overlay 仅移除这四个方法，编译报五处 undefined。保留时商品 RLS 用例通过。若以后迁移夹具，须保留原工程作用域和写入路径的覆盖再重审。

以下是本次源码对照判断，历史没有合并实现提交，也没有合并版性能数据。

- internal/module/product/service/product_category.go 的 QueryBrands 和 QueryTags 都先规范化、处理空工程、计数、校正页码再取列表。ListBrandReq 和 ListTagReq、响应元素、计数与列表方法各异。只抽分页已由 pagination.NewPage 覆盖。为复用剩余两段需适配请求字段及两组调用，保留显式流程。第三个同形查询出现时再核算。
- internal/templates/admin/product 中品牌整页新建和编辑共用 productBrandForm，包含媒体和富文本。抽屉用 productBrandQuickFields，编辑才传 id，成功关闭并重载。分类已有 productCategoryForm 和父级选择。保留各自表单外壳及成功动作，未合并成通用模板。

## P0-D 表单与 P1 生成器

pkg/web/router.go 的 RouteInfo 无法证明表单绑定、重试资格或成功动作。保留显式 x-write，不按 POST 自动接管。MyProfile 已验证窄屏和桌面反馈、无脚本说明。单个 slug 字段由 x-field 改原生从 1 行变 4 行，未推广。新增幂等能力不自动改变接管范围。

以 7cd7949f7 为基线，隔离实验为品牌和分类各增加一个存入已有 JSONB 的 Caption 字段，每实体手写 5 文件 11 处 +29/-3，另有共享适配 37 行、双语 16 行，共净增 105 行。品牌无需专用请求 TS，分类需补组装。未验证新增数据库列或全页面推广。保留脚手架及 DTO 类型生成，暂不开发通用 CRUD 生成器。待有多个同形需求且可量化节省维护成本时再评估。
