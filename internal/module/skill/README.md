# skill 模块

- 入口：`inbound/http/skill_router.go`（`NewSkillModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`skill_service.go`
- `dto/`：`skill_req.go`、`skill_resp.go`
- `enums/`：`skill_enums.go`
- `model/`：`skill_model.go`
- `service/`：`skill_service.go`

## 内置技能

`knowledge_search` 由工程显式启用，只返回知识检索命中。其他七项内置分析默认启用，工程显式停用优先。页面设计、页面 SEO、关键词意图、内容缺口、简报与初稿、独立审核、搜索样本与可引用性分析均使用本次给定的材料，不抓取 URL，不调用模型，不执行站点写操作。

`SkillRunReq.Params` 可传纯文本或符合 [AnalysisInput](dto/skill_req.go) 的 JSON 对象。提供 `query` 表明任务，`text` 放正文或 HTML。分析参数最多 32,000 个字符，问题和正文各最多 12,000 个字符。关键词与指标各最多 60 条，站内页面最多 40 条，搜索样本和来源各最多 20 条。每个指标记录需填写来源。难度缺失或为零时不计算优先值，未填写的数字不按零值处理。每次只提供同一站点、同一市场的数据。

例如，使用 `seo_content_gap` 核对站内覆盖时可传入以下资料。

```json
{
  "query": "核对种植箱选题",
  "keywords": ["种植箱怎么选", "种植箱怎么买", "种植箱价格"],
  "pages": [{"title": "种植箱如何选", "url": "/guide", "coverage": "尺寸与材质比较"}]
}
```

直接运行和 `RunForJob` 交付同一份结果。分析结论、依据和边界在 `report` 中，知识引用在 `hits` 中。审核只做文本规则检查和摘录匹配，不授予发布许可。页面 SEO 缺少 HTML 时只生成检查清单。

七项原生分析的版本为 `2.0.0`。新运行快照保存技能版本、发起人、输入及产物摘要、计数和终态。审核还绑定待审正文的字节数和 SHA-256。完整材料和报告仅通过本次调用交付，技能历史不保存这些原文。该约束不追溯改写旧记录，其他调用方的会话或任务记录由各自模块管理。
