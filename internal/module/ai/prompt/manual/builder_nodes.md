# 画布节点原子操作指南（builder_nodes）

修改页面画布结构时，优先使用高阶节点级原子接口，避免覆盖整份 `draftDocument`：

1. **先读再改，必带乐观锁**：
   - 先调 `GET /api/v1/pages/{id}?projectId=...` 读取 `draftVersion` 与 `draftDocument.root` 树。
   - 所有节点写操作必须在 body 带 `expectedVersion`（与当前 `draftVersion` 一致，否则返回 409）。
2. **四个原子端点**：
   - `POST /api/v1/pages/{id}/nodes/insert`：在 `parentId`（空串表示页面顶层 `root`）与 `index`（0-based，可省略追加到末尾）插入新组件 `{"id":"...","type":"core.heading","props":{...}}`。
   - `POST /api/v1/pages/{id}/nodes/patch`：按 `nodeId` 局部合并 `props`（未传入的键保留原值）或修改 `name`/`hidden`/`locked`。
   - `POST /api/v1/pages/{id}/nodes/move`：把 `nodeId` 移动到 `targetParentId` 与 `targetIndex`；禁止移动到自身或自身子孙节点。
   - `POST /api/v1/pages/{id}/nodes/delete`：删除非根节点；禁止删除 `root` 或页面仅剩的唯一顶层根节点。
3. **常见组件 `type`**：
   - 布局：`core.section`、`core.container`、`core.columns`、`core.grid`
   - 基础内容：`core.heading`、`core.text`、`core.button`、`core.image`、`core.spacer`
   - 复用与动态：`core.globalref`（引用可复用区块）、`core.collectionLoop`、`core.productList`
4. **验证与发布**：
   - 通过 `call_api` 发起修改时系统会先自动带 `?dryRun=true` 预演校验组件合法性与版本号，生成人工确认卡片；用户确认后才会写入新草稿版本，之后可再调用 `/api/v1/pages/{id}/build` 与 `/publish`。
