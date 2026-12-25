# 三入口原型与数据契约（B04）

## 1. 入口与响应式状态

| 入口 | 桌面 (1440px) | 窄屏 (390px) | 空态 / 异常态 |
|---|---|---|---|
| `/admin` 双标签首页 | 标题栏「AI 工作台」「经营概览」双标签；概览无大问答卡；工作台三栏（左侧任务列表+角标 / 中部输入+计划+旁问+结果 / 右侧按需变更/预览/报告抽屉） | 单区切换，无多抽屉互相遮挡；标签可键盘切换 | 无 AI 权限隐藏 AI 标签；模型未配置显示明确提示并保留已有规则结果 |
| 全局抽屉 (`ai-fab.ts`) | 带入当前页实体/筛选/选中范围；支持关闭后到工作台续看同一 `task_id` | 全宽底部/单区抽屉，关闭恢复触发按钮焦点 | 离线/断线显示重连状态，保留未发送输入，IME 组合输入回车不误发 |
| `/workbench` 画布助手 | 内嵌右侧/侧栏面板，上传未保存快照 + `baseDraftVersion` + `localEditSeq` + 选中节点 | 单区切换，不遮挡画布主按钮 | 选区变化或远端版本冲突时拦截覆盖并提示重新预览 |
| SEO 面板 | 逐项展示通过/建议/阻断/未检查/不适用 + 检查版本、来源与范围；草稿与发布面巡检分栏 | 单列折叠项 | 缺规则标「未覆盖」，绝不用模型自评冒充系统评分 |

## 2. 核心 JSON / SSE 契约样例

### 2.1 持久任务创建 `POST /admin/ai/tasks`
```json
{
  "sessionId": 42,
  "projectId": "uuid-proj-a",
  "siteId": "uuid-site-a1",
  "lang": "zh-CN",
  "sourceEntry": "products_list",
  "sourceContext": {"filters": {"status": "on_sale"}},
  "goal": "用 6 件本站在售商品做春季活动页，保留首屏风格，准备主导航入口，先别上线",
  "forbidden": ["publish", "cross_site_products"]
}
```

### 2.2 任务事件流 SSE `GET /admin/ai/tasks/{id}/events?afterSeq=12`
```text
id: 13
event: plan_updated
data: {"seq":13,"taskId":"...","planVersion":2,"status":"waiting_input","missingCount":2,"message":"当前站点符合条件在售商品仅 4 件"}

id: 14
event: snapshot
data: {"seq":14,"reason":"cursor_too_old","task":{...}}
```

### 2.3 冲突 / 权限拒绝 / 写前阻断 / 模型未配置
- **R07 写前阻断**：`{"status":"failed","code":"DRYRUN_UNSUPPORTED","message":"write endpoint does not declare safe dryRun preview"}`（业务写处理器调用数 = 0）
- **C02 编辑冲突 (409)**：`{"code":409,"message":"draft version or local edit sequence changed","data":{"expectedVersion":12,"currentVersion":13}}`
- **R05 撤权/无权 (403)**：`{"code":403,"message":"permission denied"}`
- **模型未配置 (503)**：`{"code":503,"message":"no active AI model configured","data":{"rulesAvailable":true}}`
