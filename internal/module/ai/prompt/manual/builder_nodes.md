# 画布节点原子操作指南（builder_nodes）

## 0. 新建页面（`POST /api/v1/pages`）

- **独立自定义 / 专题 / 落地页**：传 `projectId`、`kind: "home"`（独立页可选 `home` / `archive` / `search` / `not_found`，对应 `contentTargetType: "none"` 且不传 `contentTargetId`）、`draftPath: "/your-slug"`。
  - `siteId` 留空时自动取工程默认站点。
  - `contentTargetType` 留空时自动按 `"none"` 归一化。
  - `draftDocument` 可直接传初始文档 JSON（如 `{"settings":{"layout":{"mode":"full"}},"root":[...]}`），或留空初始化为空白文档后再用节点原子接口逐个插入。
- **绑定文章的内容页**：先调 `POST /api/v1/articles` 创建文章拿到 `id`，再调 `POST /api/v1/pages` 传 `kind: "article"`、`contentTargetType: "article"`、`contentTargetId: "<articleId>"`、`draftPath: "/your-slug"`。

## 修改既有页面画布

修改页面画布结构时，优先使用高阶节点级原子接口，避免覆盖整份 `draftDocument`：

1. **先读再改，必带乐观锁**：
   - 先调 `GET /api/v1/pages/{id}?projectId=...` 读取 `draftVersion` 与 `draftDocument.root` 树。
   - 所有节点写操作必须在 body 带 `expectedVersion`（与当前 `draftVersion` 一致，否则返回 409）。
2. **四个原子端点**：
   - `POST /api/v1/pages/{id}/nodes/insert`：在 `parentId`（空串表示页面顶层 `root`）与 `index`（0-based，可省略追加到末尾）插入新组件 `{"id":"...","type":"core.heading","props":{...}}`。
   - `POST /api/v1/pages/{id}/nodes/patch`：按 `nodeId` 局部合并 `props`（未传入的键保留原值）或修改 `name`/`hidden`/`locked`。
   - `POST /api/v1/pages/{id}/nodes/move`：把 `nodeId` 移动到 `targetParentId` 与 `targetIndex`；禁止移动到自身或自身子孙节点。
   - `POST /api/v1/pages/{id}/nodes/delete`：删除非根节点；禁止删除 `root` 或页面仅剩的唯一顶层根节点。
3. **常见组件 `type` 与关键 `props`**：
   - 表格：`core.table`，props 示例 `{"caption":"表格标题","headers":["列1","列2"],"rows":[["值1","值2"]],"striped":true,"bordered":true}`
   - 按钮：`core.button`，props 示例 `{"text":"立即咨询","action":"internal","value":"/contact","variant":"solid","size":"md","advanced":{"backgroundColor":{"desktop":"#125545"},"color":{"desktop":"#ffffff"}}}`（`variant` 支持 `solid`/`outline`/`soft`/`ghost`，`action` 支持 `internal`/`external`/`anchor`/`native`/`modal`/`link`；**禁止**写已废弃顶层键 `bg`/`textColor`，且不要无故预置 `advanced.border`）
   - 布局：`core.container`、`core.slot`、`core.divider`、`core.spacer`
   - 常用排版与内容：`core.heading`（`{"text":"...","tag":"h1"}`）、`core.text`（`{"text":"..."}`）、`core.list`、`core.quote`、`core.card`、`core.faq`、`core.button`、`core.image`
   - 复用与动态：`core.globalref`（引用可复用区块）、`core.collectionLoop`、`core.productList`
4. **构建、发布与预览链接**：
   - 写操作遵循当前会话执行模式：「预演确认」模式下自动带 `?dryRun=true` 预演校验并生成人工确认卡片，用户确认后才会写入新草稿版本；「完全权限」模式下直接写入，无需审批。若用户要求「不要发布」，仅创建/修改草稿即可，不要调用 `/publish`。
   - **发布必须两步走**：
     1. 先调 `POST /api/v1/pages/{id}/build`（body：`{"projectId":"...","expectedVersion":N}`）生成暂存产物；
     2. 再调 `POST /api/v1/pages/{id}/publish`（body：`{"projectId":"..."}`）发布上线。
   - **给用户的可点击链接**（用 Markdown `[文案](路径)` 输出，工作台会自动在新标签页打开）：
     - 线上访问链接：`[打开页面](/your-path)`（发布成功后立即可访问）
     - 草稿实时预览：`[打开草稿预览](/workbench/preview?id=<pageId>)`
     - 画布编辑：`[在画布中编辑](/workbench?id=<pageId>)`
